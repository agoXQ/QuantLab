import os,sys,hashlib,subprocess as sp,socket,json,shutil,datetime as dt,fcntl,signal,time,select,traceback,tarfile
from pathlib import Path as P
assert __debug__ and os.geteuid()==0
os.umask(0o077)
TAG="forward-ipo-e675dc23-01"
H="e675dc23ce49dedb517b32cf23cb884274a108ee"
NEW="e6967c799ceb20496a5e45265c15cf938958b1f925acb2c15095fb4989f5f420"
DIG={"backtest":"b24f3ce4847f86b12839f1103689d1a78353fa47bcaa69a4d255d71f05daf247","market":"640a4516c2d9398e328859e14ce7a5625baf70a5a74a2696216effee493b8a44","gateway":"206c1cea684f9cfb63f582c919e29adb5f6ffe47dfddf2060c103d07baf9e2a4","formula":"7118807a2becaf546ad291e1977f918f0f09da3a53ef3e500181aea69c57b450","strategy":"653a938b343b0bdbe89d0ae9eae2776e2ab117f8d7ad6d942bd356ce043aadae","mcp":"feb45c87d137835e0cb6462bbdb1a2b4eb8e644448841b602c6866bb988cbb1e","community":"c8a3328164811e6ca3553d77a6d24389bdb1ef8e6f2963f6e2067170dc1a6ff2"}
OLD=DIG['backtest']
app=P('/opt/quantlab')
binfile=app/'bin/backtest'
stage=app/('.stage-'+TAG)
bak=app/'backups'/TAG
upload=stage/'backtest'
unit='quantlab@backtest.service'
temp=P('/run/systemd/system')/(unit+'.d')/('zzzzzz-'+TAG+'.conf')
env=P('/run')/(TAG+'.env')
pg='quantlab-production-postgresql-1'
image='sha256:f51ef2d1f65ca79c1226b226a86cc91768d1782dafbd825cb9478bd173f2f8b5'
db='quantlab_backtest'
scratch='ql-restore-'+TAG
locks=[]
owned={}
log=None
def note(kind,**values):
 line=json.dumps(dict(at=dt.datetime.now().astimezone().isoformat(timespec='seconds'),event=kind,**values),sort_keys=True)
 if log:print(line,file=log,flush=True)
 try:print(line,flush=True)
 except BrokenPipeError:pass
def run(*args,stdin=None,out=None,t=45):
 r=sp.run(args,stdin=stdin or sp.DEVNULL,stdout=out or sp.PIPE,stderr=sp.PIPE,timeout=t)
 if r.returncode:raise RuntimeError((str(args[0]),str(args[1]) if len(args)>1 else '',r.returncode,hashlib.sha256(r.stderr).hexdigest()[:12]))
 return '' if out else r.stdout.decode().strip()
def sha(p):
 h=hashlib.sha256()
 with open(p,'rb') as f:
  for b in iter(lambda:f.read(1048576),b''):h.update(b)
 return h.hexdigest()
def ident(p):
 s=p.lstat()
 assert p.is_absolute() and p.resolve()==p and not p.is_symlink()
 return [s.st_dev,s.st_ino]
def own(p):
 owned[p]=ident(p)
 note('owned',path=str(p),identity=owned[p])
def sc(*a):return run('systemctl',*a,t=65)
def prop(n,k):return sc('show',n,'-p',k,'--value')
def pid(u):
 p=int(prop(u,'MainPID'))
 assert p>1 and prop(u,'ActiveState')=='active'
 return p
def health():
 for path in ['127.0.0.1:8000/healthz','127.0.0.1/healthz','127.0.0.1/api/v1/dashboard/metrics','127.0.0.1/api/v1/forward/seasons']:
  result=run('curl','-fsS','--max-time','10','http://'+path)
  if 'api/' in path:
   data=json.loads(result)
   assert data.get('code')==0
   if 'metrics' in path:assert 'today_backtests' in data['data']
def check(digest,worker):
 p=pid(unit)
 assert sha(binfile)==sha('/proc/%d/exe'%p)==digest
 items=P('/proc/%d/environ'%p).read_bytes().split(b'\0')
 assert b'FORWARD_ENABLED=true' in items and ('FORWARD_WORKER_ENABLED='+str(worker).lower()).encode() in items
 for port in (8092,8093):
  with socket.create_connection(('127.0.0.1',port),2):pass
 health()
 return p
def other():
 result={}
 for name,d in DIG.items():
  if name=='backtest':continue
  p=pid('quantlab-mcp' if name=='mcp' else 'quantlab@'+name)
  assert sha(app/'bin'/name)==d==sha('/proc/%d/exe'%p)
  result[name]=p
 assert P('/var/www/quantlab/current').resolve().name=='sql-0b46dae-da55eb1-04'
 return result
def timers():return sorted(x.split()[0] for x in sc('list-units','--no-legend','--plain','--state=active','--type=timer','quantlab-*').splitlines())
def sql(q,src=pg):
 return run('docker','exec','-e','PGOPTIONS=-c default_transaction_read_only=on -c statement_timeout=12000 -c lock_timeout=1500',src,'psql','-XqAt','-v','ON_ERROR_STOP=1','-U','quantlab','-d',db,'-c',q)
def busy():
 return list(map(int,sql("""select (select count(*) from backtest_job where status in ('RUNNING','QUEUED','CREATED')),
 (select count(*) from backtest_dispatch where due is not null or lease_until>now()),
 (select count(*) from forward_accounts where lease_until>clock_timestamp()),
 (select count(*) from pg_locks where not granted or (locktype='advisory' and objid in (734819210,734819228))),
 (select count(*) from pg_stat_activity where pid<>pg_backend_pid() and xact_start<now()-interval '60 seconds')""").split('|')))
def drain(checkleases=True,timeout=230):
 end=time.monotonic()+timeout
 while True:
  counts=busy()
  if not checkleases:counts[2]=0
  if not any(counts):return
  note('draining',counts=counts)
  if time.monotonic()>end:raise RuntimeError('busy')
  time.sleep(6)
def first():
 for path in ('/run/quantlab-install.lock','/run/quantlab-release.lock','/run/lock/quantlab-formula-release.lock'):
  fd=os.open(path,os.O_RDONLY|os.O_NOFOLLOW)
  fcntl.flock(fd,fcntl.LOCK_EX|fcntl.LOCK_NB)
  locks.append(fd)
 assert all(not os.path.lexists(p) for p in (stage,bak,temp,env))
 assert all(x.resolve()==x for x in (app,app/'backups',binfile,temp.parent))
 assert shutil.disk_usage(app).free>4*1024**3
 assert run('docker','inspect',pg,'--format','{{.Image}}')==image
 assert scratch not in run('docker','ps','-a','--format','{{.Names}}').splitlines()
 assert sql("select count(*) from forward_accounts where blocked like '%窗口行情 301698 %' and phase='close' and due<=now()")=='9'
 assert check(OLD,True)==198528
 return other(),timers()
def alarm(*_):raise TimeoutError()
def control(word):
 signal.alarm(160)
 try:assert sys.stdin.buffer.readline().decode().strip()==word
 finally:signal.alarm(0)
def files():
 global log
 bak.mkdir(mode=0o700)
 log=(bak/'operation.log').open('x')
 own(bak)
 stage.mkdir(mode=0o700)
 own(stage)
 assert stage.stat().st_dev==binfile.stat().st_dev
 signal.alarm(270)
 try:
  with upload.open('xb') as f:
   n=73638072
   while n:
    data=sys.stdin.buffer.read(min(n,1048576))
    if not data:raise EOFError()
    f.write(data)
    n-=len(data)
   f.flush();os.fsync(f.fileno())
 finally:signal.alarm(0)
 own(upload)
 assert sha(upload)==NEW
 shutil.copy2(binfile,bak/'backtest')
 assert sha(bak/'backtest')==OLD
 with tarfile.open(bak/'config.tar','x') as tar:
  for p in (app/'.env',app/'config/backtest.yaml',P('/etc/systemd/system/quantlab@.service'),P('/etc/systemd/system/quantlab@backtest.service.d')):
   tar.add(p,arcname=str(p).lstrip('/'))
 with tarfile.open(bak/'config.tar') as tar:
  for m in tar:
   if m.isfile():assert hashlib.sha256(tar.extractfile(m).read()).hexdigest()==sha('/'+m.name)
 note('verified-files',host=socket.gethostname(),attempt=TAG,old=OLD,new=NEW,free=shutil.disk_usage(app).free)

def save(name,value):
 with (bak/name).open('x') as f:
  json.dump(value,f,sort_keys=True);f.flush();os.fsync(f.fileno())
def start_restore():
 cid=run('docker','run','-d','--name',scratch,'--network','none','--memory=512m','--cpus=1','--pull=never','-e','POSTGRES_USER=quantlab','-e','POSTGRES_HOST_AUTH_METHOD=trust',image,'postgres','-c','shared_buffers=32MB','-c','compute_query_id=on','-c','shared_preload_libraries=monitor','-c','listen_addresses=127.0.0.1')
 assert len(cid)==64
 return cid
def test_restore(cid):
 assert run('docker','inspect',scratch,'--format','{{.Id}}')==cid
 save('isolated.json',dict(id=cid,volume=run('docker','inspect',cid,'--format','{{range .Mounts}}{{.Name}}{{end}}')))
 for _ in range(50):
  try:
   run('docker','exec',cid,'pg_isready','-U','quantlab','-h','127.0.0.1')
   break
  except RuntimeError:time.sleep(1)
 else:raise RuntimeError('isolated start')
 run('docker','exec',cid,'createdb','-U','quantlab',db)
 assert sql("select current_database()",cid)==db
 note('isolated-ready',id=cid)
def backup(cid):
 arc=bak/'quantlab_backtest.dump'
 with arc.open('xb') as f:
  run('docker','exec',pg,'pg_dump','-U','quantlab','-Fc','--no-owner','--no-acl','--no-tablespaces','--lock-wait-timeout=4s',db,out=f,t=235)
  f.flush();os.fsync(f.fileno())
 with arc.open('rb') as f:listing=run('docker','exec','-i',cid,'pg_restore','-l',stdin=f)
 tables=['forward_'+n for n in ['accounts','events','daily','snapshots','orders','fills']]+['backtest_job']
 assert all('TABLE DATA public '+n+' ' in listing for n in tables)
 with arc.open('rb') as f:run('docker','exec','-i',cid,'pg_restore','--exit-on-error','--file=/dev/null',stdin=f,t=190)
 note('archive-readable',bytes=arc.stat().st_size)
 with arc.open('rb') as f:run('docker','exec','-i',cid,'pg_restore','-U','quantlab','--exit-on-error','--no-owner','--no-acl','--no-tablespaces','-d',db,stdin=f,t=320)
 q='select '+','.join('(select count(*) from '+n+')' for n in tables)
 cnt=sql(q)
 assert cnt==sql(q,cid)
 save('verified.json',dict(files={p.name:sha(p) for p in (bak/'backtest',bak/'config.tar',arc)},tables=tables,rows=cnt))
 note('restore-tested',manifest=sha(bak/'verified.json'),counts=cnt)
def pause():
 temp.parent.mkdir(exist_ok=True,mode=0o755)
 for p,data in [(env,'FORWARD_WORKER_ENABLED=false\n'),(temp,'[Service]\nEnvironmentFile='+str(env)+'\n')]:
  with p.open('x') as f:f.write(data)
  own(p)
 sc('daemon-reload')
def unpause():
 for p in (temp,env):
  if p in owned and os.path.lexists(p):
   assert ident(p)==owned[p]
   p.unlink()
 sc('daemon-reload')
def restart(digest,worker):
 sc('restart',unit)
 for _ in range(40):
  try:p=check(digest,worker)
  except Exception:time.sleep(1)
  else:
   assert prop(unit,'NRestarts')=='0'
   note('active',pid=p,sha=digest,worker=worker)
   return p
 raise RuntimeError('startup')
def install(src,digest,previous):
 assert sha(src)==digest and sha(binfile)==previous and ident(stage)==owned[stage]
 swap=stage/('install-'+digest[:10])
 with swap.open('xb') as out,src.open('rb') as inp:
  shutil.copyfileobj(inp,out);out.flush();os.fchmod(out.fileno(),0o755);os.fsync(out.fileno())
 assert sha(swap)==digest
 os.replace(swap,binfile)
 note('replaced',sha=digest)
before="\\set ON_ERROR_STOP on\nSET default_transaction_read_only = on;\nSET statement_timeout = '5s';\nSET lock_timeout = '1500ms';\nSET timezone = 'Asia/Shanghai';\n-- Keep the baseline in this server-local psql session. Do not use echo or query logging.\nWITH original AS (\n SELECT a.id, a.revision AS rev, s.digest, a.due::date AS day,\n  (SELECT md5(coalesce(string_agg(to_jsonb(d)::text,',' ORDER BY d.day),'')) FROM forward_daily d WHERE d.account_id=a.id AND d.day<a.due::date) AS prior,\n  NOT EXISTS(SELECT FROM forward_daily d WHERE d.account_id=a.id AND d.day=a.due::date) AND\n  NOT EXISTS(SELECT FROM forward_events e WHERE e.account_id=a.id AND e.day=a.due::date AND e.phase='close') AS clean\n FROM forward_accounts a JOIN forward_snapshots s ON s.account_id=a.id\n WHERE a.blocked LIKE '%窗口行情 301698 %' AND a.phase='close' AND a.due<=now()\n)\nSELECT coalesce(jsonb_agg(to_jsonb(o)), '[]'::jsonb) AS cohort FROM original o\n\\gset\n"
after="WITH original AS (\n SELECT * FROM jsonb_to_recordset(:'cohort'::jsonb) AS o(id bigint,rev bigint,digest text,day date,prior text,clean boolean)\n), check_rows AS (\n SELECT o.*, a.revision, a.blocked, a.status, a.lease_until, s.digest AS current_digest,\n (SELECT count(*) FROM forward_daily d WHERE d.account_id=o.id AND d.day=o.day) AS ledger,\n (SELECT count(*) FROM forward_events e WHERE e.account_id=o.id AND e.day=o.day AND e.phase='close') AS closes,\n (SELECT md5(coalesce(string_agg(to_jsonb(d)::text,',' ORDER BY d.day),'')) FROM forward_daily d WHERE d.account_id=o.id AND d.day<o.day) AS current_prior\n FROM original o LEFT JOIN forward_accounts a ON a.id=o.id LEFT JOIN forward_snapshots s ON s.account_id=o.id\n)\nSELECT count(*) AS sample,\n count(*) FILTER(WHERE clean AND day='2026-12-31') AS valid_start,\n count(*) FILTER(WHERE blocked LIKE '%窗口行情 301698 %') AS still_301698,\n count(*) FILTER(WHERE blocked IS NOT NULL AND blocked NOT LIKE '%窗口行情 301698 %') AS other_block,\n count(*) FILTER(WHERE revision IS NULL OR current_digest IS DISTINCT FROM digest OR current_prior IS DISTINCT FROM prior) AS changed_or_missing,\n count(*) FILTER(WHERE clean AND revision=rev+1 AND current_digest=digest AND current_prior=prior AND blocked IS NULL AND lease_until IS NULL AND ledger=1 AND closes=1) AS recovered,\n count(*) FILTER(WHERE revision>rev+1 OR ledger<>closes OR ledger>1 OR closes>1) AS unexpected\nFROM check_rows;\n"
extras="""WITH orig AS (select * from jsonb_to_recordset(:'cohort'::jsonb) as o(id bigint))
select (select count(*) from forward_orders x join orig o on o.id=x.account_id),
count(*),count(distinct (account_id,seq)),count(*) filter(where not (payload ? 'fee')) from forward_fills f join orig on orig.id=f.account_id;"""
def cohort():
 return sp.Popen(['docker','exec','-i','-e','PGOPTIONS=-c default_transaction_read_only=on',pg,'psql','-XqAt','-v','ON_ERROR_STOP=1','-U','quantlab','-d',db],stdin=sp.PIPE,stdout=sp.PIPE,stderr=sp.DEVNULL,text=True)
def sample(proc,init=False):
 signal.alarm(25)
 try:
  proc.stdin.write((before if init else '')+after+extras+'\n');proc.stdin.flush()
  vals=list(map(int,proc.stdout.readline().strip().split('|')))
  trading=list(map(int,proc.stdout.readline().strip().split('|')))
  assert len(vals)==7 and len(trading)==4
  note('301698',sample=vals[0],original=vals[1],waiting=vals[2],other=vals[3],changed=vals[4],recovered=vals[5],unexpected=vals[6],orders=trading[0],fills=trading[1],unique_fills=trading[2],missing_fee=trading[3])
  return vals,trading
 finally:signal.alarm(0)
def cleanup():
 try:
  assert ident(stage)==owned[stage] and ident(upload)==owned[upload] and upload.stat().st_nlink==1
  assert list(stage.iterdir())==[upload] and sha(upload)==NEW and not any(os.path.ismount(p) for p in [stage,upload])
  assert str(stage) not in sc('show',unit,'-p','ExecStart','-p','WorkingDirectory','-p','EnvironmentFiles')
  assert not str(P('/var/www/quantlab/current').resolve()).startswith(str(stage))
  if shutil.which('lsof'):
   assert sp.run(['lsof','-t','+D',str(stage)],stdout=sp.DEVNULL,stderr=sp.DEVNULL,timeout=25).returncode==1
  else:
   for path in P('/proc').glob('[0-9]*/fd/*'):
    try:target=os.readlink(path)
    except OSError:continue
    assert target not in (str(stage),str(upload))
  ids=run('docker','ps','-aq').splitlines()
  if ids:assert str(stage) not in run('docker','inspect','--format','{{json .Mounts}}',*ids)
  space=shutil.disk_usage(app).free
  assert ident(upload)==owned[upload] and ident(stage)==owned[stage]
  upload.unlink();stage.rmdir()
  note('cleaned',before=space,after=shutil.disk_usage(app).free,absent=not stage.exists())
 except Exception as e:note('cleanup-pending',error=type(e).__name__)

def execute():
 signal.signal(signal.SIGALRM,alarm)
 others,scheduled=first()
 note('locked',units=others,timers=len(scheduled),attempt=TAG,base='sql-0b46dae-da55eb1-05')
 control('authorized '+TAG+' '+H)
 assert check(OLD,True)==198528 and others==other()
 files()
 drain(False,100)
 cid=start_restore()
 changing=False
 proc=None
 corrupt=False
 good=False
 try:
  try:
   test_restore(cid)
   drain(False,100)
   changing=True
   pause()
   restart(OLD,False)
   drain()
   note('drained')
   backup(cid)
  finally:
   assert run('docker','inspect',scratch,'--format','{{.Id}}')==cid
   run('docker','stop',cid)
   note('restore-stopped',id=cid)
  drain()
  proc=cohort()
  start,tr=sample(proc,True)
  assert start==[9,9,9,0,0,0,0] and tr[1]==tr[2] and tr[3]==0
  assert other()==others and timers()==scheduled and check(OLD,False)
  assert not any(busy())
  install(upload,NEW,OLD)
  restart(NEW,False)
  assert sample(proc)==(start,tr)
  drain()
  unpause()
  p=restart(NEW,True)
  end=time.monotonic()+300
  previous=None
  while True:
   assert pid(unit)==p and prop(unit,'NRestarts')=='0'
   vals,trade=sample(proc)
   corrupt=bool(vals[4] or vals[6] or trade[1]!=trade[2] or trade[3] or trade[1]<tr[1] or trade[0]<tr[0])
   if corrupt:raise RuntimeError('ledger')
   if vals==[9,9,0,0,0,9,0]:
    if previous==trade:break
    previous=trade
    time.sleep(19)
   else:
    assert time.monotonic()<end
    time.sleep(15)
  assert check(NEW,True)==p and other()==others and timers()==scheduled
  assert not temp.exists() and not env.exists()
  mem=int(prop(unit,'MemoryCurrent'))
  assert mem<int(prop(unit,'MemoryMax'))
  note('verified',memory=mem,timers=len(scheduled),others_unchanged=True,pid=p,ports=[8092,8093],health='ok',dashboard='ok',seasons='ok')
  receipt=dict(at=dt.datetime.now().astimezone().isoformat(),tag=TAG,commit=H,artifact=NEW,backup=sha(bak/'verified.json'),original=start,result=vals,trade_before=tr,trade_after=trade,pid=p)
  save('receipt.json',receipt)
  good=True
  note('success',receipt=sha(bak/'receipt.json'),commit=H,artifact=NEW)
  cleanup()
  note('post-clean',pid=check(NEW,True),current=other()==others)
 except BaseException as ex:
  note('exception',kind=type(ex).__name__,lines=[v.lineno for v in traceback.extract_tb(ex.__traceback__)],info=str(ex)[:120] if isinstance(ex,RuntimeError) else '')
  if changing and not good:
   if sha(binfile)==NEW:
    if not temp.exists():pause()
    sc('stop',unit)
    drain()
    if corrupt:
     note('stopped-for-ledger-review')
     raise
    assert sha(bak/'backtest')==OLD
    install(bak/'backtest',OLD,NEW)
   assert sha(binfile)==OLD
   unpause()
   restart(OLD,True)
   note('restored',old=OLD,others=other()==others)
  raise
 finally:
  if proc:
   proc.stdin.close()
   proc.wait(timeout=10)
if __name__=='__main__':execute()
