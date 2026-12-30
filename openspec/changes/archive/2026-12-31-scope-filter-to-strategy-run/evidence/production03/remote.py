import os,sys,shutil,hashlib,json,time,datetime as dt,fcntl,subprocess as sp,tarfile,traceback,signal,re,socket,http.client,decimal,base64,stat,tempfile
from pathlib import Path as F
import psycopg
C=json.loads(base64.b64decode(sys.argv[1]))
assert sys.flags.optimize==0
os.umask(0o077)
tag='filter-6a7984ba-9109c653-03'
app=F('/opt/quantlab')
root=F('/var/www/quantlab')
backup=app/'backups'/tag
stage=app/('.stage-'+tag)
bins=stage/'be/bin'
site=root/'releases'/tag
old=root/'releases'/'personal-formulas-d7c0a1dd-02'
current=root/'current'
sysd=F('/etc/systemd/system')
drop=sysd/'quantlab@strategy.service.d/forward.conf'
hold=F('/run/systemd/system/quantlab@backtest.service.d/zzzzz-filter-03.conf')
envhold=F('/run/quantlab-filter-worker-03.env')
pg='quantlab-production-postgresql-1'
scratch='ql-restore-'+tag
mkt='quantlab_market_data'
bt='quantlab_backtest'
dbs=['quantlab_strategy','quantlab_formula','quantlab_mcp',bt]
order=['market','formula','backtest','strategy','mcp','gateway']
units=['quantlab@'+n if n!='mcp' else 'quantlab-mcp' for n in order]
cal='quantlab-forward-calendar'
timers=[]
locks=[]
saved={}
started=False
down=False
swap=False
activated=False
touched=False
owned={}
def stamp():return dt.datetime.now().astimezone().isoformat(timespec='seconds')
def note(k,**d):
 msg=json.dumps(dict(event=k,at=stamp(),**d),ensure_ascii=False)
 if backup.is_dir() and started:
  with (backup/'events.log').open('a') as f:f.write(msg+'\n')
 try: print(msg,flush=True)
 except (OSError,BrokenPipeError):
  if not started:raise
def run(*args,inp=None,timeout=75,stream=None,stdin=None,env=None):
 a=list(map(str,args))
 r=sp.run(a,input=inp,stdin=stdin,stdout=sp.PIPE if stream is None else stream,stderr=sp.PIPE,timeout=timeout,env=env)
 if r.returncode:
  msg=r.stderr.decode(errors='replace')[-650:]
  msg=re.sub(r'(?i)^(.*(?:dsn|password|secret|token|key=|postgres:|https?:|bearer|authorization).*)$','[private]',msg,flags=re.M)
  raise RuntimeError(a[0],r.returncode,msg)
 return (r.stdout or b'').decode(errors='replace').strip()
def sc(*a):return run('systemctl',*a,timeout=155)
def prop(u,v='ActiveState'):return sc('show','-p',v,'--value',u)
def digest(p):
 h=hashlib.sha256()
 with p.open('rb') as f:
  for x in iter(lambda:f.read(1048576),b''):h.update(x)
 return h.hexdigest()
def inventory(p):
 m={}
 for x in sorted(p.rglob('*')):
  assert not x.is_symlink() and (x.is_dir() or x.is_file())
  if x.is_file():m[str(x.relative_to(p))]=digest(x)
 return m
def ident(p):
 s=p.lstat()
 return [s.st_dev,s.st_ino]
def track(p):
 assert p.resolve()==p and p.exists()
 owned[str(p)]=ident(p)
def save(n,d):
 with (backup/n).open('x') as f:json.dump(d,f,ensure_ascii=False,indent=2)
def query(db,q,where=pg):
 return run('docker','exec','-e','PGOPTIONS=-c default_transaction_read_only=on -c statement_timeout=18000 -c lock_timeout=2500',where,'psql','-XqAt','-v','ON_ERROR_STOP=1','-U','quantlab','-d',db,'-c',q,timeout=30)
def idle():
 return query(bt,"select (select count(*) from backtest_job where status in ('RUNNING','QUEUED','CREATED'))+(select count(*) from backtest_dispatch where due is not null or lease_until>now())+(select count(*) from forward_accounts where lease_until>now())+(select count(*) from pg_locks where not granted or (locktype='advisory' and objid in (734819210,734819228)))+(select count(*) from pg_stat_activity where pid<>pg_backend_pid() and xact_start<now()-interval '60 seconds')")=='0'
def jobs():
 return [s.split()[0] for s in sc('list-units','--plain','--no-legend','--state=running,activating,deactivating','--type=service','quantlab-*').splitlines() if s.split()[0] not in ('quantlab-mcp.service','quantlab-observability-snapshot.service','quantlab-alert-freshness.service','quantlab-backtests.service')]
def checkold():
 assert socket.gethostname()=='VM-0-11-ubuntu' and current.is_symlink() and current.resolve()==old and ident(old)==[64514,2621441]
 assert digest(old/'index.html')==C['html']
 for n,u in zip(order,units):
  pid=prop(u,'MainPID')
  assert prop(u)=='active' and int(pid)>0 and digest(F('/proc')/pid/'exe')==digest(app/'bin'/n)==C['old'][n],n
 for n in ('market-sync','market-backfill'):
  assert digest(app/'bin'/n)==C['old'][n]
 assert not jobs() and idle(),('busy',jobs())
 assert query(mkt,"select coalesce(max(id),0) from market_ingest.daily_revision where source='daoshare' and dataset='suspend_d' and trade_date='2026-01-16'")=='5515'
 assert query(mkt,"select count(*) from market_ingest.daily_revision where source='daoshare' and dataset like 'bao_index_close%' and trade_date between '2025-09-25' and '2026-12-11'")=='0'
 assert query(mkt,"select to_regclass('market_ingest.forward_calendar') is null and to_regclass('market_ingest.suspension_correction') is null")=='t'
 assert dt.date.today()==dt.date(2026,12,31) and dt.datetime.now().hour<6
 assert shutil.disk_usage(app).free>15*10**9 and shutil.disk_usage('/srv/quantlab-data').free>10*10**9
 assert not any(os.path.lexists(x) for x in [stage,backup,site,drop,hold,envhold,app/'bin/correct-suspension',sysd/(cal+'.service'),sysd/(cal+'.timer')])
 assert not json.loads(run('docker','exec','quantlab-logging-prometheus-1','wget','-qO-','http://localhost:9090/api/v1/alerts'))['data']['alerts']
 run('nginx','-t')
def protect():
 for k in ['/run/quantlab-install.lock','/run/quantlab-release.lock','/run/lock/quantlab-formula-release.lock']:
  fd=os.open(k,os.O_RDONLY|os.O_NOFOLLOW)
  fcntl.flock(fd,fcntl.LOCK_EX|fcntl.LOCK_NB);locks.append(fd)
def waitcmd(word,seconds=220):
 signal.alarm(seconds)
 try:got=sys.stdin.readline().strip()
 finally:signal.alarm(0)
 assert got==word,('control',word)
def alarm(*a):raise TimeoutError('control')
signal.signal(signal.SIGALRM,alarm)
def unpack(k,folder):
 arc=stage/(k+'.tgz')
 assert arc.is_file() and arc.resolve()==arc and digest(arc)==C[k]['hash']
 track(arc)
 folder.mkdir(mode=0o755)
 track(folder)
 with tarfile.open(arc) as tf:
  paths=set()
  for m in tf:
   p=F(m.name)
   assert not p.is_absolute() and '..' not in p.parts and (m.isfile() or m.isdir())
   if m.isdir():continue
   assert str(p) in C[k]['items'] and str(p) not in paths
   paths.add(str(p))
   out=folder/p
   out.parent.mkdir(exist_ok=True,parents=True)
   with out.open('xb') as f:shutil.copyfileobj(tf.extractfile(m),f)
   out.chmod(0o755 if str(p).startswith('bin/') else 0o644)
 assert inventory(folder)==C[k]['items']
 for p in [folder]+[x for x in folder.rglob('*') if x.is_dir()]:p.chmod(0o755)
def ctl_backup():
 global live
 live=inventory(old)
 assert len(live)==1603
 shutil.copytree(old,backup/'web')
 assert inventory(backup/'web')==live
 save('old-web.json',live)
 for n in list(C['old']):shutil.copy2(app/'bin'/n,backup/n)
 for n,h in C['old'].items():assert digest(backup/n)==h
 paths=[app/'config',app/'.env',app/'market-sync.env',app/'market-backfill.env',F('/etc/quantlab-forward'),F('/etc/quantlab-mcp'),sysd/'quantlab@.service',sysd/'quantlab-mcp.service']
 paths+=list(sysd.glob('quantlab*.service.d'))+list(sysd.glob('quantlab-*.timer'))+list(sysd.glob('quantlab-market*.service'))
 with tarfile.open(backup/'config.tar','w') as a:
  for p in paths:
   if p.exists():a.add(p,arcname=str(p).lstrip('/'))
 with tarfile.open(backup/'config.tar') as a:
  for item in a:
   if item.isfile():assert hashlib.sha256(a.extractfile(item).read()).hexdigest()==digest(F('/')/item.name)
 save('units.json',{'timers':timers,'services':units,'config':digest(backup/'config.tar'),'old':C['old']})
 note('files-backed-up',web=len(live),units=units,config=digest(backup/'config.tar'))
def testdb():
 run('docker','run','-d','--name',scratch,'--network','none','--memory=512m','--cpus=1','--pull=never','-e','POSTGRES_USER=quantlab','-e','POSTGRES_HOST_AUTH_METHOD=trust','sha256:f51ef2d1f65ca79c1226b226a86cc91768d1782dafbd825cb9478bd173f2f8b5','postgres','-c','shared_buffers=32MB','-c','compute_query_id=on','-c','shared_preload_libraries=monitor','-c','listen_addresses=127.0.0.1')
 save('isolated.json',{'id':run('docker','inspect',scratch,'--format','{{.Id}}'),'mount':run('docker','inspect',scratch,'--format','{{range .Mounts}}{{.Name}}{{end}}')})
 for _ in range(35):
  try:
   run('docker','exec',scratch,'pg_isready','-U','quantlab','-h','127.0.0.1');return
  except RuntimeError:time.sleep(1)
 raise RuntimeError('isolated postgres')

import shlex
def environment():
 e={'PATH':'/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin','HOME':'/opt/quantlab','TZ':'Asia/Shanghai','PGOPTIONS':'-c lock_timeout=3500'}
 for n in ['market-sync.env','market-backfill.env']:
  for line in (app/n).read_text().splitlines():
   if line.startswith(('MARKET_SYNC_','DAOSHARE_API_KEY=')) and '=' in line:
    key,val=line.split('=',1)
    e[key]=shlex.split(val)[0]
 assert e['MARKET_SYNC_DSN'] and e['DAOSHARE_API_KEY']
 return e
def dbackup(db):
 arc=backup/(db+'.dump')
 opts=[]
 parts={}
 with psycopg.connect(environment()['MARKET_SYNC_DSN'],autocommit=True) as source:
  with source.transaction():
   source.execute('SET TRANSACTION ISOLATION LEVEL REPEATABLE READ, READ ONLY')
   if db==mkt:
    assert source.execute('select current_database()').fetchone()[0]==mkt
    source.execute('SET LOCAL enable_seqscan=off')
    opts=['--snapshot='+source.execute('select pg_export_snapshot()').fetchone()[0]]
    kept=['market_ingest.'+x for x in ('batch','stock_suspension','daily_revision','daily_attempt','request_budget')]
    for a,b in source.execute("select schemaname,tablename from pg_tables where schemaname not in ('pg_catalog','information_schema')"):
     rel=a+'.'+b
     if rel not in kept:opts+=['--exclude-table-data='+rel]
    parts={'market_ingest.daily_revision_row':"revision_id=5515 UNION ALL SELECT * FROM market_ingest.daily_revision_row WHERE revision_id<>5515 and object_code in ('000300.SH','000001.SH') and revision_id in (select id from market_ingest.daily_revision where source='daoshare' and dataset='index_daily' and trade_date between '2025-09-25' and '2026-12-30')",'bao_history_v1.observation':"(symbol='sh.688005' and trade_date between '2026-01-13' and '2026-01-19') or (symbol in ('sh.000001','sh.000300') and trade_date between '2025-09-25' and '2026-12-30')"}
    for rel,where in parts.items():
     with (backup/(rel+'.bin')).open('xb') as f,source.cursor().copy('copy (select * from '+rel+' where '+where+') to stdout (format binary)') as copy:
      for block in copy:f.write(block)
   with arc.open('xb') as f:run('docker','exec',pg,'pg_dump','-U','quantlab','-Fc','--no-owner','--no-acl','--no-tablespaces','--lock-wait-timeout=4s',*opts,db,stream=f,timeout=235)
 assert arc.stat().st_size>1000
 run('docker','exec',scratch,'createdb','-U','quantlab',db)
 with arc.open('rb') as f:
  listing=run('docker','exec','-i',scratch,'pg_restore','-l',stdin=f)
 assert 'TABLE DATA' in listing
 with arc.open('rb') as f:
  run('docker','exec','-i',scratch,'pg_restore','-U','quantlab','--exit-on-error','--no-owner','--no-acl','--no-tablespaces','-d',db,stdin=f,timeout=260)
 for rel in parts:
  with (backup/(rel+'.bin')).open('rb') as f:
   run('docker','exec','-i',scratch,'psql','-Xq','-U','quantlab','-v','ON_ERROR_STOP=1','-d',db,'-c','copy '+rel+' from stdin (format binary)',stdin=f)
 if db==mkt:
  q="""select (select count(*) from market_ingest.daily_revision),(select count(*) from market_ingest.stock_suspension),(select count(*) from market_ingest.daily_revision_row where revision_id=5515),(select fingerprint from market_ingest.daily_revision where id=5515)"""
  assert query(db,q,scratch)==query(db,q) and '|16|e5470db' in query(db,q)
  assert query(db,"select count(distinct trade_date) from bao_history_v1.latest where symbol='sh.000001' and trade_date between '2025-09-25' and '2026-12-11'",scratch)=='292'
  assert query(db,"select count(*) from market_ingest.daily_revision_row where revision_id<>5515 and object_code in ('000300.SH','000001.SH')",scratch)==query(db,"select count(*) from market_ingest.daily_revision_row where revision_id in (select id from market_ingest.daily_revision where source='daoshare' and dataset='index_daily' and trade_date between '2025-09-25' and '2026-12-30') and object_code in ('000300.SH','000001.SH')")
  assert query(db,"select count(distinct trade_date) from bao_history_v1.latest where symbol='sh.000300' and trade_date between '2025-09-25' and '2026-12-11'",scratch)=='292'
  for x in [arc]+[backup/(k+'.bin') for k in parts]:
   shutil.copyfile(x,mirror/x.name)
   assert digest(x)==digest(mirror/x.name)
 else:
  tables=query(db,"select quote_ident(schemaname)||'.'||quote_ident(tablename) from pg_tables where schemaname not in ('pg_catalog','information_schema') order by 1").splitlines()
  assert tables
  q='select '+','.join('(select count(*) from '+t+')' for t in tables if not any(k in t for k in ['heartbeat','worker_health','worker_slot']))
  assert query(db,q,scratch)==query(db,q),'restored rows '+db
 note('restore-pass',database=db,bytes=arc.stat().st_size,sha256=digest(arc))
def activeTimers():
 return [s.split()[0] for s in sc('list-units','--plain','--no-legend','--type=timer','--state=active','quantlab-*').splitlines() if s.split()[0].startswith(('quantlab-market-','quantlab-chart-','quantlab-verified','quantlab-external','quantlab-backtests.'))]
def tool(*args):
 return run('runuser','-u','quantlab','--',*args,env=environment(),timeout=480)
def init_sources():
 global preview,bars,x
 assert digest(app/'bin/verified-v1/reconcile.py')=='f4708fdba029fc15042344a4e063aa22e1515f1abe4bd2c2a71beb8cc431cab4'
 sys.path.insert(0,str(app/'bin/verified-v1'))
 import reconcile as x,baostock as bs
 socket.setdefaulttimeout(18)
 assert bs.login().error_code=='0'
 try:bars=x.fetch(bs,'sh.688005',dt.date(2026,1,13),dt.date(2026,1,19))
 finally:bs.logout()
 assert len(bars)==5 and all(bars[dt.date(2026,1,i)][3]==decimal.Decimal('37.35') and bars[dt.date(2026,1,i)][6] is False for i in (14,15,16))
 assert bars[dt.date(2026,1,13)][3]==decimal.Decimal('37.35') and bars[dt.date(2026,1,19)][6] is True
 # stage root is searchable, only the approved executables are exposed to the service account
 for f in [stage,stage/'be',bins]:
  shutil.chown(f,group='quantlab');f.chmod(0o750)
 preview=json.loads(tool(bins/'correct-suspension'))
 assert preview['Original']==5515 and preview['OriginalHash']=='e5470db453a08bd69e80d533a4135f4d44f0e7682ef2d7c65243fa5011e497c1' and preview['Rows']==16 and preview['Before']=='09:30-09:30' and preview['After']=='全天'
 save('suspension-preview.json',preview)
 note('suspension-preview',revision=5515,rows=16,fingerprint=preview['NewHash'])
 assert query(mkt,C['rehearsal'])=='305|13|292|305|242|242|60'
 assert query(mkt,C['paired'])=='sh.000001|292|292|292||46|0\nsh.000300|292|292|292||46|0'
def processhalt():
 published=json.loads(tool(bins/'correct-suspension','--apply-revision','5515'))
 assert published['Published']>5515 and published['NewHash']==preview['NewHash']
 rev=published['Published']
 save('suspension.json',published)
 assert json.loads(tool(bins/'correct-suspension'))['Before']=='全天'
 with psycopg.connect(environment()['MARKET_SYNC_DSN'],autocommit=True) as db:
  assert db.execute("select pg_try_advisory_lock(734819228)").fetchone()[0]
  db.execute("set lock_timeout='2s'")
  db.execute("set statement_timeout='20s'")
  a,b=dt.date(2026,1,14),dt.date(2026,1,16)
  days=[a,dt.date(2026,1,15),b]
  versions=x.revisions(db,a,b,False)
  orig=db.execute("select object_code,payload from market_ingest.daily_revision_row where revision_id=5515 order by object_code").fetchall()
  new=db.execute("select object_code,payload from market_ingest.daily_revision_row where revision_id=%s order by object_code",(rev,)).fetchall()
  assert len(new)==len(orig)==16
  for code,raw in orig:
   if code=='688005.SH':raw['suspend_timing']=''
  assert orig==new
  # Only persist the target day. Verify the two prior days against their actual bars without adding observations.
  refs=x.references(db,'sh.688005',versions,set(days))
  prev=bars[dt.date(2026,1,13)][3]
  for day in days:
   assert x.classify(bars[day],None,refs[day],prev)=='HALT_MATCH'
   prev=bars[day][3]
  assert refs[b]['revision_ids']['suspend_d']==rev
  assert not db.execute("select 1 from bao_history_v1.latest where symbol=%s and trade_date=%s",('sh.688005',b)).fetchone()
  assert db.execute("select max(id) from market_ingest.daily_revision where source='daoshare' and dataset='suspend_d' and trade_date=%s",(b,)).fetchone()[0]==rev
  # Use the installed reconciler for classification, evidence and digest. Restrict its COPY to the single authorized observation.
  import contextlib
  written=[]
  class OnlyTarget:
   def execute(self,*args,**kwargs):return db.execute(*args,**kwargs)
   def transaction(self):return db.transaction()
   def cursor(self):return self
   @contextlib.contextmanager
   def copy(self,statement):
    with db.cursor().copy(statement) as cp:
     class Sink:
      def write_row(self,row):
       if row[1]!=b:return
       assert row[:6]==('sh.688005',b,False,True,'HALT_MATCH',False) and not written
       assert row[8].obj['reference']['revision_ids']['suspend_d']==rev
       cp.write_row(row)
       written.append(row[1])
     yield Sink()
  x.guard()
  x.reconcile(OnlyTarget(),'sh.688005',days,{d:bars[d] for d in days},versions,True)
  assert written==[b]
  verdict='HALT_MATCH'
  sym='sh.688005'
  assert db.execute("select count(*) from bao_history_v1.latest where trade_date=%s and symbol=%s and verdict='HALT_MATCH' and gap and not trading and (bar->>3)::numeric=37.35 and (evidence#>>'{reference,revision_ids,suspend_d}')::bigint=%s",(b,sym,rev)).fetchone()[0]==1
  counts=db.execute("""with days as (select trade_date from trading_calendar where is_open and trade_date<='2026-12-25' order by trade_date desc limit 250),
  t as (select d.trade_date,b.close_price,b.volume,s.suspend_type from days d left join market_bar b on b.trade_date=d.trade_date and b.stock_code='688005' and b.period='day'
  left join market_ingest.stock_suspension s on s.trade_date=d.trade_date and s.ts_code='688005.SH' and s.source='daoshare' and s.suspend_type='S' and s.suspend_timing='')
  select count(*),count(*) filter(where close_price is null and suspend_type is null),count(*) filter(where trade_date='2026-01-16' and close_price is null and suspend_type='S'),count(*)filter(where trade_date='2026-01-19' and close_price=33.18 and volume>0) from t""").fetchone()
  assert counts==(250,0,1,1),counts
 note('suspension-verified',revision=rev,unchanged=15,window=counts,halt=verdict,prior='37.35',resumed='33.18')

def replace(src,dst,mode=0o755):
 assert not dst.is_symlink() and src.is_file() and not src.is_symlink()
 tmp=dst.parent/('.'+tag+'-'+dst.name)
 assert not os.path.lexists(tmp)
 with src.open('rb') as a,tmp.open('xb') as b:
  shutil.copyfileobj(a,b);b.flush();os.fsync(b.fileno())
 assert digest(src)==digest(tmp)
 tmp.chmod(mode)
 os.replace(tmp,dst)
def link(target):
 linkname=root/('.next-'+tag)
 assert target.resolve()==target and target.is_dir() and not os.path.lexists(linkname)
 linkname.symlink_to(target)
 os.replace(linkname,current)
 assert current.resolve()==target
def expectHTTP(path,expected=None):
 c=http.client.HTTPConnection('127.0.0.1',80,timeout=9)
 try:
  c.request('GET',path,headers={'Host':'quantlab.wang'})
  r=c.getresponse()
  b=r.read()
  assert r.status==200,(path,r.status)
  if expected is not None:assert hashlib.sha256(b).hexdigest()==expected,path
  elif path.startswith('/api/'):assert json.loads(b)['code']==0
  elif path=='/healthz':assert json.loads(b)['status']=='ok'
 finally:c.close()
def websmoke(front=False):
 expectHTTP('/',C['FE4']['items']['index.html'] if front else C['html'])
 for path in ['/healthz','/api/v1/dashboard/metrics','/api/v1/forward/seasons','/backtests','/strategies','/forward/new','/trainings']:expectHTTP(path)
 if front:
  for path,h in C['FE4']['items'].items():
   if path.startswith('assets/') and path.endswith(('.js','.css')):expectHTTP('/'+path,h)
def waitup(u,port=None):
 for _ in range(45):
  if prop(u)=='active':
   try:
    if port:socket.create_connection(('127.0.0.1',port),timeout=.4).close()
    return
   except OSError:pass
  time.sleep(1)
 raise RuntimeError('start '+u)
def envcheck(u,key):
 pid=int(prop(u,'MainPID'))
 assert pid>0
 return (key+'=true').encode() in F('/proc/'+str(pid)+'/environ').read_bytes().split(b'\0')
def checkapps(new):
 for u,n in zip(units,order):
  assert prop(u)=='active',u
  sha=C['BE6']['items']['bin/'+n] if new else C['old'][n]
  assert digest(app/'bin'/n)==digest(F('/proc')/prop(u,'MainPID')/'exe')==sha,n
 assert envcheck('quantlab@strategy','FORWARD_ENABLED')==new
 assert envcheck('quantlab@backtest','FORWARD_ENABLED')
 for n in [8000,8092,8084,8190]:socket.create_connection(('127.0.0.1',n),timeout=3).close()
def startapps():
 for u,n in zip(units,order):
  sc('start',u)
  waitup(u,{'strategy':8084,'backtest':8092,'gateway':8000,'mcp':8190}.get(n))
 time.sleep(3)
def pauseWorker():
 hold.parent.mkdir(exist_ok=True,mode=0o755)
 with envhold.open('x') as f:f.write('FORWARD_WORKER_ENABLED=false\n')
 with hold.open('x') as f:f.write('[Service]\nEnvironmentFile='+str(envhold)+'\n')
 track(hold);track(envhold)
def releaseWorker():
 for p in (hold,envhold):
  if p.exists():
   assert ident(p)==owned[str(p)]
   p.unlink()
 sc('daemon-reload')
def resumetimers():
 for t in timers:
  if prop(t)!='active':sc('start',t)
 assert set(timers).issubset(activeTimers())
def usercounts():
 return query(bt,"select (select count(*) from forward_accounts),(select coalesce(sum(revision),0) from forward_accounts),(select count(*) from forward_orders),(select count(*) from forward_fills),(select count(*) from forward_snapshots),(select count(*) from backtest_job)")
def calendar():
 before=query(mkt,"select max(trade_date) from market_ingest.session where source='daoshare'")
 assert before=='2026-12-30'
 argv=[bins/'market-backfill','--mode','forward-calendar','--request-interval','500ms','--timeout','10m']
 tool(*argv)
 def caldata():
  return query(mkt,"select count(*),min(trade_date),max(trade_date),sum(is_open::int),sum(revision),min(fetched_at),max(fetched_at) from market_ingest.forward_calendar where source='daoshare' and exchange='SSE' and trade_date between '2026-12-31' and '2027-12-31'")
 first=caldata()
 assert first.startswith('366|2026-12-31|2027-12-31|244|366|'),first
 tool(*argv)
 assert first==caldata()
 assert before==query(mkt,"select max(trade_date) from market_ingest.session where source='daoshare'")
 data=json.loads(query(mkt,"select json_object_agg(trade_date::text,is_open order by trade_date) from market_ingest.forward_calendar where source='daoshare' and exchange='SSE' and trade_date between '2026-12-31' and '2027-01-06'"))
 assert [d for d in sorted(data) if data[d]][:3]==['2026-12-31','2027-01-04','2027-01-05']
 note('calendar-pass',result=first,dates=data)
 waitcmd('preview-passed')
def archive():
 start=C['from']
 n=C['count']
 assert C.get('supplement') and (start,n)==('2025-09-25',292)
 assert query(mkt,C['paired'])==C['expectedPair']
 tool(bins/'market-backfill','--mode','backfill','--start',start,'--end','2026-12-11','--datasets','bao_index_close','--timeout','6m')
 result=query(mkt,"""select dataset,count(*),count(distinct r.trade_date),count(*)filter(where not r.withdrawn and r.revision_scope='full' and o.object_code=split_part(r.dataset,'/',2) and (o.payload->>'close')::float8=(a.bar->>3)::float8 and o.payload->>'digest'=a.digest and r.visible_at=((r.trade_date+time '23:59:59.999999') at time zone 'Asia/Shanghai')) from market_ingest.daily_revision r join market_ingest.daily_revision_row o on r.id=o.revision_id left join bao_history_v1.latest a on a.trade_date=r.trade_date and a.symbol='sh.'||left(o.object_code,6) where r.source='daoshare' and r.dataset in ('bao_index_close/000001.SH','bao_index_close/000300.SH') and r.trade_date between '2025-09-25' and '2026-12-11' group by 1 order by 1""")
 assert result.splitlines()==['bao_index_close/'+sym+'|292|292|292' for sym in ['000001.SH','000300.SH']],result
 check=query(mkt,C['rehearsal'])
 assert check=='305|305|292|305|242|242|60',check
 note('index-pass',result=result,replay=check)
def migrate():
 assert query(bt,"select count(*) from pg_attribute where attrelid='backtest_report'::regclass and attname in ('total_return','annual_return') and format_type(atttypid,atttypmod)='numeric(10,6)'")=='2'
 ddl='BEGIN; SET LOCAL lock_timeout=\'3s\'; SET LOCAL statement_timeout=\'45s\';\n'+'\n'.join(p.read_text() for p in sorted((stage/'be/migrations').glob('*.sql')))+'\nCOMMIT;'
 for host in (scratch,pg):
  run('docker','exec','-i',host,'psql','-v','ON_ERROR_STOP=1','-Xq','-U','quantlab','-d',bt,inp=ddl.encode())
  assert query(bt,"select count(*) from pg_attribute where (attrelid='backtest_report'::regclass and attname in ('total_return','annual_return') and format_type(atttypid,atttypmod)='numeric(30,6)') or (attrelid='backtest_order'::regclass and attname='settlement' and atttypid='jsonb'::regtype)",host)=='3'
 run('docker','stop',scratch)
 note('migrations-pass',ids=['0007','0008'])
def startup():
 global swap
 swap=True
 for n in order+['market-backfill','market-sync','correct-suspension']:
  replace(bins/n,app/'bin'/n)
 for ext in ['.service','.timer']:replace(stage/'be/deploy'/(cal+ext),sysd/(cal+ext),0o644)
 with drop.open('x') as f:f.write('[Service]\nEnvironment=FORWARD_ENABLED=true\n')
 drop.chmod(0o644);track(drop)
 pauseWorker()
 sc('daemon-reload')
 startapps()
 checkapps(True)
 assert not envcheck('quantlab@backtest','FORWARD_WORKER_ENABLED')
 websmoke()
 assert usercounts()==saved['counts']
 note('backend-live',worker='held',gateway='healthy')
def rollback():
 note('recovery-start')
 if (backup/'isolated.json').exists():
  if run('docker','inspect',scratch,'--format','{{.Id}}')==json.loads((backup/'isolated.json').read_text())['id']:run('docker','stop',scratch)
 if current.resolve()==site:link(old)
 assert current.resolve()==old
 if swap:
  if (sysd/(cal+'.timer')).is_file():sc('disable','--now',cal+'.timer')
  if prop(cal+'.service') in ('activating','active'):sc('stop',cal+'.service')
  sc('stop',*reversed(units))
  if usercounts()!=saved['counts']:
   raise RuntimeError('new business state, old consumers fenced')
  for n,h in C['old'].items():
   assert digest(backup/n)==h
   replace(backup/n,app/'bin'/n)
  for n in ['bin/correct-suspension','deploy/'+cal+'.service','deploy/'+cal+'.timer']:
   p=app/n if n.startswith('bin/') else sysd/F(n).name
   if p.exists():
    assert digest(p)==C['BE6']['items'][n]
    p.rename(backup/('disabled-'+p.name))
  if drop.exists():
   assert ident(drop)==owned[str(drop)]
   drop.rename(backup/'disabled-forward.conf')
  releaseWorker()
 if down:startapps()
 assert envcheck('quantlab@backtest','FORWARD_WORKER_ENABLED')
 checkapps(False)
 websmoke()
 resumetimers()
 note('recovered',original=old.name,retainedRevisions=touched)

def dispatch():
 global started,down,touched,activated,mirror
 assert C['supplement'] and C['count']==292
 protect()
 checkold()
 checkapps(False)
 websmoke()
 note('locked',dev=C['heads'])
 waitcmd('proceed',340)
 checkold()
 mirror=F('/srv/quantlab-data')/(tag+'-market-backup')
 assert not os.path.lexists(mirror)
 backup.mkdir(mode=0o700)
 mirror.mkdir(mode=0o700)
 started=True
 stage.mkdir(mode=0o700)
 track(stage)
 note('upload',path=str(stage),identity=ident(stage))
 waitcmd('transferred',900)
 assert dt.datetime.now().hour<6
 unpack('BE6',stage/'be')
 unpack('FE4',site)
 save('owned.json',owned)
 note('verified-archives',files=[len(C[k]['items']) for k in ['BE6','FE4']])
 init_sources()
 testdb()
 assert query('postgres','show shared_preload_libraries',scratch)=='monitor'
 assert query('postgres','show compute_query_id',scratch)=='on'
 assert run('docker','inspect',scratch,'--format','{{.HostConfig.NetworkMode}}')=='none'
 note('isolated-ready',monitor=True,network='none')
 timers.extend(activeTimers())
 assert 'quantlab-market-breadth.timer' in timers
 ctl_backup()
 for f,h in live.items():
  if not f.startswith('assets/'):continue
  dest=site/f
  if not dest.exists():shutil.copy2(old/f,dest)
  elif digest(dest)!=h:raise RuntimeError('asset collision '+f)
 for x in (site/'assets').rglob('*'):
  if x.is_dir():x.chmod(0o755)
  elif x.is_file():x.chmod(0o644)
 assert all(digest(site/f)==h for f,h in C['FE4']['items'].items())
 assert idle() and current.resolve()==old
 sc('stop',*timers)
 for _ in range(190):
  if not jobs() and idle():break
  time.sleep(3)
 assert not jobs() and idle()
 dbackup(mkt)
 note('pre-cutover')
 waitcmd('switch',225)
 assert not jobs() and idle() and current.resolve()==old
 assert query(mkt,"select count(*) from market_ingest.daily_revision where source='daoshare' and dataset='suspend_d' and trade_date='2026-01-16' and id=5515 and not withdrawn")=='1'
 assert query(mkt,C['rehearsal'])=='305|13|292|305|242|242|60'
 saved['counts']=usercounts()
 save('before.json',saved)
 down=True
 sc('stop','quantlab@gateway','quantlab-mcp')
 assert idle()
 sc('stop','quantlab@strategy','quantlab@backtest','quantlab@formula','quantlab@market')
 assert idle() and saved['counts']==usercounts()
 note('quiescent')
 for db in dbs:dbackup(db)
 save('backup-sha.json',{k:v for k,v in inventory(backup).items() if k!='events.log'})
 note('backups-ready',manifest=digest(backup/'backup-sha.json'))
 touched=True
 migrate()
 calendar()
 archive()
 processhalt()
 assert saved['counts']==usercounts()
 startup()
 waitcmd('web-live',180)
 assert current.resolve()==old and inventory(old)==live
 link(site)
 websmoke(True)
 note('web-live',identity=ident(site),files=len(inventory(site)),entry=digest(site/'index.html'))
 waitcmd('accept',240)
 checkapps(True)
 assert usercounts()==saved['counts']
 sc('enable','--now',cal+'.timer')
 assert prop(cal+'.timer')=='active' and prop(cal+'.timer','NextElapseUSecRealtime') not in ('','n/a')
 note('timer-ready',next=prop(cal+'.timer','NextElapseUSecRealtime'))
 releaseWorker()
 sc('restart','quantlab@backtest')
 waitup('quantlab@backtest',8092)
 assert envcheck('quantlab@backtest','FORWARD_WORKER_ENABLED')
 time.sleep(5)
 checkapps(True)
 websmoke(True)
 resumetimers()
 activated=True
 note('restored-jobs',counts=usercounts(),services=units)
 waitcmd('complete',600)
 checkapps(True)
 websmoke(True)
 receipt=dict(at=stamp(),tag=tag,heads=C['heads'],artifacts={k:C[k]['hash'] for k in ('BE6','FE4')},web=ident(site),timer=prop(cal+'.timer','NextElapseUSecRealtime'),backup=digest(backup/'backup-sha.json'),checks=['calendar','cross-year-preview','halt-250','index-61','http','web','worker'])
 save('deployed.json',receipt)
 note('deployed',receipt=receipt,digest=digest(backup/'deployed.json'))
 waitcmd('recorded',300)
 note('done')
try:
 dispatch()
except BaseException as err:
 lines=traceback.extract_tb(err.__traceback__)
 msg='suppressed'
 if isinstance(err,(RuntimeError,AssertionError,FileNotFoundError,PermissionError,TimeoutError)) and not re.search('password|token|secret|postgres:|dsn|authorization',str(err),re.I):msg=str(err)[:500]
 try:note('error',kind=type(err).__name__,line=[l.lineno for l in lines],msg=msg)
 except:pass
 if started and not (backup/'deployed.json').exists():
  try:
   rollback()
  except BaseException as e:
   note('recovery-check-required',kind=type(e).__name__,line=[l.lineno for l in traceback.extract_tb(e.__traceback__)])
 sys.exit(1)

