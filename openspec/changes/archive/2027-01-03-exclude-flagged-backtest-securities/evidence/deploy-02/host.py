import datetime, fcntl, hashlib, io, json, os, select, shutil, socket, stat, subprocess as sp, sys, tarfile, time
from pathlib import Path as P
attempt='exclusions-70e84557-0103-02'
commit='70e8455775c44e334682fab01f9fc004ba4e51de'
artifact='a6e3c666ee4d616d0055d6ac2f1ddd79b715eff66ae45dd0d02a863dee0e1aca'
home=P('/opt/quantlab')
bins=home/'bin'
backups=home/'backups'
prev=backups/'research-8b3308a9-0102-01'
dest=backups/attempt
units={'market':'quantlab@market.service','backtest':'quantlab@backtest.service','gateway':'quantlab@gateway.service','mcp':'quantlab-mcp.service'}
old={'backtest':'f55eb84df0f9f1a9ba76e6001f37d6e63872f86f329ddc254e331abe267d82c9','mcp':'ad4114b38ad82fda283994bfb974ddc6a7126f0891e03dfd5632e71933ed0b48','market':'254c26bb002cbf9986a7e83154fad299398fb6d81d4657e526345af7d432587f','gateway':'0710a6b0b426f285c4936ae041efdfd90c5d82d7f759494a1e4ea6eac79dba47'}
expected={"0002_backtest_exclusion.sql":"a33d3b133b30c57e325b4786892cc479b63e523096aaaca1a3b6a2770d5ea5ed","backtest":"f911dae8c796c332e29ff01467085b76eedf77b6570444ff933ec593db3ba0cc","backtest-exclusions":"bfd058b2e082eb5eb089e2c0d8b6f022e80278b79d52b1e0652df224c770fd7b","exclusion-audit":"4ad052491eda3a01ac02d50c886514f889e40f28d5a5441b7385c3003184c27f","gateway":"0e821f4ecc397b19eb49fa100ada8242749ebfa62db8dc9d0300388bfe8be253","market":"cc132f571ee46300ff4c5c03db7e94fd1c7e3caf1a8378496dfd25606277c881","mcp":"388e351a658f692f7f4f8973e105faa5cca051942e75b6e37ac69907e2b55d45"}
new={n:expected[n] for n in units}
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
    (select count(*) from forward_accounts where lease_until>now() or (due<now()+interval '12 minutes' and status in ('active','scheduled')))+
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
    paths=[str(home/'config'/(n+'.yaml')) for n in ['backtest','market','gateway']]
    for unit in units.values():
        paths.extend(prop(unit,'FragmentPath').split()+prop(unit,'DropInPaths').split())
        paths.extend(x for x in prop(unit,'EnvironmentFiles').split() if x.startswith('/'))
        need(prop(unit,'NeedDaemonReload')=='no','pending unit change')
    return {f:digest(P(f)) for f in paths}
def listening(name):
    return all('127.0.0.1:'+str(port)+' ' in run('ss','-Hlnpt','sport = :'+str(port)) and 'pid='+prop(units[name],'MainPID')+',' in run('ss','-Hlnpt','sport = :'+str(port)) for port in {'backtest':[8092,8093],'mcp':[8190,18100],'gateway':[8000,18081],'market':[8082,8083]}[name])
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
    print(now(),'nginx health dashboard discovery auth=401 schedule web gateway market PASS',flush=True)
def baseline():
    need(not os.path.lexists(dest) and max(backups.glob('*/receipt.json'),key=lambda f:f.stat().st_mtime).parent==prev,'attempt or baseline changed')
    need(digest(prev/'receipt.json')=='dc5193b218a2e6882ea77916ba01dce0f41778af4e1d5976468a880d823b2c60','previous receipt')
    need(shutil.disk_usage(home).free>2**30,'space')
    for n in units:
        verify(n,old[n])
        need((bins/n).stat().st_ino=={'backtest':146217,'mcp':146284,'gateway':146225,'market':142080}[n],'inode')
    idle()
    prestate()
    health()
    config()
    print('baseline and idle PASS',flush=True)
need(socket.gethostname()=='VM-0-11-ubuntu' and os.uname().machine=='x86_64','server')
def journal(since):
    for unit in units.values():
        data=run('journalctl','--no-pager','-q','-u',unit,'_PID='+prop(unit,'MainPID'),'--since','@'+str(since),'-p','err','-o','cat')
        need(not data,unit+' journal errors')
        rows=run('journalctl','--no-pager','-q','-u',unit,'_PID='+prop(unit,'MainPID'),'--since','@'+str(since),'-o','cat')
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

import pwd, ctypes, urllib.parse
pg='quantlab-production-postgresql-1'
image='sha256:f51ef2d1f65ca79c1226b226a86cc91768d1782dafbd825cb9478bd173f2f8b5'
seedsha='8e6b1bed59fdd068f6fb3f728c584d1b63a61f8dccd2ff28eb50519064a5b35f'
ledger="select batch,digest from public.backtest_exclusion_seed"
snapshot="select (to_jsonb(s)-'backtest_excluded')::text from public.security s order by id"
def msql(q):return sql('market_data',q)
def original():return msql(snapshot)
def flagged():return msql("select stock_code,exchange,market,asset_type from public.security where backtest_excluded order by stock_code")
def timers():
    return run('systemctl','list-units','--all','--no-legend','--plain','--no-pager','quantlab-*.timer').splitlines()
def timerstate():
    return sorted(' '.join(row.split()[:3]) for row in timers())
def report():
    return sql('backtest',"select count(*),count(final_asset),max(generated_at),sum(trade_count) from backtest_report")
def prestate():
    need(msql("select count(*),count(distinct stock_code),to_regclass('public.backtest_exclusion_seed') is null,not exists(select from information_schema.columns where table_schema='public' and table_name='security' and column_name='backtest_excluded') from public.security")=='5853|5853|t|t','schema drift')
    matches=msql("select stock_code,exchange,market,asset_type from public.security where stock_code in ("+','.join("'"+r[:6]+"'" for r in identities.splitlines())+") order by stock_code")
    need(matches==identities and len(matches.splitlines())==260,'identities')
    need(len(timers())==15 and all(r.endswith(' active') for r in timerstate()),'timers')
    need(run('docker','inspect',pg,'--format','{{.Image}}')==image,'pg image')
    need(not run('systemctl','list-units','--plain','--no-pager','--no-legend','--state=activating,active','quantlab-market*.service'),'market overlapping')
    need(not run('lslocks','-no','PATH').count('/opt/quantlab/bin/'),'busy paths')
    print('initial public.security rows=5853 match=260 timers=15 jobs=0 dispatch=0 forward=0 previews=0 terminal_held=6',flush=True)
def save_config(cfg):
    meta={}
    (dest/'configuration').mkdir(mode=0o700)
    for k,f in enumerate(sorted(cfg)):
        path=P(f)
        st=path.stat()
        b=path.read_bytes()
        need(sha(b)==cfg[f],'configuration drift')
        write(dest/'configuration'/str(k),b,0o600)
        meta[f]=[k,st.st_uid,st.st_gid,stat.S_IMODE(st.st_mode),cfg[f]]
    note('restore-config.json',meta)
    note('timers.json',timers())
    write(dest/'timer-status',run('systemctl','list-timers','quantlab-*','--all','--no-pager').encode(),0o600)
def dependency():
    func=msql("select pg_get_functiondef('research_years.changed()'::regprocedure)")
    need(func=="""CREATE OR REPLACE FUNCTION research_years.changed()
 RETURNS trigger
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'pg_catalog'
AS $function$
BEGIN
 INSERT INTO research_years.changes VALUES(pg_current_xact_id()) ON CONFLICT DO NOTHING;
 RETURN NULL;
END $function$""",'function definition drift')
    need(msql("select column_name,udt_name,is_nullable from information_schema.columns where table_schema='research_years' and table_name='changes'")=='tx|xid8|NO','trigger table')
    return "CREATE SCHEMA research_years; CREATE TABLE research_years.changes(tx xid8 PRIMARY KEY);\n"+func+";\n"
def restore_test(deps,reproduce=False):
    # Same PG image, ephemeral private tmpfs, no host mounts, network or ports.
    cid=run('docker','run','--pull=never','--rm','-d','--network','none','--name','verify-'+attempt,
        '--tmpfs','/var/lib/postgresql/data:rw,size=256m','--memory=384m',
        '-e','POSTGRES_HOST_AUTH_METHOD=trust',image,'postgres','-c','listen_addresses=','-c','shared_buffers=32MB')
    need(len(cid)==64,'restore container')
    try:
        for _ in range(70):
            if sp.run(['docker','exec',cid,'pg_isready','-U','postgres'],capture_output=True).returncode==0 and run('docker','exec',cid,'cat','/proc/1/comm')=='postgres':break
            time.sleep(.4)
        else:raise RuntimeError('restore db not ready')
        def load():
            return sp.run(['docker','exec','-i',cid,'pg_restore','--no-owner','--no-acl','-e','-U','postgres','-d','postgres','--single-transaction'],input=(dest/'security.dump').read_bytes(),capture_output=True,timeout=60)
        if reproduce:
            result=load()
            need(result.returncode!=0 and b'research_years' in result.stderr,'reproduction')
            print('single table restore before dependency:',result.stderr.decode().splitlines()[0][:160])
        run('docker','exec',cid,'psql','-U','postgres','-XqAt','-v','ON_ERROR_STOP=1','-c',deps)
        p=load()
        need(p.returncode==0,'restore after dependency')
        need(p.returncode==0,'restore failed')
        def isolated(q):return run('docker','exec',cid,'psql','-U','postgres','-XqAt','-v','ON_ERROR_STOP=1','-c',q)
        need(isolated("set timezone='UTC';"+snapshot)==before and isolated("select count(*) from pg_indexes where tablename='security' and indexname='uq_security_code'")=='1','restore proof')
        need(isolated("select tgname from pg_trigger where tgrelid='public.security'::regclass and not tgisinternal")=='research_refresh','trigger')
        need(isolated("begin; update public.security set status=status where false; select count(*) from research_years.changes;rollback;")=='1','isolated trigger')
        print('research_refresh trigger execution OK')
        print('restore passed 5853 rows and unique index',digest(dest/'security.dump'),sha(before.encode()),flush=True)
    finally:
        run('docker','stop','-t','8',cid)
        for _ in range(40):
            if not run('docker','ps','-aq','--filter','id='+cid):break
            time.sleep(.25)
        need(not run('docker','ps','-aq','--filter','id='+cid),'container cleanup')
def backup():
    b=sp.check_output(['docker','exec',pg,'pg_dump','--lock-wait-timeout=5s','-Fc','-U','quantlab','-d','quantlab_market_data','-t','public.security'],timeout=50)
    need(b.startswith(b'PGDMP'),'backup')
    write(dest/'security.dump',b,0o600)
    write(dest/'before.jsonl',before.encode(),0o600)
    note('schema-before.json',dict(column=False,ledger=False,defaultValue=False,rows=5853))
    deps=dependency()
    write(dest/'restore-dependencies.sql',deps.encode(),0o600)
    restore_test(deps)
def settings():
    pid=prop(units['backtest'],'MainPID')
    env=dict(s.split('=',1) for s in P('/proc',pid,'environ').read_bytes().decode().split('\0') if s.startswith(('QL_HISTORY_SHA=','QL_RETIRED_SHA=')))
    need(len(env)==2,'missing history')
    return os.open('/proc/'+pid+'/ns/mnt',os.O_RDONLY),env
def execute(data,mode,*args):
    fd=os.memfd_create('ql-'+mode,0)
    try:
        with os.fdopen(os.dup(fd),'wb') as f:f.write(data)
        os.fchmod(fd,0o555)
        user=pwd.getpwnam('quantlab')
        libc=ctypes.CDLL(None)
        def demote():
            if libc.setns(ns,0)!=0:os._exit(125)
            os.setgroups([user.pw_gid])
            os.setgid(user.pw_gid)
            os.setuid(user.pw_uid)
        pw=json.loads((home/'production-secrets.json').read_text())['postgres']
        dsn='postgresql://quantlab:'+urllib.parse.quote(pw,safe='')+'@127.0.0.1:5432/quantlab_market_data?sslmode=disable&search_path=public&connect_timeout=5'
        env=dict(history,GOMEMLIMIT='740MiB',GOMAXPROCS='2',TZ='Asia/Shanghai')
        if mode=='verify':
            env['QL_AUDIT_DSN']=dsn+'&default_transaction_read_only=on&max_parallel_workers_per_gather=0&statement_timeout=260000'
        else:env['QL_EXCLUSION_DSN']=dsn
        cmd=['/proc/self/fd/'+str(fd),*args]
        with sp.Popen(cmd,env=env,cwd='/',preexec_fn=demote,pass_fds=(fd,ns),stdout=sp.PIPE,stderr=sp.PIPE,stdin=sp.DEVNULL) as proc:
            output=[]
            for line in proc.stdout:
                row=line.decode().strip()
                print(now(),row,flush=True)
                output.append(row)
            err=proc.stderr.read().decode()
            code=proc.wait()
            if code!=0:
                print('probe diagnostics',code,[k for k in ('permission denied','authentication failed','unknown driver','missing','checksum','timeout','cancel','incomplete','changed','failed','too many','does not exist','panic','invalid') if k in err.lower()],flush=True)
            need(code==0,mode+' failed')
            return output
    finally:os.close(fd)
def verify_flags():
    need(original()==before and flagged()==identities and msql(ledger)=='opening-v1|'+seedsha,'security postcondition')
    print('opening-v1 identities=260 other=5593 original_fields_unchanged=true',flush=True)
def migrate():
    p=sp.run(['docker','exec','-i',pg,'psql','-Xq','-U','quantlab','-d','quantlab_market_data','-v','ON_ERROR_STOP=1'],input=payload['0002_backtest_exclusion.sql'],capture_output=True,timeout=30)
    need(p.returncode==0 and not flagged() and not msql(ledger) and original()==before,'migration')
    need(execute(payload['backtest-exclusions'],'init','init')==['opening-v1 matched=260 changed=260'],'initialization')
    verify_flags()
    write(dest/'after.tsv',flagged().encode(),0o600)
    write(dest/'batch',msql('select * from public.backtest_exclusion_seed').encode(),0o600)
def smoke():
    rows=execute(probe,'verify')
    research=[r for r in rows if 'strict=false' in r]
    strict=[r for r in rows if 'strict=true' in r]
    need(len(rows)==11 and len(research)==len(strict)==4,'window count')
    for r,year,count,pool,verified in zip(research,[2021,2023,2025,2026],[172,241,241,241],[5028,5309,5327,4946],[2208314,2450119,1255768,1180498]):
        need(r.startswith('start='+str(year)) and ' flags=%d '%count in r and ' remaining=%d '%pool in r and ' verified=%d unknown=0 '%verified in r,'research evidence')
    for r,gaps in zip(strict,[820,97,31,1691]):
        need('flags=241 checked_pool=5347 coverage=PRICE_GAP gaps=%d opening=not_evaluated'%gaps in r,'strict evidence')
    note('smoke.json',rows)

def restore_flags():
    verify_flags()
    need((dest/'after.tsv').read_text()==identities and (dest/'batch').read_text()==msql('select * from public.backtest_exclusion_seed'),'manual intervention')
    # Lock and compare the entire original table and the exact initialized set again.
    checks=msql("select md5(string_agg((to_jsonb(s)-'backtest_excluded')::text,E'\\n' order by id)),md5(string_agg(stock_code,E'\\n' order by stock_code) filter(where backtest_excluded)) from public.security s")
    a,b=checks.split('|')
    import re
    need(all(re.fullmatch('[a-f0-9]{32}',x) for x in [a,b]),'digest')
    verify_flags()
    rows=run('docker','exec',pg,'psql','-XqAt','-U','quantlab','-d','quantlab_market_data','-v','ON_ERROR_STOP=1','-c',f"""
    begin; set local lock_timeout='5s'; lock table public.security,public.backtest_exclusion_seed in share row exclusive mode;
    do $$ begin
    if (select md5(string_agg((to_jsonb(s)-'backtest_excluded')::text,E'\\n' order by id))='{a}' and
        md5(string_agg(stock_code,E'\\n' order by stock_code) filter(where backtest_excluded))='{b}' from public.security s)
        and (select count(*)=1 and bool_and(batch='opening-v1' and digest='{seedsha}') from public.backtest_exclusion_seed) then
        update public.security set backtest_excluded=false where backtest_excluded and market='CN' and asset_type='STOCK';
        if (select count(*) from public.security where backtest_excluded)>0 then raise exception 'flag mismatch'; end if;
    else raise exception 'manual changes'; end if; end $$; commit;""")
    need(not flagged() and original()==before,'rollback proof')
def promote():
    global ns,history,before
    locks=[]
    for path in ['/run/quantlab-install.lock','/run/quantlab-release.lock','/run/lock/quantlab-formula-release.lock']:
        fd=os.open(path,os.O_RDONLY|os.O_NOFOLLOW)
        fcntl.flock(fd,fcntl.LOCK_EX|fcntl.LOCK_NB)
        locks.append(fd)
    baseline()
    cfg=config()
    timer=timerstate()
    print('LOCKED',flush=True)
    need(select.select([sys.stdin],[],[],140)[0] and sys.stdin.buffer.readline()==b'GO\n','no permission')
    baseline()
    need(cfg==config(),'config drift')
    os.umask(0o077)
    dest.mkdir(mode=0o700)
    syncdir(backups)
    ns,history=settings()
    for n in units:
        write(dest/n,(bins/n).read_bytes(),0o755)
        need(digest(dest/n)==old[n],'backup mismatch')
    save_config(cfg)
    note('backup.json',dict(at=now(),mode='0755',uid=0,gid=0,services=old,previous=prev.name,artifact=artifact))
    before=original()
    need(len(before.splitlines())==5853,'backup count')
    backup()
    print(now(),'backup verified',dest,flush=True)
    staged={n:stage(n,payload[n],new[n]) for n in units}
    idle()
    prestate()
    mark=watermark()
    reports=report()
    need(reports.startswith('388|'),'check report baseline')
    since=int(time.time())
    changed=[]
    migrated=False
    def replace(n):
        install(n,staged[n],new[n],old[n])
        changed.append(n)
        start(n,new[n])
    try:
        stop('mcp')
        idle()
        stop('backtest')
        idle()
        stop('market')
        need(cfg==config() and mark==watermark() and original()==before,'drain changed')
        prestate()
        migrate()
        migrated=True
        replace('market')
        print(now(),'market ready, running read-only coverage before reopening backtests',flush=True)
        smoke()
        idle()
        verify_flags()
        need(mark==watermark() and reports==report(),'unexpected job or report')
        stop('gateway')
        replace('backtest')
        replace('gateway')
        replace('mcp')
        time.sleep(4)
        for n in units:verify(n,new[n])
        health()
        journal(since)
        verify_flags()
        need(cfg==config() and timerstate()==timer,'configuration or timer drift')
        need(report()==reports,'report changed')
        print('timers=15 reports=388 jobs/previews unchanged before reopening, cfg identical',flush=True)
        note('receipt.json',dict(at=now(),since=since,attempt=attempt,commit=commit,artifact=artifact,targetId='prod/quantlab.wang/backend',backup=str(dest),services=new,previous=prev.name,smoke='pass',flags=260,seed=seedsha,windows=8,backupDigest=digest(dest/'security.dump')))
    except Exception:
        if (dest/'receipt.json').exists():raise
        print(now(),'STOP verify recovery prerequisites',flush=True)
        idle()
        need(mark==watermark() and reports==report(),'new inputs require manual review')
        for n in ['mcp','gateway','backtest','market']:
            if n in changed and prop(units[n],'ActiveState')!='inactive':stop(n)
        idle()
        need(mark==watermark() and cfg==config(),'rollback unsafe')
        if migrated:restore_flags()
        elif msql("select to_regclass('public.backtest_exclusion_seed') is not null")=='t':
            need(not flagged() and not msql(ledger),'inspect initialization status')
        for n in changed:install(n,stage(n,(dest/n).read_bytes(),old[n]),old[n],new[n])
        for n in units:
            if prop(units[n],'ActiveState')!='active':start(n,old[n])
            verify(n,old[n])
        health()
        note('rollback.json',dict(at=now(),changed=changed,restored=old))
        print('restored',flush=True)
        raise
    print('SUCCESS',digest(dest/'receipt.json'),now(),flush=True)

def receive():
    global identities,probe,payload
    raw=sys.stdin.buffer.read(78498612)
    need(sha(raw)==artifact,'package digest')
    with tarfile.open(fileobj=io.BytesIO(raw),mode='r:gz') as tf:
        meta={'._.'}|{'./._'+n for n in expected}
        need(len(tf.getmembers())==16,'tar count')
        for item in tf:
            if item.name=='.' and item.isdir():continue
            need(item.isfile(),'non-file')
            if item.name in meta:
                need(item.size==163 and tf.extractfile(item).read(4)==bytes.fromhex('00051607'),'metadata')
                meta.remove(item.name)
            else:need(item.name in {'./'+n for n in expected},'unexpected member')
        need(not meta,'metadata mismatch')
        payload={n:tf.extractfile('./'+n).read() for n in expected}
        need({n:sha(b) for n,b in payload.items()}==expected,'payload')
    del raw
    seed=sys.stdin.buffer.read(int(sys.stdin.buffer.readline()))
    need(sha(seed)==seedsha,'seed')
    venues={'SZ':'SZSE','SH':'SSE','BJ':'BSE'}
    identities='\n'.join(sorted(x[:6]+'|'+venues[x[7:9]]+'|CN|STOCK' for x in seed.decode().splitlines()[1:]))
    probe=sys.stdin.buffer.read(49053880)
    need(sha(probe)=='8174a5e656f9bb48670a1054180c90d77163cb5f433a8cb311c68732549bf4c5','probe')
    print(now(),'package 7/7 and probe hashes OK',flush=True)
if __name__=='__main__':
    receive()
    # Never start inside the scheduled 01:15 history/breadth run.
    for _ in range(120):
        if not run('systemctl','list-units','--plain','--no-pager','--no-legend','--state=activating,active','quantlab-market*.service'):
            need(prop('quantlab-market-history.service','Result')=='success' and prop('quantlab-market-breadth.service','Result')=='success','market timer results')
            break
        time.sleep(10)
    else:raise RuntimeError('maintenance busy')
    promote()




