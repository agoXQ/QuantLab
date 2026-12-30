"""Single approved production batch. Sent over SSH by run_release.py."""
import os,sys,io,socket,datetime,time,fcntl,subprocess,shutil,tarfile,hashlib,signal,re,traceback,stat
from pathlib import Path as P
from zoneinfo import ZoneInfo
from http.client import HTTPConnection
import json

def check(ok,why):
    if not ok: raise RuntimeError(why)
def now(): return datetime.datetime.now(ZoneInfo('Asia/Shanghai'))
def sha(b): return hashlib.sha256(b).hexdigest()
def digest(p):
    h=hashlib.sha256()
    with open(p,'rb') as f:
        for data in iter(lambda:f.read(1024*1024),b''): h.update(data)
    return h.hexdigest()
def manifest(items):
    return sha(''.join(items[k]+'  '+k+'\n' for k in sorted(items)).encode())
def contents(folder):
    m={}
    for f in folder.rglob('*'):
        check(not f.is_symlink(),'symlink in release')
        if f.is_dir(): continue
        check(f.is_file(),'unexpected file type')
        m[f.relative_to(folder).as_posix()]=digest(f)
    return m
def run(*cmd,data=None,timeout=25,out=subprocess.PIPE,src=None):
    p=subprocess.run([str(x) for x in cmd],input=data,stdin=src if src else (subprocess.DEVNULL if data is None else None),
                     stdout=out,stderr=subprocess.PIPE,timeout=timeout)
    if p.returncode:
        text=p.stderr.decode(errors='replace')
        for msg in text.splitlines():
            if 'ERROR:' in msg:
                safe=re.sub(r'"[^"]*"|\x27[^\x27]*\x27|\d+', '<value>',msg.split('ERROR:',1)[1])
                if re.fullmatch(r'[a-zA-Z :_.<>()/,-]+',safe):print('restore reason',safe[:130])
        reason=[x for x in ['does not exist','out of shared memory','unrecognized configuration parameter','already exists','could not execute query','extension','permission denied','connection refused','could not connect','No such file','No space left','invalid command','authentication failed','role ','fatal error','database system is starting','failed to initialize','unsupported version','executable file not found'] if x.lower() in text.lower()]
        stage_error=re.findall(r'FAIL isolated reactions [a-z ]+',text)
        raise RuntimeError('command '+str(cmd[0])+' '+str(cmd[1])[:25]+' rc '+str(p.returncode)+' '+repr(reason+stage_error))
    return (p.stdout or b'').decode().strip()
def ctl(*a):return run('systemctl',*a,timeout=75)
def journal(*fields):
    line=now().isoformat(timespec='seconds')+' '+' '.join(map(str,fields))
    if logpath:
        with logpath.open('a') as log: log.write(line+'\n')
    try: print(line,flush=True)
    except BrokenPipeError: pass
def step(label,delay=100):
    print('@'+label,flush=True)
    signal.alarm(delay)
    try: check(sys.stdin.buffer.readline(128).strip()==('OK '+label).encode(),'controller '+label)
    finally: signal.alarm(0)
def interrupted(*a):raise RuntimeError('controller timeout')
def state(p):return (p.stat().st_dev,p.stat().st_ino)
def safe_dir(p):
    check(p.is_absolute() and p.resolve()==p and not p.exists() and not p.is_symlink(),'unexpected path '+str(p))
    p.mkdir(mode=0o700)
    journal('created',p,'dev,inode',state(p))
    return state(p)
def unit(n):return 'quantlab@'+n+'.service'
def prop(n,k):return ctl('show',unit(n),'-p',k,'--value')
def active():
    return sorted(x.split()[0] for x in ctl('list-units','--state=active','--no-legend','--plain','--no-pager','quantlab@*.service').splitlines())
def timers():return ctl('list-timers','--all','--no-pager','--no-legend','quantlab-*')
def timer_names():return sorted(re.findall(r'quantlab-[\w@.-]+\.timer\b',timers()))
def serving(n,h):
    pid=int(prop(n,'MainPID'))
    check(pid>1 and prop(n,'ActiveState')=='active' and prop(n,'NRestarts')=='0',n+' status')
    check(h==digest(bin_dir/n)==digest('/proc/%d/exe'%pid),n+' digest')
    return pid
def call(path,port=80,status=200):
    conn=HTTPConnection('127.0.0.1',port,timeout=8)
    try:
        conn.request('GET',path,headers={'Host':'quantlab.wang','Connection':'close'})
        r=conn.getresponse()
        check(r.status==status,'HTTP '+path+' '+str(r.status))
        return r.read()
    finally:conn.close()
def health(count=1):
    for port in [8000,80]:
        check(json.loads(call('/healthz',port))['status']=='ok','health')
    lat=[]
    for i in range(count):
        t=time.monotonic()
        r=json.loads(call('/api/v1/dashboard/metrics'))
        check(r['code']==0 and 'today_backtests' in r['data'],'dashboard')
        lat.append(round(1000*(time.monotonic()-t)))
    journal('healthy dashboard 200 ms',lat)
def pgsql(cid,db,q):
    return run('docker','exec','-i',cid,'psql','-XAtq','-w','-v','ON_ERROR_STOP=1','-U','quantlab','-d','quantlab_'+db,
        data=("BEGIN READ ONLY; SET LOCAL lock_timeout='500ms'; SET LOCAL statement_timeout='5s';"+q+";ROLLBACK;").encode())
def idle():
    check(15<=now().hour or now().hour<8,'non-trading window')
    check(not re.search(r'quantlab-(market-(sync|breadth|backfill|history)|chart-|external@|verified|maintain)',ctl('list-units','--type=service','--state=activating,active','--no-legend','--plain','quantlab-*')),'scheduled job active')
    check(pgsql(pg,'backtest',"""select
    (select count(*) from backtest_job where status not in ('COMPLETED','FAILED','CANCELLED'))+
    (select count(*) from backtest_dispatch where due is not null or lease_until>now())+
    (select count(*) from pg_stat_activity where xact_start<now()-interval '60 seconds')+
    (select count(*) from pg_locks where not granted)""")=='0','jobs or locks')
def dbcheck(cid):
    c=pgsql(cid,'community',"""select count(*),
    count(*) filter (where like_count is distinct from coalesce(l.n,0) or favorite_count is distinct from coalesce(f.n,0)
        or id not between 1 and 9007199254740991 or like_count not between 0 and 9007199254740991
        or favorite_count not between 0 and 9007199254740991),
    (select count(*) from pg_constraint where convalidated and conrelid in
      ('community_content_like'::regclass,'community_content_favorite'::regclass)
        and pg_get_constraintdef(oid) in ('PRIMARY KEY (content_id, user_id)','FOREIGN KEY (content_id) REFERENCES community_content(id)')),
    (select count(*) from community_content_like a where not exists(select from community_content where id=a.content_id))+
    (select count(*) from community_content_favorite a where not exists(select from community_content where id=a.content_id)),
    (select count(*) from pg_index where not indisvalid or not indisready),
    (select count(*) from community_comment),
    (select count(*) from community_content_like),(select count(*) from community_content_favorite)
    from community_content p left join (select content_id,count(*) n from community_content_like group by content_id) l on l.content_id=p.id
    left join (select content_id,count(*) n from community_content_favorite group by content_id) f on f.content_id=p.id""").split('|')
    check(len(c)==8 and c[1:5]==['0','4','0','0'],'community relations')
    f=pgsql(cid,'formula',"""select
    (select count(*) from saved_formula f where not exists(select from saved_formula_revision r where r.formula_id=f.id)),
    (select count(*) from pg_trigger where tgrelid='saved_formula'::regclass and tgname='trg_saved_formula_revision' and tgenabled='O'),
    (select column_default like '%tdx_daily_v1%' from information_schema.columns where table_schema='public' and table_name='saved_formula' and column_name='formula_profile'),
    to_regclass('public.idx_formula_compile_log_hash') is not null,
    (select count(*) from pg_index where not indisvalid or not indisready),
    (select count(*) from saved_formula),(select count(*) from saved_formula_revision)""").split('|')
    check(len(f)==7 and f[:5]==['0','1','t','t','0'],'formula schema')
    journal('DB','live' if cid==pg else 'isolated','posts',c[0],'mismatches=0 orphan=0 unrevisioned=0 FK,PK,trigger,index OK')
    return c,f
def baseline():
    idle()
    check(current.is_symlink() and current.resolve()==previous and digest(site)==cfg['site'],'web baseline')
    check(digest(oldreceipt)=='5861966367ced62af2af355ed841315564905082c70959179fe450b5f33cbf20','previous receipt')
    check(manifest(contents(previous))==web['old'],'old web manifest')
    check(len(active())==12 and active()==initial_services and timer_names()==initial_timers,'service inventory')
    for n,h in cfg['old'].items():check(serving(n,h)==oldpid[n],n+' changed')
    check(shutil.disk_usage(base).free>2*1024**3,'disk headroom')
    check(int(re.search(r'MemAvailable:\s*(\d+)',P('/proc/meminfo').read_text())[1])>700000,'memory')
    run('nginx','-t')
    dbcheck(pg)
    health(3)
    journal('observed',previous,cfg['archives'][0]['base'],cfg['archives'][1]['base'],oldpid,'no jobs/locks')
def receive():
    for a in cfg['archives']:
        path=stage/a['file']
        signal.alarm(480)
        try:
            with path.open('xb') as f:
                left=a['size']
                while left:
                    buf=sys.stdin.buffer.read(min(left,1024**2))
                    check(buf,'partial input')
                    f.write(buf);left-=len(buf)
        finally:signal.alarm(0)
        check(digest(path)==a['artifact'],'archive hash')
        dest=stage/('bin' if 'amd64' in a['file'] else 'web')
        dest.mkdir()
        with tarfile.open(path) as t:
            for m in t:
                name=P(m.name)
                check(name.parts and name.parts[0]=='dist' and '..' not in name.parts and not name.is_absolute() and (m.isdir() or m.isfile()),'tar path')
                p=dest.joinpath(*name.parts[1:])
                if m.isdir():p.mkdir(exist_ok=True,parents=True)
                else:
                    p.parent.mkdir(parents=True,exist_ok=True)
                    with p.open('xb') as f:shutil.copyfileobj(t.extractfile(m),f)
        journal('verified',a['file'],a['artifact'])
    check(contents(stage/'bin')==cfg['target'],'binaries')
    check(manifest(contents(stage/'web'))==web['current'],'new Web')

def backup():
    for n in cfg['target']:
        shutil.copy2(bin_dir/n,back/n)
        check(digest(back/n)==cfg['old'][n],'backup binary')
        shutil.copy2(base/'config'/(n+'.yaml'),back/(n+'.yaml'))
        check(digest(base/'config'/(n+'.yaml'))==digest(back/(n+'.yaml')),'config backup')
        (back/(n+'.unit')).write_text(ctl('cat',unit(n))+'\n')
        check((back/(n+'.unit')).stat().st_size>0,'unit backup')
    shutil.copy2(site,back/'quantlab.conf')
    check(digest(back/'quantlab.conf')==cfg['site'],'site backup')
    (back/'state').write_text(str(previous)+'\n'+str(oldpid)+'\n'+str(initial_services)+'\n'+timers())
    shutil.copytree(previous,back/'web')
    check(manifest(contents(back/'web'))==web['old'],'site copy')
    journal('verified backups of units, config, binaries, old link and site')
def web_dirs():
    for p,first,second,target in [(nxt,stage/'web',previous,'merged'),(bridge,previous,stage/'web','reverse')]:
        safe_dir(p)
        shutil.copytree(first,p,dirs_exist_ok=True)
        for f in (second/'assets').rglob('*'):
            if not f.is_file():continue
            new=p/f.relative_to(second)
            if not new.exists():
                new.parent.mkdir(parents=True,exist_ok=True)
                shutil.copy2(f,new)
            else: check(digest(new)==digest(f),'asset collision')
        for f in [p,*p.rglob('*')]: f.chmod(0o755 if f.is_dir() else 0o644)
        check(manifest(contents(p))==web[target],'staged '+target)
        journal('validated',p,web[target])
def swap(src,dst,mode,expected):
    check(dst.is_file() and not dst.is_symlink() and digest(dst)==expected,'target changed '+dst.name)
    tmp=dst.with_name('.'+dst.name+'-'+batch)
    with tmp.open('xb') as f,src.open('rb') as s:
        shutil.copyfileobj(s,f);f.flush();os.fsync(f.fileno())
    tmp.chmod(mode)
    check(digest(tmp)==digest(src) and digest(dst)==expected,'swap guard')
    os.replace(tmp,dst)
def link(new,old,key):
    check(manifest(contents(new))==web[key] and current.is_symlink() and current.resolve()==old,'link guard')
    tmp=current.with_name('.switch-'+batch)
    tmp.symlink_to(new)
    check(current.resolve()==old,'third party Web')
    os.replace(tmp,current)
    check(current.resolve()==new,'link verification')
    journal('current',new)
def old_workers():
    return {int(x.split()[0]) for x in run('ps','-eo','pid,args').splitlines() if re.match(r'^\s*\d+ nginx: worker process',x)}
def gate(on):
    global gated
    original=back/'quantlab.conf'
    check(digest(original)==cfg['site'],'site backup guard')
    if on:
        check(digest(site)==cfg['site'],'vhost changed')
        gated=True
        swap(stage/'maintenance',site,0o644,cfg['site'])
    else:
        if digest(site)!=cfg['site']:swap(original,site,0o644,gate_hash)
    run('nginx','-t')
    before=old_workers()
    ctl('reload','nginx')
    for _ in range(180):
        if not before.intersection(old_workers()) and old_workers():break
        time.sleep(.25)
    else:raise RuntimeError('Nginx workers not drained')
    check(digest(site)==(gate_hash if on else cfg['site']),'site check')
    check(json.loads(call('/healthz'))['status']=='ok','local access')
    gated=on
    journal('maintenance' if on else 'restored vhost',digest(site),'old workers drained')
def drained():
    idle()
    for _ in range(30):
        q=pgsql(pg,'community',"""select count(*) from pg_stat_activity where
        datname in ('quantlab_community','quantlab_formula') and pid<>pg_backend_pid()
        and (state like 'idle in transaction%' or state='active')""")
        if q=='0':
            time.sleep(.5)
            if pgsql(pg,'community',"""select count(*) from pg_stat_activity where datname in
              ('quantlab_community','quantlab_formula') and pid<>pg_backend_pid() and xact_start is not null""")=='0':
                journal('write drain checked');return
        time.sleep(.5)
    raise RuntimeError('inflight work')
def dumps():
    for db in ['community','formula']:
        dest=back/(db+'.dump')
        with dest.open('xb') as f:
            run('docker','exec',pg,'pg_dump','-U','quantlab','-w','-Fc','-Z1','--lock-wait-timeout=3s','-d','quantlab_'+db,out=f,timeout=90)
            f.flush();os.fsync(f.fileno())
        with dest.open('rb') as f:run('docker','exec','-i',pg,'pg_restore','--list',src=f)
        check(dest.stat().st_size>1024,'dump size')
        journal('dump',db,dest.stat().st_size,digest(dest))
    (back/'checksums').write_text(''.join(digest(p)+'  '+p.name+'\n' for p in sorted(back.iterdir()) if p.is_file() and p.name!='execution.log'))
    run('sync','-f',back)
def isolated(reference):
    name='ql-'+batch
    cid=run('docker','run','--pull=never','--rm','--name',name,'-d','--network','none','--label','ql.batch='+batch,
         '--memory','512m','--cpus','1','--tmpfs','/var/lib/postgresql/data:rw,nosuid,nodev,size=240m',
         '-e','POSTGRES_USER=quantlab','-e','POSTGRES_HOST_AUTH_METHOD=trust',cfg['image'],
         'postgres','-c','listen_addresses=127.0.0.1','-c','shared_buffers=24MB','-c','compute_query_id=on','-c','shared_preload_libraries=monitor')
    check(re.fullmatch('[a-f0-9]{64}',cid) and cid!=pg and not cid.startswith(pg),'isolated container identity')
    def inside(*args,**kw):return run('docker','exec','-i',cid,*args,**kw)
    try:
        fmt='{{.HostConfig.NetworkMode}} {{.State.Pid}} {{.Image}} {{index .Config.Labels "ql.batch"}}'
        mode,pid,img,tag=run('docker','inspect','-f',fmt,cid).split()
        check(mode=='none' and int(pid)>1 and img==cfg['image'] and tag==batch,'isolation')
        journal('isolated restore container',cid,'network=none')
        for _ in range(60):
            try:
                inside('pg_isready','-q','-h','127.0.0.1','-U','quantlab');break
            except RuntimeError:time.sleep(.5)
        else:raise RuntimeError('isolated PostgreSQL startup')
        for db in ('community','formula'):
            journal('restore',db)
            inside('createdb','-U','quantlab','quantlab_'+db)
            with (back/(db+'.dump')).open('rb') as f:
                inside('pg_restore','--exit-on-error','--no-owner','--no-privileges','-U','quantlab','-d','quantlab_'+db,src=f,timeout=80)
        restored=dbcheck(cid)
        if reference is not None:check(restored==reference,'restored counts')
        reference=restored
        path=stage/'qa'
        safe_dir(path)
        def reactions(op):
            out=run('nsenter','--net=/proc/'+pid+'/ns/net','python3',stage/'isolated_reactions.py',op,path,timeout=90)
            check(out.startswith('PASS'),'isolated test')
            journal(out)
        reactions('init')
        for n,port in [('community',8096),('formula',8098),('gateway',8000)]:
            if n!='gateway':
                options=dict(Name=n+'.rpc',ListenOn='127.0.0.1:'+str(port),Mode='test',
                    Log={'Mode':'console','Level':'error','ServiceName':n},
                    Postgres={'DSN':'postgres://quantlab@127.0.0.1:5432/quantlab_'+n+'?sslmode=disable','AutoMigrate':True})
                if n=='formula':options['HttpPort']=8081
                (path/(n+'.json')).write_text(json.dumps(options))
            for src in [stage/'bin'/n,path/(n+'.json')]:
                run('docker','cp',src,cid+':/tmp/'+src.name)
                inside('chown','postgres:postgres','/tmp/'+src.name)
                inside('chmod','500' if src.name==n else '400','/tmp/'+src.name)
            run('docker','exec','-d','--user','postgres','-e','GOMAXPROCS=1','-e','GOMEMLIMIT=64MiB','-e','QUANTLAB_HTTP_HOST=127.0.0.1',
                cid,'/tmp/'+n,'-f','/tmp/'+n+'.json')
            for _ in range(50):
                try:
                    run('nsenter','--net=/proc/'+pid+'/ns/net','python3','-c',
                        'import socket; socket.create_connection(("127.0.0.1",'+str(port)+'),1).close()')
                    break
                except RuntimeError:time.sleep(.3)
            else: raise RuntimeError('isolated '+n+' failed startup')
            journal('isolated original package ready',n)
        reactions('run')
        check(dbcheck(cid)==reference,'test data restoration')
    except BaseException as err:
        journal('isolation check failed',type(err).__name__,str(err)[:170] if isinstance(err,RuntimeError) else '',[(x.name,x.lineno) for x in traceback.extract_tb(err.__traceback__)[-4:]])
        raise
    finally:
        check(run('docker','inspect','-f','{{.Name}} {{.HostConfig.NetworkMode}} {{index .Config.Labels "ql.batch"}}',cid)=='/'+name+' none '+batch,'isolation cleanup guard')
        run('docker','stop','-t','15',cid,timeout=30)
        for _ in range(40):
            if not run('docker','ps','-aq','--filter','id='+cid):break
            time.sleep(.25)
        else: raise RuntimeError('isolation remains')
        journal('disposable DB stopped, tmpfs discarded')

def deadline():
    check(time.monotonic()-start<1200,'preserve 10 minutes for recovery')
def feed():
    r=json.loads(call('/api/v1/community/feed?limit=1',8000))
    check(r.get('code')==0 and r.get('data'),'community feed')
def restart(n,h):
    t=time.monotonic()
    ctl('restart',unit(n))
    for _ in range(100):
        try:
            for port in {'community':[8096],'formula':[8098,8081,9091],'gateway':[8000]}[n]:
                with socket.create_connection(('127.0.0.1',port),1):pass
            if n=='gateway':health()
            if n=='community':feed()
            break
        except (OSError,RuntimeError):time.sleep(.35)
    else:raise RuntimeError('startup '+n)
    pid=serving(n,h)
    output=run('journalctl','-u',unit(n),'_PID='+str(pid),'-n','100','--no-pager','-o','cat')
    check(not re.search(r'panic:|fatal error|falling back to in-memory|using in-memory|warning: (ensure schema|postgres|failed to|.*library)|failed to connect|connection refused|cannot connect to|migration failed',output,re.I),'startup journal '+n)
    journal(n,'active',pid,h,round(time.monotonic()-t,2),'s')
def smoke():
    check(current.resolve()==nxt and digest(site)==cfg['site'],'verify new pointers')
    check(sha(call('/'))==index_hash and active()==initial_services and timer_names()==initial_timers,'inventory or homepage')
    for n,h in cfg['target'].items():serving(n,h)
    for n in ['market','strategy','portfolio']:check(serving(n,cfg['old'][n])==oldpid[n],'parallel service drift')
    health(3);feed()
    call('/api/v1/community/reactions?ids=1',8000,401)
    dbcheck(pg)
def recover():
    if not touched and current.resolve()==previous:
        if gated:gate(False)
        journal('original release retained')
        return
    check(current.resolve() in (nxt,previous),'unknown site owner')
    if not gated:gate(True)
    drained()
    dbcheck(pg)
    if current.resolve()==nxt:
        if opened:link(bridge,nxt,'reverse')
        else:link(previous,nxt,'old')
    for n in reversed(touched):
        if n=='community':drained()
        old=cfg['old'][n]
        check(digest(back/n)==old,'old binary changed')
        if digest(bin_dir/n)==cfg['target'][n]:swap(back/n,bin_dir/n,0o755,cfg['target'][n])
        check(digest(bin_dir/n)==old,'third-party binary')
        restart(n,old)
    dbcheck(pg);health(3);feed()
    check(sample()==before and sha(call('/'))==digest(previous/'index.html'),'rollback smoke')
    gate(False)
    journal('rollback verified',current.resolve(),'configs/db retained')
def cleanup():
    free=shutil.disk_usage(base).free
    try:
        check(stage.parent==base and stage.name=='.stage-'+batch and stage.resolve()==stage and
              state(stage)==stage_id and not stage.is_mount() and not stage.is_symlink(),'stage identity')
        check(not any(p.is_symlink() or p.is_mount() for p in stage.rglob('*')),'stage contents')
        check(current.resolve()==nxt and str(stage) not in run('findmnt','-rn','-o','TARGET'),'stage in use')
        check(shutil.which('lsof'),'lsof unavailable')
        p=subprocess.run(['lsof','+D',str(stage)],stdout=subprocess.PIPE,stderr=subprocess.PIPE,timeout=30)
        check(p.returncode==1 and not p.stdout and not p.stderr,'open file in stage')
        check(state(stage)==stage_id,'stage changed')
        shutil.rmtree(stage)
        check(not stage.exists(),'cleanup incomplete')
        journal('temporary directory cleaned',stage,'free bytes before/after',free,shutil.disk_usage(base).free)
    except Exception as e:journal('only cleanup pending',type(e).__name__,stage)
def audit_errors(since):
    for n in cfg['target']:
        body=run('journalctl','-u',unit(n),'--since','@'+str(since),'--no-pager','-n','300','-o','cat')
        check(not re.search(r'panic:|fatal error:|falling back to in-memory|warning: ensure schema',body,re.I),'journal '+n)
        if n=='gateway':
            failures=len(re.findall(r'\b(?:500|502|503|504)\b.*\b(?:GET|POST|DELETE|PUT)\b',body))
            journal('gateway selected recent error lines',failures)
            check(failures<3,'repeated errors')
def execute():
    global start,logpath,stage_id,gated,opened,gate_hash,before,index_hash
    for path in (back,stage,nxt,bridge):check(not path.exists() and not path.is_symlink(),'batch already used')
    check(site.read_text().count('server {')==1,'unexpected site layout')
    baseline()
    step('LOCKED')
    baseline()
    start=time.monotonic()
    before=sample()
    check(sample(8081)==before,'direct baseline')
    feed()
    journal('formula baseline',json.dumps(before,ensure_ascii=False))
    if probe:
        journal('precheck complete, no switch');return
    safe_dir(back)
    logpath=back/'execution.log'
    stage_id=safe_dir(stage)
    (stage/'isolated_reactions.py').write_text(qa_source)
    backup()
    step('PACKAGES')
    receive()
    web_dirs()
    index_hash=digest(nxt/'index.html')
    rule='server {\n    if ($remote_addr !~ "^(127[.]0[.]0[.]1|::1)$") { return 503; }\n'
    (stage/'maintenance').write_text(site.read_text().replace('server {',rule))
    gate_hash=digest(stage/'maintenance')
    baseline()
    step('BEFORE_GATE')
    baseline()
    deadline()
    gate(True)
    step('MAINTENANCE')
    drained()
    reference=dbcheck(pg)
    dumps()
    isolated(reference)
    check(dbcheck(pg)==reference,'data changed during maintenance')
    step('BEFORE_SWITCH')
    check(digest(site)==gate_hash and current.resolve()==previous and manifest(contents(previous))==web['old'],'pre-switch site drift')
    check(all(serving(n,h)==oldpid[n] for n,h in cfg['old'].items()),'pre-switch PID drift')
    check(contents(stage/'bin')==cfg['target'] and all(digest(stage/a['file'])==a['artifact'] for a in cfg['archives']),'staged content drift')
    check(all(digest(base/'config'/(n+'.yaml'))==digest(back/(n+'.yaml')) for n in cfg['target']),'configuration drift')
    drained()
    for n in ['community','formula','gateway']:
        deadline()
        check(current.resolve()==previous and digest(site)==gate_hash,'switch guard')
        touched.append(n)
        swap(stage/'bin'/n,bin_dir/n,0o755,cfg['old'][n])
        restart(n,cfg['target'][n])
        if n=='community':feed()
        if n=='formula':journal('direct formula',check_new(before,8081)['diagnostic'])
        if n=='gateway':
            journal('gateway formula',check_new(before)['diagnostic'])
            feed();call('/api/v1/community/reactions?ids=1',8000,401);health(3)
        check(dbcheck(pg)==reference,'unexpected data drift')
    deadline()
    link(nxt,previous,'merged')
    check(sha(call('/'))==index_hash and sha(call('/trainings'))==index_hash,'site switch')
    for f in ('assets/index-COBdYcYk.js','assets/index-CdDqX4ip.css'):
        check(sha(call('/'+f))==digest(nxt/f),'asset mismatch')
    health(3)
    deadline()
    opened=True
    gate(False)
    smoke()
    since=int(time.time())
    step('PUBLIC',160)
    deadline()
    journal('release verified; monitoring for 15 minutes')
    for minute in range(1,16):
        time.sleep(max(0,since+60*minute-time.time()))
        smoke();audit_errors(since)
        pending=pgsql(pg,'backtest',"select count(*) from backtest_dispatch where due is not null and due<now()-interval '60 seconds'")
        journal('observation minute',minute,'late dispatch',pending)
        check(pending=='0','dispatch delay')
        if minute in [5,10,15]:step('MONITOR')
    check(manifest(contents(nxt))==web['merged'] and digest(site)==cfg['site'],'final manifest')
    run('nginx','-t')
    result=dict(batch=batch,datetime=now().isoformat(),archives=cfg['archives'],old=cfg['old'],new=cfg['target'],
             pids={n:serving(n,h) for n,h in cfg['target'].items()},backups=str(back),previous=str(previous),
             web=str(nxt),manifest=web['merged'],nginx=cfg['site'],verification='passed',minutes=15,
             dual_accounts='isolated restored database only',live_business_write_test=False)
    with (back/'deployed.json').open('x') as f:
        f.write(json.dumps(result,sort_keys=True)+'\n');f.flush();os.fsync(f.fileno())
    journal('DEPLOYED',digest(back/'deployed.json'))
    cleanup()
    try:smoke()
    except Exception:journal('post-cleanup check requires manual review')
    journal('END',current.resolve())
os.umask(0o077)
signal.signal(signal.SIGALRM,interrupted)
signal.signal(signal.SIGHUP,signal.SIG_IGN)
check(socket.gethostname().split('.')[0]=='VM-0-11-ubuntu' and os.uname().machine=='x86_64','wrong host')
check(os.geteuid()==0 and cfg['batch']=='core-web-d6fe46c-926455a-02','role or batch')
base=P('/opt/quantlab')
bin_dir=base/'bin'
batch=cfg['batch']
site=P('/etc/nginx/conf.d/quantlab.conf')
current=P('/var/www/quantlab/current')
releases=current.parent/'releases'
previous=releases/'stock-quote-4128797-bef2999-03'
oldreceipt=base/'backups'/previous.name/'deployed.json'
back=base/'backups'/batch
stage=base/('.stage-'+batch)
nxt=releases/batch
bridge=releases/(batch+'-rollback')
touched=[]
web=cfg['web']
gated=opened=False
logpath=None
locks=[]
for f in ['/run/quantlab-install.lock','/run/quantlab-release.lock','/run/lock/quantlab-formula-release.lock']:
    check(P(f).is_file() and not P(f).is_symlink(),'lock path')
    fd=open(f,'rb')
    fcntl.flock(fd,fcntl.LOCK_EX|fcntl.LOCK_NB)
    locks.append(fd)
journal('exclusive locks held',batch)
pg=run('docker','ps','-q','--filter','label=com.docker.compose.project=quantlab-production','--filter','label=com.docker.compose.service=postgresql')
check(re.fullmatch('[0-9a-f]{12,64}',pg) and run('docker','inspect','-f','{{.Image}}',pg)==cfg['image'],'pg mismatch')
oldpid={n:serving(n,h) for n,h in cfg['old'].items()}
initial_services=active()
initial_timers=timer_names()
try:execute()
except BaseException as e:
    signal.alarm(0)
    journal('STOP',type(e).__name__,str(e)[:120] if type(e)==RuntimeError else '',[(x.name,x.lineno) for x in traceback.extract_tb(e.__traceback__)[-4:]])
    if touched or gated:
        try:recover()
        except BaseException as ex:
            journal('RECOVERY STOP',type(ex).__name__,str(ex)[:100] if type(ex)==RuntimeError else '')
    sys.exit(1)
