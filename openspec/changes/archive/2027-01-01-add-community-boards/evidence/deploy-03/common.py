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
prior=home/'backups/boards-c4e49443-0101-01'
bk=home/'backups/boards-c4e49443-0101-03'
web=P('/var/www/quantlab')
cur=web/'current'
old=web/'releases/web-reset-7259c8c1-0101-01'
new=web/'releases/web-boards-7d624ab0-0101-03'
ng=P('/etc/nginx/conf.d/quantlab.conf')
expected={'user': '55df39fbdb4b08936fed752ea761fa1d3a23e0526ad7f88164feaf80d23095aa', 'community': 'c8a3328164811e6ca3553d77a6d24389bdb1ef8e6f2963f6e2067170dc1a6ff2', 'market': '640a4516c2d9398e328859e14ce7a5625baf70a5a74a2696216effee493b8a44', 'formula': '7118807a2becaf546ad291e1977f918f0f09da3a53ef3e500181aea69c57b450', 'training': '4d1203bf23afd3599e4f6891c9f8ad07c4877812e7ff4de5b36bc4d5235bc219', 'gateway': '8d34a19c95d843b4cb028d638666e6b50c2ecbdb680138f06239a914d38880cf'}
def binary(s):return home/'bin'/s
def mainpid(s):return int(run('systemctl','show','-p','MainPID','--value','quantlab@'+s))
def running(d):
    for s,h in d.items():
        pid=mainpid(s)
        require(pid>1 and checksum(binary(s))==checksum('/proc/%s/exe'%pid)==h,'running '+s)
def original():
    st=cur.lstat()
    require(cur.is_symlink() and cur.resolve()==old and (st.st_dev,st.st_ino,int(st.st_ctime))==(64514,656005,1798807965),'web changed')
    require(checksum(old/'index.html')=='2867c341be47d56445c9a6e478da281d2a36bdcb024ae023c9bc113043b52ab4','web index')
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
def policy():
    require(sql("select enabled and revision=1 from auth_reset_policy")=='t','reset policy changed')
    require(checksum(home/'backups/reset-enable-d31ecca2-0101-02/receipt.json')=='b4dd723020e751ecbe8b8fb682c0c554f11b585f2245cecc7d4fee2472cc128c','reset revision')
def baseline():
    running(expected)
    original()
    require(checksum(home/'backups/boards-c4e49443-0101-02/rollback.json')=='fd4627bd3102130767e5a0e17a144a951ce2da556da16dc22d409742cc6c0372','rollback changed')
    require(checksum(home/'backups/reset-d31ecca2-0101-01/receipt.json')=='187d7e77b4841d95260c79901d42ec901ee5be4fe9154ea666e54a1f316f21a4','receipt')
    require(not new.exists() and not new.is_symlink() and not (bk/'started.json').exists(),'pending release')
    policy()
    require(shutil.disk_usage(home).free>2200000000,'space')
    run('nginx','-t')
    health()
    grpc()
    for unit in ('quantlab-market-sync','quantlab-market-backfill','quantlab-market-breadth'):
        state=run('systemctl','show','-p','ActiveState','--value',unit).strip()
        require(state in (b'inactive',b'failed') and run('systemctl','show','-p','MainPID','--value',unit).strip()==b'0',unit+' busy')
def community(s,container=db):
    return run('docker','exec','-i',container,'psql','-XqAt','-v','ON_ERROR_STOP=1','-U','quantlab','-d','quantlab_community',data=s.encode()).decode().strip()
migration="""BEGIN;
SET LOCAL lock_timeout='3s';
SET LOCAL statement_timeout='10s';
ALTER TABLE public.community_content ADD COLUMN IF NOT EXISTS extra JSONB NOT NULL DEFAULT '{}';
COMMIT;"""
column="""select count(*)=1 from information_schema.columns where table_schema='public' and table_name='community_content' and column_name='extra' and data_type='jsonb' and is_nullable='NO' and column_default='''{}''::jsonb';"""
