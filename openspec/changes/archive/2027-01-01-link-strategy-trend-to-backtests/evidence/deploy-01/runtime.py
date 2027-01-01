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

home=P('/opt/quantlab')
web=P('/var/www/quantlab')
cur=web/'current'
old=web/'releases/web-boards-7d624ab0-0101-03'
bk=home/'backups/trend-c85d8002-0101-01'
new=web/'releases/web-trend-7269807a-0101-01'
expected={'gateway':'0d809796538256852698135491ca100bb7fa8d1c80069ef3c5951e5a6367566a','backtest':'e6967c799ceb20496a5e45265c15cf938958b1f925acb2c15095fb4989f5f420'}
prevhash='42427d37f14d02791b0a9eccba699a7730afc9a1a73bee9b2e9593d24231af92'
def binary(s):return home/'bin'/s
def mainpid(s):return int(run('systemctl','show','-p','MainPID','--value','quantlab@'+s))
def running(d):
    for s,h in d.items():
        pid=mainpid(s)
        require(pid>1 and checksum(binary(s))==checksum('/proc/%s/exe'%pid)==h,'running '+s)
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
import tempfile,signal,struct
def timeout(*a):raise TimeoutError()
signal.signal(signal.SIGALRM,timeout)
def expect_line(label):
    signal.alarm(600)
    b=sys.stdin.buffer.readline(256)
    signal.alarm(0)
    require(b==label.encode()+b'\n','no '+label)
def emit(*a):print(*a,flush=True)
def archive(payload,digest,manifest):
    require(sha(payload)==digest,'archive digest')
    result={}
    with tarfile.open(fileobj=io.BytesIO(payload),mode='r:gz') as f:
        for p in f:
            if P(p.name).name.startswith('._'):
                require(p.isfile() and f.extractfile(p).read(4)==bytes.fromhex('00051607'),'metadata')
                continue
            if p.isdir():continue
            p.name=str(P(p.name))
            require(p.isfile() and p.name not in result and p.name in manifest and '..' not in P(p.name).parts and not P(p.name).is_absolute(),'member')
            v=f.extractfile(p).read()
            require(sha(v)==manifest[p.name],'member digest')
            result[p.name]=v
    require(set(result)==set(manifest),'incomplete')
    return result
def atomic(path,content,mode,uid=0,gid=0):
    require(path.parent.resolve()==path.parent and not path.is_symlink(),'unsafe path')
    fd,name=tempfile.mkstemp(dir=path.parent,prefix='.ql-trend-c85d8002-')
    with os.fdopen(fd,'wb') as f:
        st=os.fstat(fd)
        emit('atomic',name,st.st_dev,st.st_ino,'to',path)
        f.write(content)
        f.flush()
        os.fsync(fd)
        os.fchown(fd,uid,gid)
        os.fchmod(fd,mode)
    require(os.lstat(name).st_ino==st.st_ino,'temp identity')
    os.replace(name,path)
    require(not os.path.lexists(name),'atomic rename')
def link(to):
    tmp=web/'.current-web-trend-7269807a-0101-01'
    os.symlink(to,tmp)
    st=tmp.lstat()
    emit('link',tmp,st.st_dev,st.st_ino,'to',to)
    require(tmp.is_symlink() and tmp.resolve()==to,'wrong target')
    os.replace(tmp,cur)
    require(cur.resolve()==to and not os.path.lexists(tmp),'current')
def get(url):
    return run('curl','--noproxy','*','-fsS','--max-time','8',url)
def health():
    for base in ['http://127.0.0.1:8000','http://127.0.0.1']:
        require(json.loads(get(base+'/healthz'))['status']=='ok','health')
    obj=json.loads(get('http://127.0.0.1/api/v1/dashboard/metrics'))
    require(obj['code']==0 and 'today_backtests' in obj['data'],'dashboard')
def retry(fn):
    for _ in range(30):
        try:fn();return
        except Exception:
            time.sleep(1)
    fn()

import socket
ports={'backtest':[8092,8093],'gateway':[8000,18081]}
def check_unit(s,h):
    running({s:h})
    run('systemctl','is-active','quantlab@'+s)
    for port in ports[s]:
        with socket.create_connection(('127.0.0.1',port),2):pass
    if s=='gateway':health()
def prepareweb(w):
    new.mkdir()
    for n,v in w.items():
        path=new/n
        require(new in path.parents and path.resolve()==path,'unsafe')
        path.parent.mkdir(parents=True,exist_ok=True)
        with path.open('xb') as f:f.write(v)
    run('cp','-an',str(old/'assets')+'/.',str(new/'assets')+'/')
    run('chmod','-R','a+rX',str(new))
    actual=files(new)
    require(all(actual.get(k)==v for k,v in fm.items()),'new files')
    require(all(actual.get(k)==v for k,v in previous.items() if k.startswith('assets/')),'prior assets')
    emit('staged assets',len(actual),'new manifest',len(fm))
def webcheck():
    require(cur.resolve()==new,'web drift')
    for path in ['/','/community','/trainings','/backtests','/strategies']:
        require(sha(get('http://127.0.0.1'+path))==fm['index.html'],'entry '+path)
def change(s,v,digest):
    p=binary(s)
    _,uid,gid,mode=snap[str(p)]
    atomic(p,v,mode,uid,gid)
    run('systemctl','restart','quantlab@'+s,timeout=120)
    retry(lambda:check_unit(s,digest))
    emit('service',s,'PASS',now())
def note(p,value):
    with p.open('x') as f:
        json.dump(value,f,sort_keys=True);f.flush();os.fsync(f.fileno())

def idle():
    query="select count(*) from backtest_job where status not in ('FAILED','CANCELLED','COMPLETED')"
    n=run('docker','exec',db,'psql','-XAt','-v','ON_ERROR_STOP=1','-U','quantlab','-d','quantlab_backtest','-c',query)
    require(n.strip()==b'0','active jobs')
def original():
    require(cur.is_symlink() and cur.resolve()==old and checksum(cur/'index.html')==prevhash,'original web')
    require(checksum(home/'backups/boards-c4e49443-0101-03/receipt.json')=='466a180914ee037f177273e6592b6f03221d053920ca669c5db2ee28e4800c23','revision')
    running(expected)
    for s,h in expected.items():check_unit(s,h)
    run('nginx','-t')
    idle()
def snapshot():
    pins=[binary(s) for s in ports]+[home/'config'/(s+'.yaml') for s in ports]+[P('/etc/systemd/system/quantlab@.service')]
    out={}
    for p in pins:
        st=p.lstat()
        require(stat.S_ISREG(st.st_mode) and p.resolve()==p,'file type')
        out[str(p)]=[checksum(p),st.st_uid,st.st_gid,stat.S_IMODE(st.st_mode)]
    return out
def backup():
    require(not os.path.lexists(bk) and bk.parent.resolve()==bk.parent,'fresh backup')
    bk.mkdir(mode=0o700)
    for p in snap:
        f=bk/P(p).relative_to('/')
        f.parent.mkdir(parents=True,exist_ok=True)
        shutil.copy2(p,f)
    note(bk/'files.json',snap)
    note(bk/'old-web.json',dict(path=str(old),files=previous))
    verify_backup()
    emit('backup verified',bk,len(snap),len(previous))
def verify_backup():
    for p,row in snap.items():
        require(checksum(bk/P(p).relative_to('/'))==row[0],'backup digest')
    require(json.loads((bk/'files.json').read_text())==snap and json.loads((bk/'old-web.json').read_text())['files']==files(old),'backup manifest')
def baseline():
    original()
    require(snapshot()==snap and not os.path.lexists(new),'drift')
    require(not (bk/'started.json').exists(),'prior start')
def smoke():
    for s,h in updated.items():check_unit(s,h)
    for kind in ('report','benchmark'):
        x=run('curl','--max-time','8','-sS','-o','/dev/null','-w','%{http_code}','http://127.0.0.1/api/v1/backtests/269/'+kind)
        require(x==b'401','guest '+kind)
    run('nginx','-t')
def logs():
    for s in ports:
        rows=run('journalctl','-u','quantlab@'+s,'--since','@'+str(start),'-o','cat','--no-pager').lower().splitlines()
        bad=sum(any(term in r for term in [b'panic:',b'fatal error:',b'failed to start',b'main process exited, code=exited, status=1/']) for r in rows)
        emit('journal',s,len(rows),'fatal',bad)
        require(not bad,'fatal journal')
def deploy():
    note(bk/'started.json',dict(at=now(),backend=bh,web=fh))
    touched=[]
    try:
        prepareweb(w)
        idle()
        for s in ports:
            require(checksum(binary(s))==expected[s],'service drift')
            touched.append(s)
            change(s,b[s],updated[s])
        retry(smoke)
        emit('BACKEND',now())
        expect_line('WEB')
        require(cur.resolve()==old,'web changed')
        link(new)
        webcheck()
        smoke()
        emit('ACTIVE',now())
        expect_line('VERIFIED')
        smoke()
        webcheck()
        logs()
        verify_backup()
        note(bk/'receipt.json',dict(at=now(),commit=bc,attempt=bk.name,artifact=bh,services=updated,web=dict(commit=fc,artifact=fh,attempt=new.name,path=str(new)),smoke='pass',backup=str(bk)))
    except BaseException as ex:
        emit('STOP',type(ex).__name__,now())
        if cur.resolve()==new:link(old)
        require(cur.resolve()==old,'unknown web')
        for s in touched:
            digest=checksum(binary(s))
            require(digest in [expected[s],updated[s]],'third revision')
            if digest!=expected[s]:
                v=(bk/binary(s).relative_to('/')).read_bytes()
                require(sha(v)==expected[s],'old binary')
                change(s,v,expected[s])
        retry(health)
        running(expected)
        require(sha(get('http://127.0.0.1/'))==prevhash,'restore')
        note(bk/'rollback.json',dict(at=now(),services=expected,web=str(old)))
        emit('RESTORED',now())
        raise
    emit('SUCCESS',checksum(bk/'receipt.json'),now(),shutil.disk_usage(home).free)

