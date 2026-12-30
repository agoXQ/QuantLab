import os,sys,stat,socket,datetime,shutil,fcntl,subprocess,json,time,base64,tarfile,hashlib,signal,collections,re,traceback
from pathlib import Path as P
from zoneinfo import ZoneInfo
from http.client import HTTPConnection
C={"base":"246c95518a66d9568f3b8a589d6cc3a20efabb9e","commit":"d7c0a1dd87a2839f6e50d3b40f1e49118a73f267","batch":"personal-formulas-d7c0a1dd-02","sha":"0fd08e1bdf43fcd91348e26acc792eff6ffa51a67d3a49a60211e193a076a586","sets":{"live":[1541,"8cc0590083a7b8b382307ca6b36cee8bcc3221a6a6b06e1a67118b6d5165baef","4034da7bafacca61699d70760a10d8daaad85db3a0bc71949ed2b0149b406909"],"candidate":[117,"aa6e28770f5a13a00251d273aac34c3f0b9a7ff814963e054a448ee2b0ba0033","9532f1d0b89d67e334b0857e93f44beecedcc54cf8f5b8b24884dd1b78a423ab"],"published":[1603,"67bd5eee8b1816b8b8ff1f9839a01849bfa1adfc2a3d69c7434ec4617ba37a37","9532f1d0b89d67e334b0857e93f44beecedcc54cf8f5b8b24884dd1b78a423ab"],"rollback":[1603,"777d7bf2fae6884c039a15943f2ad9240f3b12849a5e3d2f0fee5a2f9613e0e8","4034da7bafacca61699d70760a10d8daaad85db3a0bc71949ed2b0149b406909"]},"files":{"QuantLab_logo.jpg":"8ebcf2aad0bed918feeb5bab5cf8dc8c2b08bf1dec60634abbc1be18270938a8","assets/FormulaScreener-CUlzkMC-.js":"333d82894f80751b824f0817eef9bd78ea4ef4a35c5d0d4bc7ed57f9ad39fd88","assets/FormulaScreener-cS2yrLoC.js":"7f1747cd2379ed2898874709ff1d76f265f67c43d13412f082eaebc8290ff913","assets/StrategyList-BqGZp9Nz.js":"10d7b988978137f0bf83d3d22abbf9398258ad16815676a3e1cfdb20f0ee4e2a","assets/StrategyList-CyY4MPCx.js":"480be90776eead2f868b729c46b3e5766587df04b1e6075f91d990664c334c6e","assets/antd-DQB0YuUS.js":"b30bd78e8947d9f516c2af1b0dae69db21f5576cdd289e67c7e4ee73f7ec516e","assets/codemirror-D4ETpFPT.js":"0099a6b93e86832af63cec85846bf06700646329c6ae9b2a231413b0bb0119ce","assets/index-BWS4C8t3.js":"4dc5ac3812c37701118532791fb6b40b0c6391e990e5425ed24f4e28bb71e794","assets/index-BvnPNO_Q.js":"d18336ba48454aec730d8f2445257a70b47c13e6dc6ee61d255650c98b96ff7b","assets/index-CdDqX4ip.css":"59816196e4d3bfe21b6687380bc31eac2aa7ddafd291b2210d90649a24fd9d20"},"receipt":"4760ace11d23c745011a6b4a67b3aa8e6120750e7c778a3972cc098dd7d8b47b","site":"17ab4b0f42b75805c7c59c2b75d307f6c3b36ffdf58b44984a759d71c72a55ac","release":"868f119635fff5305232c5a876d05a14c06f95d829420a37de35358e3fbbf0c6"}
B=C['batch'];root=P('/var/www/quantlab');link=root/'current';rel=root/'releases'
old=rel/'web-feedback-246c9551-01'
new=rel/B;back=rel/(B+'-back')
opt=P('/opt/quantlab');backups=opt/'backups';backup=backups/B;stage=opt/('.stage-'+B);package=stage/'quantlab-fe-d7c0a1dd.tar.gz'
prior=backups/'web-feedback-246c9551-01'/'deployed.json';conf=P('/etc/nginx/conf.d/quantlab.conf')
tmp=root/('.link-'+B);locks=['/run/quantlab-install.lock','/run/quantlab-release.lock','/run/lock/quantlab-formula-release.lock']
fds={};owned={};snapshot=backup/'web'
def now():return datetime.datetime.now(ZoneInfo('Asia/Shanghai'))
def event(kind,**kw):print(json.dumps(dict(event=kind,at=now().isoformat(),**kw),ensure_ascii=True),flush=True)
def run(*args):return subprocess.run(args,check=True,capture_output=True,timeout=12,text=True).stdout.strip()
def sha(d):return hashlib.sha256(d).hexdigest()
def digest(p):return sha(p.read_bytes())
def identity(p):
 s=p.lstat();return [s.st_dev,s.st_ino]
def disk():return [shutil.disk_usage(p).free for p in (root,opt)]
def record(p):
 assert p.resolve(strict=True)==p
 owned[str(p)]=identity(p)
def known(p):
 assert p.resolve(strict=True)==p and identity(p)==owned[str(p)],p
def active():
 return run('systemctl','list-units','--plain','--no-pager','--no-legend','--state=active,activating,deactivating','--type=service','quantlab-*').splitlines()
def jobs():
 sql="""BEGIN READ ONLY; SET LOCAL statement_timeout='4s';
 select (select count(*) from backtest_job where status in ('RUNNING','QUEUED') or (status='CREATED' and (created_at>now()-interval '5 minutes' or started_at is not null or exists (select 1 from backtest_dispatch d where d.job_id=backtest_job.id)))),
 (select count(*) from backtest_dispatch where due is not null or lease_until>now()),
 (select coalesce(sum(active),-1) from backtest_worker_health where seen>now()-interval '45 seconds'),
 (select count(*) from pg_stat_activity where pid<>pg_backend_pid() and backend_type='client backend' and datname in ('quantlab_market_data','quantlab_backtest') and (state='active' or xact_start is not null)),
 (select count(*) from pg_stat_activity where pid<>pg_backend_pid() and xact_start<now()-interval '60 seconds'),
 (select count(*) from pg_locks where not granted);
 COMMIT;"""
 row=run('docker','exec','quantlab-production-postgresql-1','psql','-XqAt','-v','ON_ERROR_STOP=1','-U','quantlab','-d','quantlab_backtest','-c',sql)
 return list(map(int,row.split('|')))
def alerts():
 a=json.loads(run('docker','exec','quantlab-logging-prometheus-1','wget','-qO-','http://localhost:9090/api/v1/alerts'))
 assert a['status']=='success'
 return sorted(x['labels'].get('alertname')+'@'+x['state'] for x in a['data']['alerts'])
def services():
 assert run('systemctl','is-active','nginx','quantlab@backtest','quantlab@gateway','quantlab-mcp').splitlines()==['active']*4
 assert len(run('systemctl','list-units','--no-legend','--plain','--state=active','--type=service','quantlab@*').splitlines())==12
 return run('systemctl','show','-p','MainPID,NRestarts','quantlab@gateway','nginx')
def window():
 t=now()
 assert t.hour>=19 or t.hour<7, 'outside overnight hours'
 exempt=['quantlab-market-breadth.service','quantlab-backtests.service','quantlab-observability-snapshot.service','quantlab-alert-freshness.service','quantlab-mcp.service']
 concurrent=[ln.split()[0] for ln in active() if ln.split()[0] not in exempt]
 queued=[ln.split()[1] for ln in run('systemctl','list-jobs','--plain','--no-pager','--no-legend').splitlines() if 'quantlab' in ln and ln.split()[1] not in exempt]
 timers={}
 for row in run('systemctl','list-units','--no-legend','--plain','--state=active','--type=timer','quantlab-*').splitlines():
  unit=row.split()[0]
  if unit.replace('.timer','.service') in exempt:continue
  ts=run('systemctl','show','-p','NextElapseUSecRealtime','--value',unit)
  if ts not in ('','n/a'):timers[unit]=int(run('date','-d',ts,'+%s'))-int(time.time())
  else:timers[unit]=0
 assert len(timers)>=9
 j=jobs()
 for _ in range(4):
  if j[3]==0:break
  time.sleep(0.7);j=jobs()
 a=alerts();srv=services()
 busy=sorted(set(concurrent+queued+[ln.split()[0] for ln in active() if ln.split()[0]=='quantlab-market-breadth.service']))
 until=min(timers.values())
 return dict(free=not busy and until>=1800 and j==[0]*6 and not a,busy=busy,next=min(timers,key=timers.get),seconds=until,db=j,alerts=a,services=srv)
def await_idle(check, monotonic, sleep, report):
    deadline = monotonic() + 60
    while True:
        w = check()
        remaining = deadline - monotonic()
        if w['free'] and remaining >= 0:
            return w
        j = w['db']
        activity_only = (len(j) == 6 and j[3] > 0 and j[:3]+j[4:] == [0]*5 and
                         not w['busy'] and not w['alerts'] and w['seconds'] >= 1800)
        if remaining <= 0 or not activity_only:
            raise RuntimeError(w)
        report(w)
        sleep(min(3, remaining))


waits=[]
def idle():
 return await_idle(window,time.monotonic,time.sleep,lambda w:waits.append(dict(at=now().isoformat(),db=w['db'])))
def manifest(path):
 assert path.is_dir() and path.resolve(strict=True)==path
 out={}
 for p in path.rglob('*'):
  s=p.lstat()
  assert not p.is_symlink() and (p.is_dir() or p.is_file()) and s.st_uid==0 and s.st_gid==0
  assert stat.S_IMODE(s.st_mode)==(0o755 if p.is_dir() else 0o644),p
  if p.is_file():
   n=p.relative_to(path).as_posix()
   assert '\n' not in n and '\r' not in n
   out[n]=digest(p)
 return out
def listing(m):return ''.join(m[n]+'  '+n+'\n' for n in sorted(m)).encode()
def verify(p,version):
 m=manifest(p)
 assert [len(m),sha(listing(m)),m['index.html']]==C['sets'][version],version
 return m
def guard(path):
 assert socket.gethostname()=='VM-0-11-ubuntu'
 assert link.is_symlink() and os.readlink(link)==str(path) and link.resolve(strict=True)==path
 if path==old:assert identity(link)==[64514,674250]
 assert identity(old)==[64514,2524947] and old.resolve(strict=True)==old
 assert all(f.resolve(strict=True)==f for f in [opt,backups,root,rel,prior,conf])
 assert digest(prior)==C['receipt'] and json.loads(prior.read_bytes())['commit']==C['base']
 assert digest(conf)==C['site']
 if path!=old:known(path)
 for k,fd in fds.items():
  s=os.fstat(fd);assert [s.st_dev,s.st_ino]==identity(P(k));fcntl.flock(fd,fcntl.LOCK_EX|fcntl.LOCK_NB)
def origin(v,full):
 data={};live=v in ('live','rollback')
 items={'/':C['sets'][v][2],'/healthz':None,'/api/v1/dashboard/metrics':None,'/api/v1/forward/seasons':None}
 if full:
  for name,h in C['files'].items():
   if v=='live' and any(x in name for x in ['BqGZp9Nz','BWS4C8t3','CUlzkMC-']):continue
   items['/'+name]=h
 for path,h in items.items():
  conn=HTTPConnection('127.0.0.1',80,timeout=10);start=time.monotonic()
  try:
   conn.request('GET',path,headers={'Host':'quantlab.wang'})
   res=conn.getresponse();buf=res.read();typ=res.getheader('Content-Type','').split(';')[0]
   assert res.status==200,(path,res.status)
   if h:
    assert sha(buf)==h,path
    assert ('javascript' if path.endswith('.js') else 'text/css' if path.endswith('.css') else 'image/jpeg' if path.endswith('.jpg') else 'text/html') in typ,typ
   else:
    a=json.loads(buf);assert typ=='application/json'
    if path=='/healthz':assert a['status']=='ok'
    else:
     assert a['code']==0
     if 'dashboard' in path:assert 'today_backtests' in a['data']
   data[path]=round(1000*(time.monotonic()-start))
  finally:conn.close()
 conn=HTTPConnection('127.0.0.1',8000,timeout=5);conn.request('GET','/healthz');res=conn.getresponse()
 assert res.status==200 and json.loads(res.read())['status']=='ok'
 conn.close()
 return data
access=P('/var/log/nginx/access.log');errlog=P('/var/log/nginx/error.log')
def counters(start):
 rows=collections.Counter(requests=0,assets404=0,server5xx=0,critical5xx=0,nginxErrors=0)
 for f,idx in [(access,0),(errlog,1)]:
  with f.open('rb') as fp:
   if start:fp.seek(start[idx])
   for line in fp:
    if idx:
     if any(x in line for x in [b'[error]',b'[crit]',b'[emerg]']):rows['nginxErrors']+=1
    else:
     m=re.search(rb'"[A-Z]+ ([^ ]+) HTTP/[^"]+" (\d{3}) ',line)
     if not m:continue
     url=m[1].split(b'?')[0];code=int(m[2]);rows['requests']+=1
     if code==404 and url.startswith((b'/assets/',b'/QuantLab_logo.jpg')):rows['assets404']+=1
     if code>=500:
      rows['server5xx']+=1
      if url==b'/' or url.startswith((b'/assets/',b'/api/v1/',b'/healthz',b'/rankings',b'/strategies',b'/markets',b'/formulas',b'/trainings',b'/backtests')):rows['critical5xx']+=1
 return dict(rows)
def initial():
 guard(old);run('nginx','-t')
 assert min(disk())>2*1024**3
 for p in [backup,new,back,stage,tmp]:assert not os.path.lexists(p),p
 m=verify(old,'live')
 return dict(host=socket.gethostname(),free=disk(),previous=str(old),identity=identity(old),link=identity(link),receipt=digest(prior),site=digest(conf),live=sha(listing(m)),origin=origin('live',True))
def recent():
 # Keep only counts. Bound the baseline to the previous fifteen minutes.
 cutoff=now().timestamp()-900;pos=[]
 for f,fmt,k in [(access,'%d/%b/%Y:%H:%M:%S %z',0),(errlog,'%Y/%m/%d %H:%M:%S',1)]:
  with f.open('rb') as fp:
   while True:
    mark=fp.tell();raw=fp.readline()
    if not raw:break
    try:
     v=raw[:19] if k else raw.split(b'[',1)[1].split(b']',1)[0]
     if datetime.datetime.strptime(v.decode(),fmt).timestamp()>=cutoff:break
    except (ValueError,IndexError,UnicodeDecodeError):continue
   pos.append(mark)
 return counters(pos)
def acquire():
 assert not fds
 for key in locks:
  fd=os.open(key,os.O_RDONLY|os.O_NOFOLLOW)
  st=os.fstat(fd);assert stat.S_ISREG(st.st_mode) and st.st_uid==0
  fcntl.flock(fd,fcntl.LOCK_EX|fcntl.LOCK_NB)
  fds[key]=fd
def checked(path):
 assert len(fds)==3
 guard(path)
 if path==old:assert identity(link)==initiallink
def put(name,payload):
 known(backup)
 with (backup/name).open('xb') as fp:
  fp.write(payload);fp.flush();os.fsync(fp.fileno())
 assert (backup/name).read_bytes()==payload
def save(name,obj):put(name,(json.dumps(obj,sort_keys=True)+'\n').encode())
def takebackup():
 checked(old);w=idle();info=initial();checked(old)
 backup.mkdir(0o700);record(backup)
 shutil.copytree(old,snapshot,symlinks=True);record(snapshot)
 m=verify(snapshot,'live');assert m==verify(old,'live')
 assert all((old/n).stat().st_ino!=(snapshot/n).stat().st_ino for n in m)
 put('web.sha256',listing(m));put('previous.json',prior.read_bytes())
 put('quantlab.conf',conf.read_bytes());assert digest(backup/'quantlab.conf')==C['site']
 put('index.html',m and (old/'index.html').read_bytes())
 save('baseline.json',dict(info=info,batch=B,rawLink=os.readlink(link),permissions={'owner':'root:root','directories':'0755','files':'0644'},window=w))
 assert digest(backup/'previous.json')==C['receipt']
 stage.mkdir(0o700);record(stage)
 return dict(window=w,objects=owned,mode=oct(backup.stat().st_mode&511),files=len(m),digest=sha(listing(m)),readback=True)
def extract():
 known(package);assert digest(package)==C['sha'] and package.stat().st_size==1386944
 new.mkdir(0o755);record(new)
 with tarfile.open(package,'r:gz') as tar:
  paths=set();size=0
  for x in tar:
   assert (x.isdir() or x.isreg()) and not x.issparse()
   if x.name=='.' and x.isdir():
    assert '.' not in paths;paths.add('.');continue
   n=x.name.removeprefix('./')
   assert n and n not in paths and not n.startswith('/') and '\\' not in n and not set(n.split('/'))&{'','.','..'},n
   paths.add(n)
   dest=new/n;assert dest.resolve().is_relative_to(new)
   if x.isdir():dest.mkdir(0o755);continue
   size+=x.size;assert size<=25000000 and len(paths)<180
   with tar.extractfile(x) as src,dest.open('xb') as dst:shutil.copyfileobj(src,dst)
   dest.chmod(0o644)
 return verify(new,'candidate')
def append_assets(a,b,ma,mb):
 diff=set(ma)-set(mb)
 for n in diff:
  assert n.startswith('assets/')
  p=b/n;p.parent.mkdir(parents=True,exist_ok=True)
  assert not os.path.lexists(p)
  shutil.copy2(a/n,p)
 return len(diff)
def prepare(data):
 checked(old);known(stage)
 assert len(data)==1386944 and sha(data)==C['sha']
 with package.open('xb') as fp:
  fp.write(data);fp.flush();os.fsync(fp.fileno())
 record(package)
 a=verify(snapshot,'live');b=extract()
 assert {n for n in set(a)&set(b) if a[n]!=b[n]}=={'index.html'}
 shutil.copytree(snapshot,back,symlinks=True);record(back)
 n1=append_assets(snapshot,new,a,b);n2=append_assets(new,back,b,a)
 assert (n1,n2)==(1486,62)
 for p,v in [(new,'published'),(back,'rollback')]:
  m=verify(p,v);put(v+'.sha256',listing(m))
 save('objects.json',owned);checked(old)
 return dict(archive=digest(package),objects=owned,verified=C['sets'],copies=[n1,n2])
def restorecheck():
 for p in (backup,snapshot,back):known(p)
 v=verify(snapshot,'live')
 assert digest(backup/'previous.json')==C['receipt'] and digest(backup/'web.sha256')==C['sets']['live'][1]
 assert verify(old,'live')==v and verify(back,'rollback')['index.html']==v['index.html']
def switch(src,dst):
 checked(src);known(dst)
 assert not os.path.lexists(tmp)
 tmp.symlink_to(dst)
 assert tmp.resolve(strict=True)==dst
 checked(src)
 run('mv','-Tf','--',str(tmp),str(link))
 checked(dst)
def finalcheck():
 w=idle();info=initial_again();restorecheck()
 known(package);assert digest(package)==C['sha'];verify(new,'published')
 assert services()==srv and not alerts()
 checked(old)
 return dict(window=w,baseline=info)
def initial_again():
 checked(old);run('nginx','-t')
 return dict(previous=str(old),link=identity(link),manifest=sha(listing(verify(old,'live'))),receipt=digest(prior),config=digest(conf),origin=origin('live',True))
def inspect(v,full):
 p={'live':old,'published':new,'rollback':back}[v]
 checked(p)
 if full:verify(p,v)
 src=origin(v,full);a=alerts();counts=counters(offsets)
 okay=not a and not counts['assets404'] and not counts['critical5xx'] and not counts['nginxErrors'] and counts['server5xx']<3 and services()==srv
 checked(p)
 return dict(version=v,ok=okay,path=str(p),origin=src,alerts=a,counts=counts,full=full)
def referenced():
 # Owned files only. No deletion if there are references.
 if os.path.ismount(stage) or os.path.ismount(package):return True
 token=str(stage)
 if token in P('/proc/self/mountinfo').read_text():return True
 for proc in P('/proc').glob('[0-9]*'):
  if proc.name==str(os.getpid()):continue
  try:
   if token.encode() in (proc/'cmdline').read_bytes():return True
   for f in [proc/'cwd',proc/'root',proc/'exe',*(proc/'fd').iterdir()]:
    try:
     if os.readlink(f).startswith(token):return True
    except FileNotFoundError:pass
  except FileNotFoundError:pass
 ids=run('docker','ps','-aq').splitlines()
 if ids and token in run('docker','inspect','--format','{{json .Mounts}}',*ids):return True
 for folder in [root,rel,opt,P('/etc/systemd/system'),P('/etc/nginx')]:
  for f in folder.iterdir():
   if f.is_symlink() and str(f.resolve()).startswith(token):return True
 return False
def cleanup():
 checked(new);known(stage);known(package)
 assert stage.parent==opt and package.parent==stage and list(stage.iterdir())==[package]
 assert package.stat().st_nlink==1 and digest(package)==C['sha']
 assert not referenced()
 checked(new);known(stage);known(package)
 package.unlink();stage.rmdir()
 assert not os.path.lexists(stage) and not os.path.lexists(tmp)
def recv(secs=220):
 signal.alarm(secs)
 try:
  s=sys.stdin.buffer.readline(2000000)
  if not s or not s.endswith(b'\n'):raise EOFError('control line')
  return s[:-1]
 finally:signal.alarm(0)
def timeout(*args):raise TimeoutError('control timeout')
def result(v,full=True):
 r=inspect(v,full);assert r['ok'],r
 return r
def rollback(reason):
 global offsets
 # Protocol interrupted or failed. Recheck the existing locks and ownership before any action.
 for k,fd in fds.items():fcntl.flock(fd,fcntl.LOCK_EX|fcntl.LOCK_NB)
 p=link.resolve(strict=True);checked(p)
 try:log=counters(offsets)
 except Exception as exc:log={'unavailable':type(exc).__name__}
 if p==new:
  assert identity(link)==newlink or newlink is None
  restorecheck()
  switch(new,back);p=back
 assert p in (old,back)
 version='live' if p==old else 'rollback'
 try:
  offsets=[access.stat().st_size,errlog.stat().st_size]
  r=inspect(version,True)
 except Exception as e:r=dict(ok=False,version=version,path=str(p),error=type(e).__name__)
 r['beforeRecovery']=log
 if str(backup) in owned:save('recovery.json',dict(when=now().isoformat(),reason=reason,log=log,result=r))
 return r
def main():
 global initiallink,srv,offsets,newlink
 signal.signal(signal.SIGALRM,timeout);signal.signal(signal.SIGHUP,timeout)
 os.umask(0o022)
 assert __debug__
 idle();acquire();initiallink=identity(link);srv=services();newlink=None
 offsets=[access.stat().st_size,errlog.stat().st_size]
 checked(old)
 baseline=recent()
 assert not baseline['assets404'] and not baseline['critical5xx'] and not baseline['nginxErrors'],baseline
 event('READY',locks=locks,baseline=baseline,info=initial(),window=idle())
 approved=False;started=False
 try:
  assert recv()==b'BACKUP'
  started=True;event('BACKUP',**takebackup())
  data=recv()
  assert data.startswith(b'UPLOAD ')
  event('STAGED',**prepare(base64.b64decode(data[7:],validate=True)))
  assert recv()==b'SWITCH'
  checks=finalcheck()
  assert result('live')['ok']
  switch(old,new);newlink=identity(link);start=time.monotonic();at=now().isoformat()
  event('SWITCHED',waits=waits,link=newlink,when=at,checks=checks,initial=result('published'))
  seen=set()
  while True:
   cmd=recv()
   if cmd==b'ROLLBACK':raise ValueError('client requested rollback')
   elapsed=time.monotonic()-start
   if cmd==b'COMMIT':
    assert elapsed>=900 and seen=={0,5,15}
    checked(new);restorecheck()
    done=result('published');run('nginx','-t')
    receipt=dict(batch=B,releaseId=C['release'],targetId='prod/quantlab.wang/web',datetime=now().isoformat(),switched=at,seconds=round(elapsed),web=str(new),prior=str(old),rollback=str(back),backups=str(backup),commit=C['commit'],base=C['base'],artifact=C['sha'],manifest=C['sets']['published'][1],manifests=C['sets'],host=socket.gethostname(),nginx=C['site'],verification='passed',observations=sorted(seen),objects=owned,final=done)
    save('deployed.json',receipt)
    approved=True
    before=disk();status='removed'
    try:cleanup()
    except Exception as e:status='retained/check '+type(e).__name__
    event('SUCCESS',receipt=receipt,receiptSHA=digest(backup/'deployed.json'),cleanup=status,freeBefore=before,freeAfter=disk(),absent=not os.path.lexists(stage),post=inspect('published',True))
    break
   assert cmd in (b'POLL',b'AT0',b'AT5',b'AT15')
   if cmd!=b'POLL':
    minute=int(cmd[2:]);assert elapsed>=minute*60
    seen.add(minute)
   event('CHECK',phase=cmd.decode(),elapsed=round(elapsed,1),**result('published',cmd!=b'POLL'))
 except BaseException as e:
  reason=type(e).__name__+' '+str(e)[:390]
  if not approved and started:
   res=rollback(reason)
   event('RECOVERED',reason=reason,**res)
   try:
    assert recv(480)==b'RECHECK'
    event('CLOSED',**inspect(res['version'],True))
   except EOFError:pass
  else:event('INTERRUPTED',reason=reason,approved=approved)
  raise
if __name__=='__main__':main()
