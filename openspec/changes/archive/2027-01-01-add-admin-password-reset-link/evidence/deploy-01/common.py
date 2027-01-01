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
    r=run('docker','exec','-i',container,'psql','-XqAt','-v','ON_ERROR_STOP=1','-U','quantlab','-d','quantlab_user',data=s.encode())
    return r.decode().strip()
home=P('/opt/quantlab')
bk=home/'backups/reset-d31ecca2-0101-01'
ng=P('/etc/nginx/conf.d/quantlab.conf')
cfg=home/'config/user.yaml'
web=P('/var/www/quantlab')
cur=web/'current'
old=web/'releases/web-picker-a7b5752c-0101-01'
new=web/'releases/web-reset-7259c8c1-0101-01'
expected={'user':'19460ae8b0aaa8b866377981e4a52b140f4d2e32b2589f5a4be9a73f57d5d931','gateway':'206c1cea684f9cfb63f582c919e29adb5f6ffe47dfddf2060c103d07baf9e2a4'}
def binary(s):return home/'bin'/s
def mainpid(s):return int(run('systemctl','show','-p','MainPID','--value','quantlab@'+s))
def running(d):
    for s,h in d.items():
        pid=mainpid(s)
        require(pid>1 and checksum(binary(s))==checksum('/proc/%s/exe'%pid)==h,'running '+s)
def original():
    st=cur.lstat()
    require(cur.is_symlink() and cur.resolve()==old and (st.st_dev,st.st_ino,int(st.st_ctime))==(64514,655892,1798802738),'web changed')
    require(checksum(old/'index.html')=='98a1977377a51b708d911b2196c2010d37ea4369ee718147a5beba451bb9ae34','web index')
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
def baseline():
    running(expected)
    original()
    require(checksum(home/'backups/forward-ipo-e675dc23-01/receipt.json')=='1c4f30d0235adfae3e12c753f5b68dc902e432f4d0d7fb1f4f16279d3b5c64f7','old receipt')
    require(sql("select to_regclass('public.auth_reset_policy') is null and not exists(select from pg_roles where rolname='ql_user_reset_runtime') and not exists(select from information_schema.columns where table_name='app_user' and column_name in ('session_version','eligibility_version'))")=='t','db base')
    require(shutil.disk_usage(home).free>1500000000,'space')
    run('nginx','-t')
os.umask(0o077)

