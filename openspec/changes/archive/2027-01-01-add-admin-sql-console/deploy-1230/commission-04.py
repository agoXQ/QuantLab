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
                          ('delivery.json','acl-02.json','plan.json')]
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
    require(phase=="verify" and B.read_file(H/'verify.ok',private=True)[0]==b'pass',
            "only verify of completed migration is allowed")
    for e in entries:
        B.verify_locks(FDS)
        p=H/(('narrow-' if e['file'][:2] in ('23','24','45') else '')+e['file'])
        require(p.parent==H and p.suffix=='.sql' and e['database'] in B.DBS+('postgres',CD),'script path')
        data=B.read_file(p,private=True,limit=4*1024**2)[0]
        require(B.sha(data)==e['sha256'],'changed SQL')
        print('starting',p.name,flush=True)
        sql(e['database'],data,phase in ('preflight','verify'))
    print('verified',phase,len(entries))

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

def validate_image(inspected):
    desc=inspected['Descriptor']
    im=info['image']
    require(inspected['Architecture']=='amd64' and inspected['Os']=='linux'
        and inspected['Id']==desc['digest']==im['manifest']
        and desc['annotations']['config.digest']==im['config']
        and inspected['Config']['Entrypoint']==['/sqlconsole'] and inspected['Config']['User']=='10003:10010'
        and inspected['RootFS']['Layers']==['sha256:d8727c06f238fead5a8cece73c27b1e47a84376661a57ef28173ce6898088887'],
        'image mismatch')
    return im['manifest']

def image():
    require(B.sha(B.read_file(H/'check.py',private=True)[0])==
        "ffa0fcb048a6e1a0a44cdb06e2b49324f70a8794361271a1c8afdd8e4bd5297d","credential checker")
    inspected=json.loads(docker('image','inspect',info['image']['tag']))[0]
    return validate_image(inspected)

def cold_state():
    tmp=C/'config-cold.json'
    raw,s=B.read_file(tmp)
    require((s.st_uid,s.st_gid,stat.S_IMODE(s.st_mode),s.st_nlink)==(10003,10010,0o600,1)
        and raw==B.enc(config('cold')) and B.sha(raw)=='335e011285a381cd34f996c72a042fdec91d72ad39ef13107277c39a9ec79694'
        and not os.path.lexists(CFG) and not os.path.lexists(SOCK)
        and not docker('ps','-aq','--filter','name=^/'+NAME+'$'),'unexpected cold state')
    print('verified imported image and disabled config',image(),flush=True)

def backup():
    m=SimpleNamespace(**runpy.run_path(str(H/'login-03.py')))
    t=m.load("targets-03.py",base=m.load("backup-console.py"))
    ro,rw,selected=m.scope(t,plan,manifest,batch)
    m.readback(t,'read',batch,plan,manifest,selected)
    require(B.sha(B.read_file(B.ROOT/'targets-sql-b95e7d9-dd67624-03'/'index.enc',private=True)[0])==
            'a6d2ef039bcf2a067f6108a7f913e9a29a3d3452a3f2102a2ffdc09630436f4c','backup identity')
    print("authenticated readback 03 complete",len(ro),len(rw),sum(map(len,selected.values())))

def stop(previous):
    record=H/('instance-'+previous)
    cid=B.read_file(record,private=True)[0].decode()
    obj=json.loads(docker('inspect','--type=container',cid))[0]
    require(obj['Id']==cid and obj['Name']=='/'+NAME and obj['Image']==image()
            and obj['Config']['Labels']['ql.sql.batch']==batch,'wrong executor')
    require(json.loads(CFG.read_bytes())==config(previous),'config drift')
    docker('stop','--time','15',cid)
    require(not SOCK.exists(),'socket still present')
    docker('rm',cid)
    print('retired',previous,cid[:12],flush=True)

def executor(mode):
    obj=config(mode)
    tmp=C/('config-'+mode+'.json')
    image_id=image()
    if mode=='cold':
        cold_state()
    else:
        B.write_once(tmp,B.enc(obj))
        call('/usr/bin/python3','-IB',H/'check.py',tmp,'--secrets',S)
        os.chown(tmp,10003,10010)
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
       '-v',str(S)+':/run/secrets:ro',image_id).decode()
    B.write_once(H/('instance-'+mode),cid.encode())
    time.sleep(3)
    state=json.loads(docker('inspect','--type=container',cid))[0]
    require(state['Image']==image_id and state['State']['Running'] and state['RestartCount']==0 and (SOCK.is_socket()==obj['enabled']),'executor health')
    if obj['enabled']:
        require(sql(CD,b'SELECT max(revision) FROM ql_console.policy_epoch')==str(obj['revision']).encode(),'wrong policy epoch')
    print('executor',mode,cid[:12],'verified')

if __name__=='__main__':
    action=sys.argv[1]
    try:
        validate()
        if action=='ready':print('ready')
        elif action in ('initial','verify','revoke'):bundle(action)
        elif action=='checked':cold_state();backup()
        elif action in ('cold','read','write','drain'):executor(action)
        elif action=='stop':stop(sys.argv[3])
        else:raise ValueError('unexpected step')
        B.verify_locks(FDS)
    except Exception as exc:
        print('STOP',action,type(exc).__name__,str(exc) if isinstance(exc,B.Refused) else [(t.name,t.lineno) for t in __import__('traceback').extract_tb(exc.__traceback__)],file=sys.stderr)
        sys.exit(1)
