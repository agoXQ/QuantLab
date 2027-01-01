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
bk=home/'backups/tracking-715083be-0101-02'
web=P('/var/www/quantlab')
cur=web/'current'
old=web/'releases/web-trend-7269807a-0101-01'
new=web/'releases/web-tracking-5861ea01-0101-02'
ng=P('/etc/nginx/conf.d/quantlab.conf')
worker=P('/etc/quantlab-forward/worker.env')
expected={'backtest':'a44c0786bceaa3876fbce8bf18eee607ce427992aba423e71a72d8e1b0e9c42d','gateway':'b96da092e2998280f8b4e6698f6e4ee225bbb540f730825f76becec5355beaa5'}
def binary(s):return home/'bin'/s
def mainpid(s):return int(run('systemctl','show','-p','MainPID','--value','quantlab@'+s))
def running(d):
    for s,h in d.items():
        pid=mainpid(s)
        require(pid>1 and checksum(binary(s))==checksum('/proc/%s/exe'%pid)==h,'running '+s)
def original():
    st=cur.lstat()
    require(cur.is_symlink() and cur.resolve()==old and (st.st_dev,st.st_ino,int(st.st_ctime))==(64514,656005,1798810332),'web changed')
    require(checksum(old/'index.html')=='09c0992261c1cec5291194661d1cfa0954ae5eec983c0422f1ec446d22bcad1d','web index')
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
    require(checksum(home/'backups/trend-c85d8002-0101-01/receipt.json')=='0364196703ffa7e21449993a5f880199591c5103b8b7f5e3bf9cc048dad8fcba','prior receipt')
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
    fd,name=tempfile.mkstemp(dir=path.parent,prefix='.ql-tracking-715083be-')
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
    tmp=web/'.current-web-tracking-5861ea01-0101-02'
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
    for path in ['/','/forward','/forward/arena','/community','/trainings','/backtests','/strategies']:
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


def logs():
    for s in ports:
        rows=run('journalctl','-u','quantlab@'+s,'--since','@'+str(start),'-o','cat','--no-pager').lower().splitlines()
        bad=sum(any(term in r for term in [b'panic:',b'fatal error:',b'failed to start',b'main process exited, code=exited, status=1/']) for r in rows)
        emit('journal',s,len(rows),'fatal',bad)
        require(not bad,'fatal journal')

def account():
    require(run(*pg,'psql','-XAt','-v','ON_ERROR_STOP=1','-U','quantlab','-d','quantlab_user','-c','select count(*) from app_user where id=1 and status=1').strip()==b'1','admin status')
def backup():
    global snap

    baseline()
    idle()
    require(bk.parent.resolve()==bk.parent,'backup path')
    bk.mkdir(mode=0o700)
    print(now(),'backup',bk,flush=True)
    paths=[ng,worker,P('/etc/systemd/system/quantlab@.service')]
    for name in expected:
        paths.extend([binary(name),home/('config/'+name+'.yaml')])
    for s in expected:
        paths.extend(sorted(P('/etc/systemd/system/quantlab@'+s+'.service.d').glob('*.conf')))
    snap={}
    for p in paths:
        require(p.is_file() and p.resolve()==p,'check source path')
        dst=bk/p.relative_to('/')
        dst.parent.mkdir(parents=True,exist_ok=True)
        shutil.copy2(p,dst)
        require(checksum(dst)==checksum(p),'copy')
        st=p.stat()
        snap[str(p)]=[checksum(p),st.st_uid,st.st_gid,stat.S_IMODE(st.st_mode)]
    (bk/'files.json').write_text(json.dumps(snap))
    (bk/'web.json').write_text(json.dumps(files(old)))
    (bk/'timers.txt').write_bytes(run('systemctl','list-timers','quantlab-*','--all','--no-pager'))
    (bk/'units.txt').write_bytes(run('systemctl','list-units','quantlab@*','--no-pager'))

    with (bk/'backtest.dump').open("xb") as f:
        sp.run([*pg,'pg_dump','-U','quantlab','-Fc','--no-owner','--no-privileges','--lock-wait-timeout=4000','quantlab_backtest'],stdout=f,check=True,timeout=220)
        f.flush()
        os.fsync(f.fileno())
    print('dump',checksum(bk/'backtest.dump'),(bk/'backtest.dump').stat().st_size,flush=True)
    print('before',metrics(),flush=True)

    baseline()
    require(not (bk/'verified.json').exists(),'already verified')
    snap=json.loads((bk/'files.json').read_text())
    for f,val in snap.items():require(checksum(f)==checksum(bk/P(f).relative_to('/'))==val[0],'backup mismatch')
    require(files(old)==json.loads((bk/'web.json').read_text()),'old web')
    image=run('docker','inspect','-f','{{.Image}}',db).decode().strip()
    require(image=='sha256:f51ef2d1f65ca79c1226b226a86cc91768d1782dafbd825cb9478bd173f2f8b5','db image')
    tmp=run('docker','run','--rm','--network','none','--memory','512m','--cpus','1','-d','--name','ql-restore-tracking-715083be-02','-e','POSTGRES_USER=quantlab','-e','POSTGRES_DB=quantlab_backtest','-e','POSTGRES_HOST_AUTH_METHOD=trust',image,'-c','listen_addresses=','-c','shared_preload_libraries=monitor').decode().strip()
    require(len(tmp)==64 and tmp!=db,'temp container')
    try:
        for i in range(70):
            try:
                if sql("select 1",tmp)=='1' and b'postgres' in run('docker','exec',tmp,'cat','/proc/1/comm'):break
            except sp.CalledProcessError:pass
            time.sleep(.5)
        else:raise RuntimeError("isolation")
        with (bk/'backtest.dump').open('rb') as f:
            r=sp.run(['docker','exec','-i',tmp,'pg_restore','--exit-on-error','--no-owner','--no-acl','-U','quantlab','-d','quantlab_backtest'],stdin=f,stderr=sp.PIPE,timeout=210)
            if r.returncode:
                print([l[:125] for l in r.stderr.decode().splitlines() if 'ERROR:' in l][:1])
            require(not r.returncode,'restore')
        print('restored',metrics(tmp))
        require(metrics(tmp)==metrics(),'metrics drift')
        for i in range(2):
            t=time.monotonic()
            sql(ddl,tmp)
            print("migration",i+1,time.monotonic()-t)
        require(sql("begin;insert into forward_owner_locks values (1);select count(*) from forward_owner_locks;rollback;",tmp)=='1','RW')
        require(sql("select (select count(*) from forward_schedule_state)=1 and not exists(select from forward_accounts where removed_at is not null) and not exists(select from forward_contest_admins)",tmp)=='t','defaults')
        require(metrics(tmp)==metrics(),'preserve')
    finally:
        run('docker','stop','-t','5',tmp)
    meta={p.name:checksum(p) for p in bk.iterdir() if p.is_file()}
    (bk/'verified.json').write_text(json.dumps(meta,sort_keys=True))
    print(now(),'verified',checksum(bk/'verified.json'),'files',len(snap),'web',len(json.loads((bk/'web.json').read_text())))
def smoke():
    for s,h in updated.items():check_unit(s,h)
    for path in ['backtests/269/report','backtests/269/benchmark','forward/accounts','forward/admin/seasons']:
        code=run('curl','--max-time','8','-sS','-o','/dev/null','-w','%{http_code}','http://127.0.0.1/api/v1/'+path)
        require(code==b'401','guest '+path)
    run('nginx','-t')
    require(sql("select count(*)=1 and bool_and(owner_id=1 and enabled) from forward_contest_admins")=='t','admin grant')
    require(json.loads(get('http://127.0.0.1/api/v1/forward/seasons'))['code']==0,'seasons')
def monthly():
    r=json.loads(get('http://127.0.0.1/api/v1/forward/seasons'))['data']
    require(r['schedule_state']=='ready','schedule')
    rows=r['items']
    require(len(rows)==2 and all(i['can_register'] and i['kind']=='monthly' and float(i['capital'])==1000000 for i in rows),'registration')
    require(sql("""select count(distinct month_key)=2 and bool_and((starts+time '09:30') at time zone 'Asia/Shanghai' >=opened_at+interval '48 hours') from forward_seasons where kind='monthly'""")=='t','48h')
    emit('seasons',[(i['start_date'],i['end_date'],i['capital'],i['can_register']) for i in rows])
def setting(path,content):
    _,uid,gid,mode=snap[str(path)]
    atomic(path,content,mode,uid,gid)
def switch():
    note(bk/'started.json',dict(at=now(),backend=bh,web=fh))
    touched=False
    prior=worker.read_bytes()
    newenv=prior+b'\nFORWARD_MONTHLY_ENABLED=true\n'
    try:
        baseline()
        prepareweb(w)
        original()
        running(expected)
        account()
        idle()
        require(metrics()==before,'account change')
        touched=True
        run('systemctl','stop','quantlab@gateway',timeout=100)
        idle()
        run('systemctl','stop','quantlab@backtest',timeout=100)
        idle()
        account()
        require(metrics()==before,'account drift')
        sql("BEGIN; SET LOCAL lock_timeout='4s'; SET LOCAL statement_timeout='12s';\n"+ddl+"\nINSERT INTO forward_contest_admins(owner_id,enabled) VALUES(1,true);COMMIT;")
        require(metrics()==before,'migration check')
        emit('migration and administrator 1 verified',now())
        for s in ports:
            require(checksum(binary(s))==expected[s],'service changed')
            change(s,b[s],updated[s])
        retry(smoke)
        emit('BACKEND',now())
        expect_line('WEB')
        original()
        link(new)
        webcheck()
        smoke()
        emit('ACTIVE',now())
        expect_line('MONTHLY')
        idle()
        require(worker.read_bytes()==prior,'worker drift')
        setting(worker,newenv)
        run('systemctl','restart','quantlab@backtest',timeout=100)
        retry(lambda:check_unit('backtest',updated['backtest']))
        retry(monthly)
        smoke()
        emit('SCHEDULED',now())
        expect_line('VERIFIED')
        smoke()
        monthly()
        webcheck()
        logs()
        require(worker.read_bytes()==newenv and cur.resolve()==new,'configuration')
        note(bk/'receipt.json',dict(at=now(),commit=bc,attempt=bk.name,artifact=bh,services=updated,web=dict(commit=fc,artifact=fh,attempt=new.name,path=str(new)),smoke='pass',backup=str(bk),migration=sha(ddl.encode()),admin=1,monthly=True))
    except BaseException:
        if not touched or (bk/'receipt.json').exists():raise
        emit('failure checking safe recovery',now())
        require(cur.resolve() in [old,new] and worker.read_bytes() in [prior,newenv],'unexpected revision')
        for s in ports:require(checksum(binary(s)) in [expected[s],updated[s]],'third revision')
        if worker.read_bytes()==newenv:
            setting(worker,prior)
            run('systemctl','restart','quantlab@backtest',timeout=100)
        idle()
        def safe():
            if sql("select to_regclass('forward_schedule_state') is null")=='t':return True
            return metrics()==before and sql("""select not exists(select from forward_accounts where removed_at is not null)
                and not exists(select from forward_season_audit) and not exists(select from forward_seasons)
                and not exists(select from forward_owner_locks)""")=='t'
        if not safe():
            emit('cannot downgrade with new data, scheduler disabled, retaining compatible release')
            raise
        run('systemctl','stop','quantlab@gateway',timeout=100)
        if not safe():
            run('systemctl','start','quantlab@gateway',timeout=100)
            raise
        if cur.resolve()==new:link(old)
        if sql("select to_regclass('forward_contest_admins') is not null")=='t':
            sql('update forward_contest_admins set enabled=false where owner_id=1 and enabled')
        for s in ports:
            prev=(bk/binary(s).relative_to('/')).read_bytes()
            require(sha(prev)==expected[s],'backup')
            change(s,prev,expected[s])
        health()
        require(cur.resolve()==old,'link')
        note(bk/'rollback.json',dict(at=now(),status='verified',services=expected))
        emit('ROLLED BACK')
        raise
    emit('SUCCESS',checksum(bk/'receipt.json'),now(),shutil.disk_usage(home).free)
