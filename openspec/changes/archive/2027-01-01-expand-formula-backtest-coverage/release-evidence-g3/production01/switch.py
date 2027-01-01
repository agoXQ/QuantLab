import contextlib, datetime, fcntl, hashlib, io, json, os, pathlib, shutil, signal, subprocess, sys, tarfile, tempfile, time
P=pathlib.Path
def check(ok,msg):
 if not ok: raise RuntimeError(msg)
def log(*a): print(datetime.datetime.now().astimezone().isoformat(timespec='seconds'),*a,flush=True)
def run(*args,data=b'',timeout=60):
 r=subprocess.run(args,input=data,stdout=subprocess.PIPE,stderr=subprocess.PIPE,timeout=timeout)
 check(not r.returncode, str(args[0])+" failed rc="+str(r.returncode))
 return r.stdout.decode().strip()
def sha(p):
 h=hashlib.sha256()
 with open(p,'rb') as s:
  for x in iter(lambda:s.read(1048576),b''): h.update(x)
 return h.hexdigest()
def manifest(d):
 h=hashlib.sha256()
 files=sorted(d.rglob('*'),key=lambda p:p.relative_to(d).as_posix().encode())
 for p in files:
  check(not p.is_symlink(),'web symlink')
  if p.is_file():h.update((sha(p)+'  '+str(p.relative_to(d))+'\n').encode())
 return h.hexdigest()
def curl(url):
 return run('curl','-qfsS','--max-time','9',url)
def public():
 for host in ['http://127.0.0.1:8000','http://127.0.0.1','https://quantlab.wang']:
  check(json.loads(curl(host+'/healthz'))['status']=='ok','health')
 r=json.loads(curl('http://127.0.0.1/api/v1/dashboard/metrics'))
 check(r['code']==0 and 'today_backtests' in r['data'],'dashboard')
 for host in ['http://127.0.0.1:8190','https://quantlab.wang']:
  check(json.loads(curl(host+'/.well-known/oauth-authorization-server'))['issuer'].rstrip('/')=='https://quantlab.wang','MCP')
def cat(new):
 for host in ['http://127.0.0.1:8000','https://quantlab.wang']:
  j=json.loads(curl(host+'/api/v1/formulas/functions'))
  items=j['data']['items']
  check(j['code']==0 and len(items)==168,'catalogue')
  if new:
   by={x['name']:x for x in items}
   check(len(by)==168 and all(x['capability_version']=='daily-dependencies-v8' for x in items),'v8')
   check(by['MA']['supports_backtest'] and not by['GNBLOCK']['supports_backtest'] and by['GNBLOCK']['backtest_hint'],'formula flags')
   log('catalogue',host,len(by),sum(x['supports_backtest'] for x in items),'MA on, GNBLOCK deferred')
def sql(db,q):
 return run('docker','exec','-i',pg,'psql','-XAtq','-v','ON_ERROR_STOP=1','-U','quantlab','-d','quantlab_'+db,data=q.encode(),timeout=75)
def read(db,q):
 return sql(db,"BEGIN READ ONLY;SET LOCAL statement_timeout='10s';"+q+";ROLLBACK;")
def idle():
 a=read('backtest',"""select (select count(*) from backtest_job where status not in ('COMPLETED','FAILED','CANCELLED'))+(select count(*) from backtest_dispatch where due is not null or lease_until>now())+(select count(*) from backtest_preflight where expires_at>now() and body is not null and command_id is null)+(select count(*) from pg_locks l join pg_class c on c.oid=l.relation where l.database=(select oid from pg_database where datname=current_database()) and c.relname in ('backtest_report','backtest_order') and l.pid<>pg_backend_pid())""")
 b=read('mcp',"""select (select count(*) from mcp.operations where due is not null or (state='awaiting_confirmation' and expires_at>now()))+(select count(*) from mcp.managed_inflight)""")
 check(read('backtest',"select count(*) from pg_stat_activity where xact_start < now()-interval '60 seconds'")=='0','long transaction')
 check(a==b=='0','busy '+a+' '+b)
def counts():
 return read('backtest','select count(*),sum(total_return),sum(annual_return) from backtest_report;select count(*) from backtest_order;select count(*) from backtest_job')
def schema(new):
 s=read('backtest',"""select count(*) from information_schema.columns where table_schema='public' and table_name='backtest_order' and column_name='settlement';
 select count(*) from information_schema.columns where table_schema='public' and table_name='backtest_report' and column_name in ('total_return','annual_return') and numeric_scale=6 and numeric_precision="""+('30' if new else '10')+""";select count(*) from pg_index i join pg_class c on c.oid=i.indexrelid where i.indisvalid and i.indisready and c.relname in ('backtest_preflight_unclaimed','backtest_receipt_created_job')""")
 check(s==('1' if new else '0')+'\n2\n2','unexpected schema '+s)
 if new:check(read('backtest',"select count(*) from backtest_order where settlement is not null")=='0','old settlement')
def unit(n):return 'quantlab-mcp' if n=='mcp' else 'quantlab@'+n
def ctl(*args):return run('systemctl',*args,timeout=100)
def active(n):return ctl('show',n,'-p','ActiveState','--value')=='active'
def check_ports(n):
 pid=ctl('show',unit(n),'-p','MainPID','--value')
 check(pid!='0' and active(unit(n)),n+' inactive')
 lines=run('ss','-lntp').splitlines()
 for port in ports[n]:
  check(any(x.split()[3].endswith(':'+str(port)) and 'pid='+pid+',' in x for x in lines[1:]),n+' port '+str(port))
 return pid
def ready(n,digest,seconds=45):
 end=time.monotonic()+seconds
 while True:
  try:
   pid=check_ports(n)
   check(os.path.samefile('/proc/'+pid+'/exe',bin/n) and sha(bin/n)==digest,n+' identity')
   log('ready',n,pid,digest)
   return
  except Exception:
   if time.monotonic()>=end:raise
   time.sleep(1)
def send(s):
 import select
 print(s,flush=True)
 check(select.select([sys.stdin],[],[],210)[0],'client timeout')
 check(sys.stdin.buffer.readline().strip()==b'PROCEED','no confirmation')
def put(file,out,mode):
 tmp=out.with_name('.'+out.name+'.'+batch)
 check(not os.path.lexists(tmp),'temp collision')
 with tmp.open('xb') as o:
  with file.open('rb') as i:shutil.copyfileobj(i,o)
  os.fchmod(o.fileno(),mode);o.flush();os.fsync(o.fileno())
 check(sha(tmp)==sha(file),'copy')
 os.replace(tmp,out)
def web(to,expected):
 check(current.is_symlink() and current.resolve()==expected,'web drift')
 tmp=current.parent/('.'+batch)
 tmp.symlink_to(to)
 os.replace(tmp,current)
 check(current.resolve()==to,'web link')
def nginx():
 run('nginx','-t');ctl('reload','nginx');time.sleep(2)
def no_sync():
 a=ctl('list-units','--no-legend','--state=activating,running','quantlab-market*','quantlab-chart*','quantlab-external*')
 check(not a,'collection active')
def receive(file,h):
 sz=int(sys.stdin.buffer.readline())
 check(0<sz<120000000,'size')
 with file.open('xb') as o:
  while sz:
   data=sys.stdin.buffer.read(min(sz,1048576))
   check(data,'transfer interrupted');o.write(data);sz-=len(data)
 check(sha(file)==h,'package hash')
 with tarfile.open(file) as t:
  for member in t:
   check((member.isfile() or member.isdir()) and not member.name.startswith('/') and '..' not in P(member.name).parts,'archive path')
  t.extractall(file.parent)
 log('verified',file.name,h)
def dump(db):
 p=back/(db+'.dump')
 t=time.monotonic()
 with p.open('xb') as out:
  subprocess.run(['docker','exec',pg,'pg_dump','--lock-wait-timeout=3s','-Fc','-Z1','-U','quantlab','-d',db],stdin=subprocess.DEVNULL,stdout=out,stderr=subprocess.DEVNULL,check=True,timeout=240)
  out.flush();os.fsync(out.fileno())
 for opts in [['-l'],['-e','-f','/dev/null']]:
  with p.open('rb') as src:
   subprocess.run(['docker','exec','-i',pg,'pg_restore',*opts],stdin=src,stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL,check=True,timeout=240)
 log(db,'backup verified',p.stat().st_size,sha(p),round(time.monotonic()-t,1))
def pre():
 check(sha(conf)==nghash and current.resolve()==prev and manifest(prev)==oldweb,'web base')
 for n in order:ready(n,old[n],2)
 check(not back.exists() and not nxt.exists() and shutil.disk_usage(base).free>6000000000,'capacity or collision')
 check(active(timer),'timer');no_sync();idle();schema(False);public();cat(False);run('nginx','-t')
 log('baseline, idle, locks, health verified',shutil.disk_usage(base).free)
os.umask(0o077)
check(run('hostname')=='VM-0-11-ubuntu' and run('uname','-m')=='x86_64' and os.getuid()==0,'target')
pg=run('docker','ps','-q','--filter','label=com.docker.compose.project=quantlab-production','--filter','label=com.docker.compose.service=postgresql')
check(pg and '\n' not in pg,'pg')
batch='formula-c2bede82-3a15b44d-01'
base=P('/opt/quantlab');bin=base/'bin';back=base/'backups'/batch
current=P('/var/www/quantlab/current')
prev=current.parent/'releases/stock-quote-4128797-bef2999-03'
nxt=current.parent/'releases'/batch
conf=P('/etc/nginx/conf.d/quantlab.conf')
nghash='17ab4b0f42b75805c7c59c2b75d307f6c3b36ffdf58b44984a759d71c72a55ac'
oldweb='6ce8e9da2b491f81b4ca470b344557971f4a18fbe9d7eed8ce3c42bc20e70c73'
newweb='98302306d9b15d0d0aad9bfc1fd7f34c7d3b545e2c7ad6cde3d3ead81a4c5632'
ports={'market':[8082,8083],'formula':[8081,8098,9091],'backtest':[8092,8093],'mcp':[8190,18100],'gateway':[8000,18081]}
order=list(ports)
old={"backtest":"08ca9fa4e21ff8f158410b0c0410ecb454bb4895a976402b6a9f7ae3b0a3f341","mcp":"093ca87ec426a20e4851efeaa1690c734d52843bd5d6554e39c862757085de6c","formula":"4dbbb56eb89eb622b1757a8b3b97df31d19a39c17b622373702fb60ad3b5b313","gateway":"368a85af7e6a5d85406121559cf4f5a2df3f66a2ca623f5284d8efd609cb3225","market":"a4cac640d7201b4ead58e4eea2ed1e62094a670fcfd6283640b2d6ff7cf0794d"}
new={"backtest":"4f0704c9213ef91c0b3d50c4d1bc9321534ca68cb7521e3da0aaaafe665425b1","formula":"7674f8c2792a6d59360efaaffee1bd8d25af6413d2382867ce57c217c94f7a33","gateway":"a3504c60915f5ed4936bd1574a8d6a79ea78cb219e894b54011532b20f2e36f0","market":"b79593fe41561192a542187f70b2c264a6332a2cc7a844cf64b16f729658e6c8","mcp":"5efe91f3bee732f3b0f162b03700934e4d3147e5316d8c666f538febc8e46bbd"}
timer='quantlab-market-breadth.timer'
locks=[]
for file in ['/run/quantlab-install.lock','/run/quantlab-release.lock','/run/lock/quantlab-formula-release.lock']:
 fd=open(file,'rb');fcntl.flock(fd,fcntl.LOCK_EX|fcntl.LOCK_NB);locks.append(fd)
pre()
for p in [base/'.env',base/'config',P('/etc/systemd/system/quantlab@.service'),P('/etc/systemd/system/quantlab-mcp.service')]:check(p.exists(),str(p))
check(conf.read_text().count('server {')==1,'server count')
log('baseline counts',repr(counts()))
if '--probe' in sys.argv:sys.exit()
send('LOCKED')
pre()
started=time.monotonic()
t0=str(int(time.time()))
def deadline():check(time.monotonic()-started<1200,'rollback reserve')
def service_state():
 return ctl('list-units','--no-legend','--state=running','quantlab@*','quantlab-mcp.service')
def restore_entry():
 global gated
 if gated:
  check(sha(conf) in (gatehash,nghash),'other Nginx change')
  put(back/'quantlab.conf',conf,0o644);nginx();gated=False
def restore_timer():
 if paused:
  ctl('start',timer);check(active(timer),'restart timer')
def restore():
 log('recovery start')
 if current.resolve()==nxt: web(prev,nxt)
 if touched:
  for n in reversed(order):
   if n in touched:
    check(sha(bin/n) in (new[n],old[n]),'foreign switch')
    ctl('stop',unit(n))
    put(back/n,bin/n,0o755)
  for n in order:
   if n in touched:
    ctl('start',unit(n));ready(n,old[n])
 restore_entry();restore_timer()
 public();cat(False)
 check(current.resolve()==prev and manifest(prev)==oldweb,'previous web')
 log('recovered')
touched=set();paused=gated=False
def interrupt(*_):raise RuntimeError('interrupted')
for sig in (signal.SIGHUP,signal.SIGTERM):signal.signal(sig,interrupt)
with tempfile.TemporaryDirectory(prefix=batch+'-',dir='/opt/quantlab') as tmp:
 stage=P(tmp)
 log('temporary',tmp,stage.stat().st_dev,stage.stat().st_ino)
 try:
  receive(stage/'linux.tgz','17f34189330cb5ff6416239b74bfdc0affd1d42b8d0e6c7ae11727b88bf54cbe')
  receive(stage/'web.tgz','177a6b9616369b7fdb9d38a9e2d1a6614aea5a8ad2e231ec52246da6e0f56d27')
  for n in order:check(sha(stage/'bin'/n)==new[n],n)
  sqlpath=stage/'app/backtest/migrations'
  script=(sqlpath/'0007_cash.sql').read_text()+'\n'+(sqlpath/'0008_report_capacity.sql').read_text()
  check(len([x for x in (stage/'dist').rglob('*') if x.is_file()])==114,'web size')
  back.mkdir(mode=0o700)
  for n in order:
   shutil.copy2(bin/n,back/n);check(sha(back/n)==old[n],n+' backup')
  shutil.copy2(conf,back/'quantlab.conf')
  shutil.copytree(base/'config',back/'config',symlinks=True)
  shutil.copy2(base/'.env',back/'.env')
  for unitfile in ['quantlab@.service','quantlab-mcp.service']:
   shutil.copy2('/etc/systemd/system/'+unitfile,back/unitfile)
  for folder in ['/etc/systemd/system/quantlab@.service.d','/etc/systemd/system/quantlab-mcp.service.d']+['/etc/systemd/system/'+unit(k)+'.service.d' for k in order if k!='mcp']:
   if P(folder).is_dir():shutil.copytree(folder,back/P(folder).name,symlinks=True)
  (back/'before').write_text(str(prev)+'\n'+service_state()+'\n'+ctl('list-timers','--all','--no-pager','quantlab-*'))
  shutil.copytree(prev,nxt)
  shutil.copytree(stage/'dist',nxt,dirs_exist_ok=True)
  for path in [nxt,*nxt.rglob('*')]:path.chmod(0o755 if path.is_dir() else 0o644)
  check(manifest(nxt)==newweb,'merge')
  log('web staged',nxt,newweb)
  ng=conf.read_text()
  check(ng.count('server {')==1 and sha(conf)==nghash,'site changed')
  gate=stage/'maintenance'
  gate.write_text(ng.replace('server {','server {\n    if ($request_method !~ "^(GET|HEAD|OPTIONS)$") { return 503; }'))
  gatehash=sha(gate)
  for n in order:ready(n,old[n],2)
  check(current.resolve()==prev and manifest(prev)==oldweb,'preactivation drift')
  idle();no_sync();deadline()
  paused=True;ctl('stop',timer);no_sync()
  gated=True;put(gate,conf,0o644);nginx()
  check(run('curl','-sS','--max-time','5','-o','/dev/null','-w','%{http_code}','-X','POST','http://127.0.0.1/api/v1/formulas/validate')=='503','gate')
  idle()
  for n in ['gateway','mcp','backtest']:
   touched.add(n);ctl('stop',unit(n))
  idle();schema(False)
  before=counts()
  for db in ['quantlab_backtest','quantlab_mcp']:dump(db)
  (back/'sha256').write_text(''.join(sha(x)+'  '+x.name+'\n' for x in sorted(back.iterdir()) if x.is_file()))
  run('sync','-f',str(back))
  check(shutil.disk_usage(base).free>3500000000,'disk')
  log('backup complete',back)
  idle();no_sync();deadline()
  mig=time.monotonic()
  sql('backtest',"begin;set local lock_timeout='3s';set local statement_timeout='30s';\n"+script+"\ncommit;")
  schema(True);check(before==counts(),'old rows')
  log('migrations 0007 0008 committed; old report metrics and counts intact',repr(before),time.monotonic()-mig)
  for n in order:
   deadline();check(sha(bin/n)==old[n],'service drift')
   touched.add(n)
   put(stage/'bin'/n,bin/n,0o755)
   ctl('restart',unit(n));ready(n,new[n])
  schema(True);check(before==counts(),'bootstrap')
  public();cat(True);idle();deadline()
  web(nxt,prev)
  check(run('curl','-qfsS','--max-time','10','-o',str(stage/'index.probe'),'https://quantlab.wang/')=='' and sha(stage/'index.probe')==sha(nxt/'index.html'),'live index')
  log('web active')
  send('BROWSER')
  deadline();public();cat(True);idle()
  for n in order:
   ready(n,new[n],2)
   check(ctl('show',unit(n),'-p','NRestarts','--value')=='0','restarts '+n)
   errors=run('journalctl','-u',unit(n),'--since','@'+t0,'--no-pager','-p','err','-o','cat','-q')
   check(not errors,'journal errors '+n)
  check(manifest(nxt)==newweb,'web drift')
  restore_entry();restore_timer()
  public();cat(True)
  check(active(timer) and sha(conf)==nghash,'entry or timer')
  log('COMMITTED',batch,'timer restored',active(timer),'nginx restored',sha(conf)==nghash,'free',shutil.disk_usage(base).free)
 except BaseException:
  signal.signal(signal.SIGHUP,signal.SIG_IGN)
  restore()
  raise
log('temporary removed',not stage.exists(),shutil.disk_usage(base).free)

