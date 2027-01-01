"""Run one bounded step on the locked host. No automatic retries."""
from pathlib import Path
import sys, os, socket, json, stat, pwd, grp, runpy, subprocess, tarfile, time, resource
from types import SimpleNamespace

H = Path(__file__).resolve().parent
B = SimpleNamespace(**runpy.run_path(str(H / 'backup-console.py')))
require = B.require
FDS = (7,8,9)
C = Path('/etc/quantlab/sql-console')
S = C / 'secrets'
R = Path('/run/quantlab-sql')
SOCK = R / 'console.sock'
NAME = 'quantlab-sql-console'
CFG = C / 'config.json'
PRIMARY = 'ql-sql-primary'
CD = 'ql_console_control'

def call(*cmd, feed=None, timeout=100):
    child = subprocess.run(list(map(str,cmd)),input=feed,stdout=subprocess.PIPE,
                           stderr=subprocess.PIPE, timeout=timeout, env=B.ENV)
    require(child.returncode==0, 'subcommand '+str(cmd[0])+' failed')
    return child.stdout.strip()

def docker(*args, **kw):
    return call('/usr/bin/docker', *args, **kw)

def sql(db,code,ro=True):
    opts = '-c lock_timeout=500 -c statement_timeout=30000 -c application_name=ql_sql_prepare'
    if ro: opts+=' -c default_transaction_read_only=on'
    return docker('exec','-i','-e','PGOPTIONS='+opts,B.PG,
         'psql','-XAtqw','-v','ON_ERROR_STOP=1','-U','quantlab','-d',db,feed=code)

def validate():
    global plan,manifest,info,batch,write
    os.umask(0o077)
    resource.setrlimit(resource.RLIMIT_CORE,(0,0))
    require(os.getuid()==os.getgid()==0 and sys.flags.isolated and sys.dont_write_bytecode
        and socket.gethostname().split('.')[0]==B.HOST,'wrong host')
    B.directory(H,private=True)
    B.verify_locks(FDS)
    batch=sys.argv[2]
    B.valid_batch(batch)
    require(H.name==batch and H.parent==Path('/opt/quantlab'),'wrong stage')
    info,manifest,plan=[json.loads(B.read_file(H/f,private=True,limit=1024**2)[0]) for f in
                          ('delivery.json','manifest.json','plan.json')]
    require(set(plan)==set(B.DBS) and manifest['plan']==B.stable_digest(plan) and
        info['backend']==manifest['commit'] and info['sha']==manifest['package'] and
        manifest['admins']==['1'] and manifest['generation']==1 and
        batch=='sql-'+info['backend'][:7]+'-'+info['frontend'][:7]+'-01','wrong bundle')
    write=[db for db in B.DBS if any(x['delete'] for x in plan[db])]
    require(len(write)==6 and set(write)==set(manifest['writable']),'unexpected coverage')
    require(sql('postgres',b'SELECT system_identifier FROM pg_control_system() WHERE NOT pg_is_in_recovery()').decode()==manifest['system'],'primary')
    require(sql('quantlab_user',b'SELECT count(*) FROM public.app_user WHERE id=1 AND status=1')==b'1','administrator inactive')
    require(sql('quantlab_backtest',b"""SELECT (NOT EXISTS(SELECT 1 FROM backtest_job WHERE status NOT IN ('COMPLETED','FAILED','CANCELLED'))
        AND NOT EXISTS (SELECT 1 FROM backtest_dispatch WHERE due IS NOT NULL OR lease_until>now())
        AND NOT EXISTS (SELECT 1 FROM backtest_preflight WHERE expires_at>now() AND body IS NOT NULL AND command_id IS NULL)
        AND (SELECT sum(configured)>0 AND sum(active)=0 FROM backtest_worker_health WHERE seen>now()-interval '45s')
        AND NOT EXISTS (SELECT 1 FROM pg_stat_activity WHERE backend_type='client backend' AND pid<>pg_backend_pid()
        AND (xact_start<now()-interval '60 seconds' OR wait_event_type='Lock')))""")==b't','busy')
    require(sql('quantlab_mcp',b"""SELECT NOT EXISTS(SELECT 1 FROM mcp.operations WHERE due IS NOT NULL OR
        (state='awaiting_confirmation' AND expires_at>now())) AND NOT EXISTS (SELECT 1 FROM mcp.managed_inflight)""")==b't','MCP active')
    B.directory(B.KEYS,private=True)
    key=B.valid_material(B.read_file(B.KEYS/(batch+'.key'),private=True,limit=129)[0])
    B.readback(batch,B.ROOT/('sql-console-'+batch),key,complete=True)

def bundle(phase):
    entries=[x for x in manifest['entries'] if x['phase']==phase]
    require(len(entries)=={'preflight':11,'initial':15,'verify':12,'revoke':15}[phase],'bundle length')
    if phase in ('initial','verify'):
        require((H/'preflight.ok').is_file() and S.joinpath('ca.pem').is_file(),'missing preflight')
    for e in entries:
        B.verify_locks(FDS)
        p=H/e['file']
        require(p.parent==H and p.suffix=='.sql' and e['database'] in B.DBS+('postgres',CD),'script path')
        data=B.read_file(p,private=True,limit=4*1024**2)[0]
        require(B.sha(data)==e['sha256'],'changed SQL')
        print('starting',p.name,flush=True)
        sql(e['database'],data,phase in ('preflight','verify'))
    if phase in ('preflight','verify'): B.write_once(H/(phase+'.ok'),b'pass')
    print('verified',phase,len(entries))

def identity():
    for d in (C.parent,R.parent,Path('/etc/tmpfiles.d')):
        B.directory(d)
    require((H/'preflight.ok').is_file(),'preflight absent')
    tmp=Path('/etc/tmpfiles.d/quantlab-sql.conf')
    require(not any(os.path.lexists(p) for p in [tmp,C,R,Path('/etc/quantlab-gateway'),Path('/etc/quantlab/gateway.env')]),'occupied')
    account='quantlab-gateway'
    group='quantlab-sql-socket'
    require(not any(x.pw_uid in (10001,10003,10010) or x.pw_gid in (10001,10010)
               or x.pw_name==account for x in pwd.getpwall()),'user collision')
    require(not any(g.gr_gid in (10001,10003,10010) or g.gr_name in (account,group) for g in grp.getgrall()),'group collision')
    require(grp.getgrnam('quantlab-ops').gr_gid==48192,'ops group')
    for name,gid in [(account,10001),(group,10010)]:
        call('/usr/sbin/groupadd','-g',gid,name)
    call('/usr/sbin/useradd','-M','-N','-u',10001,'-g',account,'-d','/nonexistent','-s','/usr/sbin/nologin',account)
    require(pwd.getpwnam(account).pw_uid==10001,'UID')
    C.mkdir(0o700)
    S.mkdir(0o700)
    os.chown(S,10003,10010)
    B.write_once(S/'hmac',os.urandom(48).hex().encode())
    os.chown(S/'hmac',10003,10010)
    B.write_once(tmp,b'd /run/quantlab-sql 0750 10003 10010 -\n')
    call('/usr/bin/systemd-tmpfiles','--create',tmp)
    ss=R.lstat()
    require(stat.S_ISDIR(ss.st_mode) and (ss.st_uid,ss.st_gid,ss.st_mode&511)==(10003,10010,0o750),'tmpfiles')
    print('isolated identities and paths checked')

def targets():
    t=SimpleNamespace(**runpy.run_path(str(H/'backup-targets.py')))
    name='targets-'+batch
    require((H/'verify.ok').exists() and not os.path.lexists(B.ROOT/name) and
            not os.path.lexists(B.KEYS/(name+'.key')),'missing role check or occupied')
    _,n=t.scan(t.approved(plan))
    t.room(B.ROOT,n+n//4+512*1024**2)
    B.write_once(B.KEYS/(name+'.key'),os.urandom(64).hex().encode()+b'\n')
    B.sync_dir(B.KEYS)
    print('capturing and authenticating',n,'bytes of relations',flush=True)
    report=t.create(name,plan,FDS)
    print('backup complete',B.stable_digest(report),flush=True)

def config(mode):
    src='/run/secrets/'
    obj=dict(enabled=mode!='cold',origin='https://quantlab.wang',gatewayUid=10001,
             revision={'cold':1,'read':2,'write':3,'drain':4}[mode],controlFile=src+'sql_ctl',
             keyFile=src+'hmac',targets=[])
    for d in B.DBS:
        t=dict(targetId=d,env='prod',database=d,generation=1,directSql=True,admins=['1'],readers=[],
               writeEnabled=mode=='write' and d in write, readFile=src+'sql_ro_'+d[9:])
        if mode in ('write','drain') and d in write:t['writeFile']=src+'sql_rw_'+d[9:]
        obj['targets'].append(t)
    return obj

def image():
    raw,st=B.read_file(H/'backend.tar.gz',private=True,limit=B.MAX_TOTAL)
    require(B.sha(raw)==info['sha'],'archive digest')
    with tarfile.open(H/'backend.tar.gz','r:gz') as tf:
        c=json.load(tf.extractfile('candidate.json'))
        require(c['commit']==info['backend'] and c['image']==info['image'],'image binding')
        B.write_once(H/'check.py',tf.extractfile('deploy/production/sql-console/check.py').read())
        require(not docker('ps','-aq','--filter','name=^/'+NAME+'$'),'executor already present')
        require(not docker('image','ls','-q',c['image']['tag']),'image tag occupied')
        docker('image','load',feed=tf.extractfile('images/sqlconsole-linux-amd64.tar').read())
    inspected=json.loads(docker('image','inspect',info['image']['tag']))[0]
    require(inspected['Architecture']=='amd64' and inspected['Os']=='linux'
            and inspected['Id']==info['image']['config'],'image mismatch')
    print('image digest verified',inspected['Id'])

def stop(previous):
    record=H/('instance-'+previous)
    cid=B.read_file(record,private=True)[0].decode()
    obj=json.loads(docker('inspect','--type=container',cid))[0]
    require(obj['Id']==cid and obj['Name']=='/'+NAME and obj['Image']==info['image']['config']
            and obj['Config']['Labels']['ql.sql.batch']==batch,'wrong executor')
    require(json.loads(CFG.read_bytes())==config(previous),'config drift')
    docker('stop','--time','15',cid)
    require(not SOCK.exists(),'socket still present')
    docker('rm',cid)
    print('retired',previous,cid[:12],flush=True)

def executor(mode):
    obj=config(mode)
    tmp=C/('config-'+mode+'.json')
    B.write_once(tmp,B.enc(obj))
    if mode!='cold':
        call('/usr/bin/python3','-IB',H/'check.py',tmp,'--secrets',S)
    os.chown(tmp,10003,10010)
    if mode=='cold':
        require(not os.path.lexists(CFG),'existing config')
        image()
    else:
        stop({'read':'cold','write':'read','drain':'write'}[mode])
        if mode in ('read','write'):
            subprocess.run(['/usr/bin/python3','-IB',str(H/'verify-clients.py'),mode,batch,
                 '--plan',str(H/'plan.json'),'--lock-fds','7','8','9'],check=True,
                 env=B.ENV,pass_fds=FDS,timeout=240)
    os.replace(tmp,CFG)
    B.sync_dir(C)
    cid=docker('run','--pull=never','-d','--name',NAME,'--label','ql.sql.batch='+batch,
       '--user','10003:10010','--read-only','--cap-drop=ALL','--security-opt=no-new-privileges:true',
       '--network','quantlab-sql-pg','--ip','172.31.253.3','--memory','256m','--pids-limit','64',
       '--cpus','1','--restart','unless-stopped','--stop-timeout','15',
       '-v',str(R)+':/run/quantlab-sql','-v',str(CFG)+':/etc/ql-sql/config.json:ro',
       '-v',str(S)+':/run/secrets:ro',info['image']['config']).decode()
    B.write_once(H/('instance-'+mode),cid.encode())
    time.sleep(3)
    state=json.loads(docker('inspect','--type=container',cid))[0]
    require(state['State']['Running'] and state['RestartCount']==0 and (SOCK.is_socket()==obj['enabled']),'executor health')
    if obj['enabled']:
        require(sql(CD,b'SELECT max(revision) FROM ql_console.policy_epoch')==str(obj['revision']).encode(),'wrong policy epoch')
    print('executor',mode,cid[:12],'verified')

if __name__=='__main__':
    action=sys.argv[1]
    try:
        validate()
        if action=='ready':print('ready')
        elif action in ('preflight','initial','verify','revoke'):bundle(action)
        elif action=='identity':identity()
        elif action=='targets':targets()
        elif action in ('cold','read','write','drain'):executor(action)
        elif action=='stop':stop(sys.argv[3])
        else:raise ValueError('unexpected step')
        B.verify_locks(FDS)
    except Exception as exc:
        print('STOP',action,type(exc).__name__,str(exc) if isinstance(exc,B.Refused) else exc.__traceback__.tb_lineno,file=sys.stderr)
        sys.exit(1)
