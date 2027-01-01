import base64,datetime,fcntl,hashlib,io,json,os,pathlib,secrets,shutil,stat,subprocess as sp,sys,tarfile,time,urllib.parse,yaml
P=pathlib.Path
def run(*args,data=None,timeout=50):
    return sp.run(args,input=data,stdout=sp.PIPE,stderr=sp.PIPE,timeout=timeout,check=True).stdout
def require(x,msg):
    if not x:raise RuntimeError(msg)
def sha(b):return hashlib.sha256(b).hexdigest()
def checksum(p):return sha(P(p).read_bytes())
def now():return datetime.datetime.now(datetime.timezone.utc).isoformat()
db='quantlab-production-postgresql-1'
pg=['docker','exec','-i',db]
def sql(s,container=db):
    r=run('docker','exec','-i',container,'psql','-XqAt','-v','ON_ERROR_STOP=1','-U','quantlab','-d','quantlab_backtest',data=s.encode())
    return r.decode().strip()
home=P('/opt/quantlab')
bk=home/'backups/tracking-e22d0059-0101-01'
web=P('/var/www/quantlab')
cur=web/'current'
old=web/'releases/web-boards-7d624ab0-0101-03'
new=web/'releases/web-tracking-e5bc4e63-0101-01'
ng=P('/etc/nginx/conf.d/quantlab.conf')
worker=P('/etc/quantlab-forward/worker.env')
expected={'backtest':'e6967c799ceb20496a5e45265c15cf938958b1f925acb2c15095fb4989f5f420','gateway':'0d809796538256852698135491ca100bb7fa8d1c80069ef3c5951e5a6367566a'}
def binary(s):return home/'bin'/s
def mainpid(s):return int(run('systemctl','show','-p','MainPID','--value','quantlab@'+s))
def running(d):
    for s,h in d.items():
        pid=mainpid(s)
        require(pid>1 and checksum(binary(s))==checksum('/proc/%s/exe'%pid)==h,'running '+s)
def original():
    st=cur.lstat()
    require(cur.is_symlink() and cur.resolve()==old and (st.st_dev,st.st_ino,int(st.st_ctime))==(64514,674254,1798808277),'web changed')
    require(checksum(old/'index.html')=='42427d37f14d02791b0a9eccba699a7730afc9a1a73bee9b2e9593d24231af92','web index')
def locks():
    fds=[]
    for n in ['/run/quantlab-install.lock','/run/quantlab-release.lock','/run/lock/quantlab-formula-release.lock']:
        f=os.open(n,os.O_RDONLY|os.O_NOFOLLOW)
        require(stat.S_ISREG(os.fstat(f).st_mode),'lock type')
        fcntl.flock(f,fcntl.LOCK_EX|fcntl.LOCK_NB)
        fds.append(f)
    return fds
def files(p):
    out={}
    for f in sorted(p.rglob('*')):
        require(not f.is_symlink(),'symlink in web')
        if f.is_file():out[str(f.relative_to(p))]=checksum(f)
    return out
os.umask(0o077)

def baseline():
    original()
    running(expected)
    require(checksum(home/'backups/boards-c4e49443-0101-03/receipt.json')=='466a180914ee037f177273e6592b6f03221d053920ca669c5db2ee28e4800c23','prior receipt')
    require(shutil.disk_usage(home).free>4000000000 and not new.exists(),'disk or release exists')
    require(not (bk/'receipt.json').exists() and not (bk/'rollback.json').exists(),'previous operation')
    run('nginx','-t')
    require(b'FORWARD_MONTHLY_ENABLED' not in worker.read_bytes(),'monthly config changed')
    require(sql("select to_regclass('forward_schedule_state') is null")=='t','migration changed')
def idle():
    require(sql("select (select count(*) from backtest_job where status in ('RUNNING','QUEUED','CREATED'))+(select count(*) from backtest_dispatch where due is not null or lease_until>now())+(select count(*) from forward_accounts where lease_until>now())")=='0','jobs or leases')
def metrics(container=db):
    return sql("""select status,count(*) from forward_accounts group by status order by status;
    select 'over',count(*) from (select owner_id from forward_accounts where status in ('active','scheduled') group by owner_id having count(*)>10) v;
    select 'orphans',count(*) from forward_entries e left join forward_accounts a on a.id=e.account_id left join forward_seasons s on s.id=e.season_id where a.id is null or s.id is null;
    select 'dups',count(*) from (select trim(title),starts,ends from forward_seasons group by 1,2,3 having count(*)>1) v;
    select 'boards',count(*) from forward_boards;
    select 'entries',count(*) from forward_entries;
    select 'seasons',count(*) from forward_seasons""",container)
