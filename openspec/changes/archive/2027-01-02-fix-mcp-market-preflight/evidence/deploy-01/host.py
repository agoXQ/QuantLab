import datetime, fcntl, hashlib, io, json, os, select, shutil, socket, stat, subprocess as sp, sys, tarfile, time
from pathlib import Path as P
attempt='research-8b3308a9-0102-01'
commit='8b3308a9941bbb140443e82dfcf1cf44cab67c4e'
artifact='aa6da014317a63d932f8cdad689a3a883de97270072efabc310ac70916c59cfd'
home=P('/opt/quantlab')
bins=home/'bin'
backups=home/'backups'
prev=backups/'tracking-715083be-0101-02'
dest=backups/attempt
units={'backtest':'quantlab@backtest.service','mcp':'quantlab-mcp.service'}
old={'backtest':'fc40c7476b9e388a17f8cfa1437c25f28ea624774d9e33497a4d741f682a71c7','mcp':'feb45c87d137835e0cb6462bbdb1a2b4eb8e644448841b602c6866bb988cbb1e'}
new={'backtest':'f55eb84df0f9f1a9ba76e6001f37d6e63872f86f329ddc254e331abe267d82c9','mcp':'ad4114b38ad82fda283994bfb974ddc6a7126f0891e03dfd5632e71933ed0b48'}
def now(): return datetime.datetime.now(datetime.timezone.utc).isoformat()
def need(ok,what):
    if not ok: raise RuntimeError(what)
def run(*args):
    r=sp.run(args,stdout=sp.PIPE,stderr=sp.PIPE,timeout=110)
    need(r.returncode==0, str(args[0])+' exit '+str(r.returncode))
    return r.stdout.decode().strip()
def sha(b):return hashlib.sha256(b).hexdigest()
def digest(f):return sha(f.read_bytes())
def sql(db,q):
    return run('docker','exec','quantlab-production-postgresql-1','psql','-XqAt','-v','ON_ERROR_STOP=1','-U','quantlab','-d','quantlab_'+db,'-c',"begin read only;set local statement_timeout='5s';"+q+';rollback;')
def idle():
    need(sql('backtest',"""select (select count(*) from backtest_job where upper(status) not in ('FAILED','CANCELLED','COMPLETED'))+
    (select count(*) from backtest_dispatch where due is not null or lease_until>now())+
    (select count(*) from forward_accounts where lease_until>now() or (due<now()+interval '3 minutes' and status in ('active','scheduled')))+
    (select count(*) from backtest_preflight where expires_at>now() and command_id is null)""")=='0','backtest busy')
    need(sql('mcp',"""select (select count(*) from mcp.operations where due is not null)+
    (select count(*) from mcp.run_preview where command_id is null and expires_at>now())""")=='0','mcp busy')
    held=sql('mcp',"""select coalesce(string_agg(l.job_id::text,',' order by l.job_id),'') from mcp.usage_ledger l
    join mcp.operations o using(command_id) where l.state='held' and l.decision='pending' and l.created_at<now()-interval '1 day' and o.state='succeeded' and l.settlement_version=2""")
    ids=[int(s) for s in held.split(',') if s]
    need(len(ids)==6 and sql('mcp',"select count(*) from mcp.usage_ledger where state='held'")=='6','new reservations')
    need(sql('backtest',"select count(*) from backtest_job where status='FAILED' and id in ("+','.join(map(str,ids))+")")=='6','pending not terminal')
    need(prop('quantlab-market-history.service','ActiveState')=='inactive','maintenance')
def watermark():
    return sql('backtest','select (select count(*) from backtest_job),(select max(id) from backtest_job),(select count(*) from backtest_preflight),(select max(created_at) from backtest_preflight)')
def prop(unit,k):return run('systemctl','show','--value','-p',k,unit)
def config():
    paths=[]
    for unit in units.values():
        paths.extend(prop(unit,'FragmentPath').split()+prop(unit,'DropInPaths').split())
        paths.extend(x for x in prop(unit,'EnvironmentFiles').split() if x.startswith('/'))
        need(prop(unit,'NeedDaemonReload')=='no','pending unit change')
    return {f:digest(P(f)) for f in paths}
def listening(name):
    return all('127.0.0.1:'+str(port)+' ' in run('ss','-Hlnpt','sport = :'+str(port)) and 'pid='+prop(units[name],'MainPID')+',' in run('ss','-Hlnpt','sport = :'+str(port)) for port in {'backtest':[8092,8093],'mcp':[8190]}[name])
def verify(name,expected):
    unit=units.get(name,'quantlab@'+name+'.service')
    need(run('systemctl','is-active',unit)=='active',unit)
    pid=prop(unit,'MainPID')
    path=bins/name
    exe=P('/proc')/pid/'exe'
    need(not path.is_symlink() and exe.samefile(path) and digest(exe)==expected and digest(path)==expected,name+' digest')
    if name in units:
        s=path.stat()
        need(s.st_uid==s.st_gid==0 and stat.S_IMODE(s.st_mode)==0o755 and listening(name) and prop(unit,'NRestarts')=='0',name+' ports/permissions/restarts')
        print(now(),name,pid,expected,'ports PASS restarts=0',flush=True)
def health():
    run('nginx','-t')
    def get(url):return json.loads(run('curl','--noproxy','*','-fsS','--max-time','6',url))
    for base in ['http://127.0.0.1','http://127.0.0.1:8000']:
        need(get(base+'/healthz')['status']=='ok','health')
    data=get('http://127.0.0.1/api/v1/dashboard/metrics')
    need(data['code']==0 and 'today_backtests' in data['data'],'dashboard')
    need(get('http://127.0.0.1:8190/.well-known/oauth-protected-resource/mcp')['resource']=='https://quantlab.wang/mcp','discovery')
    need(run('curl','--noproxy','*','-sS','--max-time','6','-o','/dev/null','-w','%{http_code}','-X','POST','-H','Accept: application/json, text/event-stream','-H','Content-Type: application/json','-d','{}','http://127.0.0.1:8190/mcp')=='401','auth')
    need(sql('backtest','select count(*) from forward_schedule_state')=='1','schedule')
    need(P('/var/www/quantlab/current').resolve()==P('/var/www/quantlab/releases/web-tracking-5861ea01-0101-02'),'web')
    verify('gateway','0710a6b0b426f285c4936ae041efdfd90c5d82d7f759494a1e4ea6eac79dba47')
    verify('market','254c26bb002cbf9986a7e83154fad299398fb6d81d4657e526345af7d432587f')
    print(now(),'nginx health dashboard discovery auth=401 schedule web gateway market PASS',flush=True)
def baseline():
    need(not os.path.lexists(dest) and max(backups.iterdir(),key=lambda f:f.stat().st_mtime)==prev,'attempt or baseline changed')
    need(digest(prev/'receipt.json')=='8eaeebe6140b3e2ce30ba2c725154bba565726c8d24b6cbf3851325a695f6b7f','previous receipt')
    need(shutil.disk_usage(home).free>2**30,'space')
    for n in units:
        verify(n,old[n])
        need((bins/n).stat().st_ino=={'backtest':137874,'mcp':133963}[n],'inode')
    idle()
    health()
    config()
    print('baseline and idle PASS',flush=True)
need(socket.gethostname()=='VM-0-11-ubuntu' and os.uname().machine=='x86_64','server')
def journal(since):
    for unit in units.values():
        data=run('journalctl','--no-pager','-q','-u',unit,'--since','@'+str(since),'-p','err','-o','cat')
        need(not data,unit+' journal errors')
        rows=run('journalctl','--no-pager','-q','-u',unit,'--since','@'+str(since),'-o','cat')
        need(not any(x in rows.lower() for x in ['panic:', 'fatal error', 'connection refused','failed to connect','level=error','"level":"error"']),unit+' startup failure')
    print('journal PASS',flush=True)
def syncdir(p):
    fd=os.open(p,os.O_RDONLY|os.O_DIRECTORY)
    try:os.fsync(fd)
    finally:os.close(fd)
def write(f,b,mode):
    with f.open('xb') as out:
        out.write(b)
        out.flush()
        os.fchmod(out.fileno(),mode)
        os.fsync(out.fileno())
    need(digest(f)==sha(b),'write mismatch')
    syncdir(f.parent)
def note(name,obj):write(dest/name,json.dumps(obj,sort_keys=True).encode(),0o600)
def stop(n):
    run('systemctl','stop',units[n])
    need(prop(units[n],'ActiveState')=='inactive','stop '+n)
def start(n,expected):
    run('systemctl','start',units[n])
    for _ in range(60):
        if listening(n):break
        time.sleep(.25)
    verify(n,expected)
def stage(n,b,expected):
    need(sha(b)==expected,'stage mismatch')
    tmp=bins/('.'+n+'-'+attempt)
    write(tmp,b,0o755)
    return tmp
def install(n,f,expected,current):
    need(not f.is_symlink() and digest(f)==expected and digest(bins/n)==current,'CAS '+n)
    os.replace(f,bins/n)
    syncdir(bins)
def promote(payload):
    locks=[]
    for path in ['/run/quantlab-install.lock','/run/quantlab-release.lock','/run/lock/quantlab-formula-release.lock']:
        fd=os.open(path,os.O_RDONLY|os.O_NOFOLLOW)
        fcntl.flock(fd,fcntl.LOCK_EX|fcntl.LOCK_NB)
        locks.append(fd)
    baseline()
    cfg=config()
    print('LOCKED',flush=True)
    need(select.select([sys.stdin],[],[],140)[0] and sys.stdin.buffer.readline()==b'GO\n','no permission')
    baseline()
    need(cfg==config(),'config drift')
    os.umask(0o077)
    dest.mkdir(mode=0o700)
    syncdir(backups)
    for n in units:
        write(dest/n,(bins/n).read_bytes(),0o755)
        need(digest(dest/n)==old[n],'backup mismatch')
    note('backup.json',dict(at=now(),mode='0755',uid=0,gid=0,services=old,previous=prev.name,artifact=artifact))
    print(now(),'backup verified',dest,flush=True)
    staged={n:stage(n,payload[n],new[n]) for n in units}
    idle()
    mark=watermark()
    since=int(time.time())
    changed=[]
    try:
        stop('mcp')
        idle()
        stop('backtest')
        idle()
        need(cfg==config() and mark==watermark(),'drain changed')
        for n in units:
            install(n,staged[n],new[n],old[n])
            changed.append(n)
            start(n,new[n])
        time.sleep(3)
        for n in units: verify(n,new[n])
        health()
        journal(since)
        need(cfg==config(),'config changed')
        note('receipt.json',dict(at=now(),since=since,attempt=attempt,commit=commit,artifact=artifact,targetId='prod/quantlab.wang/backend',backup=str(dest),services=new,previous=prev.name,smoke='pass'))
    except Exception:
        if (dest/'receipt.json').exists():raise
        if changed:
            idle()
            need(mark==watermark(),'new inputs require manual review')
            for n in reversed(list(units)):
                if prop(units[n],'ActiveState')!='inactive':stop(n)
            idle()
            need(mark==watermark(),'rollback unsafe')
            for n in changed:install(n,stage(n,(dest/n).read_bytes(),old[n]),old[n],new[n])
        for n in units:
            if prop(units[n],'ActiveState')!='active':start(n,old[n])
            verify(n,old[n])
        health()
        note('rollback.json',dict(at=now(),changed=changed,restored=old))
        print('restored',flush=True)
        raise
    print('SUCCESS',digest(dest/'receipt.json'),now(),flush=True)
raw=sys.stdin.buffer.read(30493917)
need(sha(raw)==artifact,'package digest')
with tarfile.open(fileobj=io.BytesIO(raw),mode='r:gz') as tf:
    need(sorted(tf.getnames())==['SHA256SUMS','backtest','mcp'] and all(f.isfile() for f in tf),'unexpected package')
    payload={n:tf.extractfile(n).read() for n in units}
    need({n:sha(b) for n,b in payload.items()}==new,'content digest')
promote(payload)
