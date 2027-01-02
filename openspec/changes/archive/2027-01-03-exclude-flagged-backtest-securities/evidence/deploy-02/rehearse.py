import datetime, fcntl, hashlib, io, json, os, select, shutil, socket, stat, subprocess as sp, sys, tarfile, time
from pathlib import Path as P
attempt='exclusions-70e84557-0103-01'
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
        migration=sys.stdin.buffer.read(int(sys.stdin.buffer.readline()))
        program=sys.stdin.buffer.read()
        need(sha(migration)==expected['0002_backtest_exclusion.sql'] and sha(program)==expected['backtest-exclusions'],'artifacts')
        isolated(migration.decode())
        def isolated_run(*args,body=None):
            p=sp.run(['docker','exec','-i',cid,*args],input=body,capture_output=True,timeout=45)
            need(p.returncode==0,'isolated process exit '+str(p.returncode))
            return p.stdout.decode().strip()
        isolated_run('sh','-ec','cat > /tmp/exclusions && chmod 755 /tmp/exclusions',body=program)
        def initialize():
            return isolated_run('env','QL_EXCLUSION_DSN=host=/var/run/postgresql user=postgres dbname=postgres sslmode=disable search_path=public','/tmp/exclusions','init')
        need(initialize()=='opening-v1 matched=260 changed=260','initialization')
        need(initialize().startswith('already initialized'),'second run')
        need(isolated('select count(*) from public.security where backtest_excluded')=='260','flag count')
        need(isolated("set timezone='UTC';"+snapshot)==before,'non-flag columns')
        need(isolated(ledger)=='opening-v1|'+seedsha,'seed')
        need(isolated("select count(*) from research_years.changes")=='1','refresh count')
        print("isolated migration, 260 flags, one refresh, idempotent, all original fields unchanged")
        print('restore passed 5853 rows and unique index',digest(dest/'security.dump'),sha(before.encode()),flush=True)
    finally:
        run('docker','stop','-t','8',cid)
        for _ in range(40):
            if not run('docker','ps','-aq','--filter','id='+cid):break
            time.sleep(.25)
        need(not run('docker','ps','-aq','--filter','id='+cid),'container cleanup')

need(digest(dest/'security.dump')=='1b824ee4004622b647ef92bdaacbb330c0c406121dc992a1a07bfd0d539c517a','source backup')
before=(dest/'before.jsonl').read_text()
need(original()==before,'drift')
deps=dependency()
print('dependency sha256',sha(deps.encode()))
restore_test(deps)
print('disposable container removed, production untouched')


