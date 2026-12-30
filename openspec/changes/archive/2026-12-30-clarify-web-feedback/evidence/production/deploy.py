import base64,hashlib,json,os,shlex,subprocess,sys,time,select,traceback,concurrent.futures
from pathlib import Path as P
from zoneinfo import ZoneInfo
from datetime import datetime
D=P(__file__).resolve().parent
BE=P('/Users/agoxq/Documents/Project/QuantLab');FE=P('/Users/agoxq/.codex/worktrees/ql-feedback-1230/QuantLab-FE');DIST=P('/private/tmp/ql-fb-retest-nhCYZZtv/final/QuantLab-FE-clarify-web-feedback-246c95518a-build6')
S=BE/'openspec/changes/clarify-web-feedback';SPEC='clarify-web-feedback'
C=json.loads((D/'config.json').read_text())
SSH=shlex.split('ssh -T -p 22 -o BatchMode=yes -o StrictHostKeyChecking=yes -o UpdateHostKeys=no -o ForwardAgent=no -o ClearAllForwardings=yes -o ConnectTimeout=10 -o ConnectionAttempts=1 -o ServerAliveInterval=15 -o ServerAliveCountMax=6 root@43.139.151.228')
URL='https://quantlab.wang'
ENV={**os.environ,"BASE_URL":URL,"QUANTLAB_URL":URL,"QUANTLAB_SERVER":SSH[-1],"QUANTLAB_SSH_PORT":"22","TZ":"Asia/Shanghai"}
ENV.pop('BASELINE',None)
ARG=BE/'scripts/devflow.py'
B='0add5fac1b8d53e079023f3e52d281ad8282930b'
TAR=DIST/'quantlab-fe-246c9551.tar.gz'
def sha(b):return hashlib.sha256(b).hexdigest()
def stamp():return datetime.now(ZoneInfo('Asia/Shanghai')).isoformat(timespec='seconds')
def log(what,**data):
 row={'local':stamp(),'action':what,**data}
 with (D/'run.jsonl').open('a') as fp:fp.write(json.dumps(row,ensure_ascii=False)+'\n')
 print(row['local'][11:19],what,str(data)[:150],flush=True)
def run(cwd,cmd,timeout=65,env=ENV):
 p=subprocess.run(cmd,cwd=cwd,env=env,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,timeout=timeout)
 if p.returncode:raise RuntimeError((str(cmd)[:80],p.returncode,p.stdout.decode(errors='replace')[-600:]))
 return p.stdout.decode()
def gate(label):
 assert __debug__ and sha(TAR.read_bytes())==C['sha'] and TAR.stat().st_size==1385134
 assert sha((S/'release.md').read_bytes())==sha((S/'release-v2.md').read_bytes())=='18efb03a08a5bf3c7f8bb629c6424af10043abe4588581f01f7961c64dfb6b67'
 assert sha((S/'test-report.md').read_bytes())=='917da2529ca05e2f868a17ace91bc2c34277ae4217e4bd53af2bd7348ce8a9c6'
 assert not run(FE,['git','status','--porcelain']) and run(FE,['git','rev-parse','HEAD']).strip()==C['commit']
 out={}
 for name,repo,head,base in [('QuantLab',BE,B,B),('QuantLab-FE',FE,C['commit'],C['base'])]:
  before=run(repo,['git','rev-parse','origin/dev']).strip()
  assert before==base
  line=run(repo,['sh','.devflow/skills/deploy/scripts/check-baseline.sh',head,base],timeout=30)
  assert ('old='+base+' dev='+base+' candidate='+head+' reviewed='+base) in line
  out[name]=line.strip().splitlines()[-1]
 run(BE,['openspec','validate',SPEC,'--strict'])
 for action in ['prepare-release','production']:
  data=json.loads(run(FE,['python3',str(ARG),'check','--root',str(FE),'--change',SPEC,'--change-root',str(BE),'--action',action,'--observed-base',C['base'],'--json']))
  assert data['allowed'] and not data['missing']
  out[action]=data['scopes'][action]
 assert out['production']==C['scope']
 log('gates '+label,**out)
def web(v,full=True):
 expected={'/':C['sets'][v][2],'/healthz':None,'/api/v1/dashboard/metrics':None,'/api/v1/forward/seasons':None}
 if full:
  for k,h in C['files'].items():
   if v=='live' and ('BvnPNO_Q' in k or 'CyY4MPCx' in k):continue
   expected['/'+k]=h
 def fetch(k):
  buf=subprocess.check_output(['curl','-fsS','--compressed','--connect-timeout','6','--max-time','16','-w','\n%{http_code}|%{ssl_verify_result}|%{time_total}|%{content_type}',URL+k])
  raw,meta=buf.rsplit(b'\n',1);status,tls,interval,mime=meta.decode().split('|')
  assert status=='200' and tls=='0'
  if expected[k]:
   assert sha(raw)==expected[k],k
   typ='javascript' if k.endswith('.js') else 'text/css' if k.endswith('.css') else 'image/jpeg' if k.endswith('.jpg') else 'text/html'
   assert typ in mime,k
  else:
   assert 'application/json' in mime
   data=json.loads(raw)
   if k=='/healthz':assert data['status']=='ok'
   else:
    assert data['code']==0
    if 'dashboard' in k:assert 'today_backtests' in data['data']
  return [round(float(interval)*1000),mime.split(';')[0],expected[k] or ('ok' if k=='/healthz' else 0)]
 with concurrent.futures.ThreadPoolExecutor(4) as pool:
  rows=dict(zip(expected,pool.map(fetch,expected)))
 log('HTTPS '+v,results=rows)
def smoke(label,baseline=False):
 env={**ENV,'BASELINE':'1' if baseline else '0'}
 cases={'routes':['bash','deploy/verify-web.sh'],'guest':['node',str(D/'guest.mjs')],'real':['node',str(D/'real.mjs')]}
 def task(k):
  with (D/(label+'-'+k+'.txt')).open('x') as fp:
   return subprocess.Popen(cases[k],cwd=DIST,env=env,stdout=fp,stderr=subprocess.STDOUT)
 for k in cases:
  p=task(k)
  try:
   limit=time.monotonic()+(160 if k=='guest' else 55)
   while p.poll() is None:
    try:p.wait(timeout=24)
    except subprocess.TimeoutExpired:
     assert time.monotonic()<limit,'browser timeout'
     if not baseline:
      expect('CHECK','POLL')
      web('published',False)
   log('browser '+label,case=k,exit=p.returncode)
   assert p.returncode==0,k
  finally:
   if p.poll()==None:p.terminate()
def send(p,s):
 p.stdin.write((s.encode() if type(s)==str else s)+b'\n');p.stdin.flush()
def read(p,t=90):
 assert select.select([p.stdout],[],[],t)[0],'protocol timeout'
 line=p.stdout.readline()
 if not line: raise EOFError('process closed')
 return json.loads(line)
def tab(s):
 send(tabs,s);a=read(tabs);log('tab '+s,**a)
 assert a['ok'],a
def starttabs():
 return subprocess.Popen(['node',str(D/'tabs.mjs')],cwd=DIST,env=ENV,stdin=subprocess.PIPE,stdout=subprocess.PIPE)
def finish(p):
 if p and p.poll()==None:
  p.stdin.close()
  try:p.wait(timeout=15)
  except subprocess.TimeoutExpired:pass
def record(a):
 log('server',**a)
 return a
def expect(name,cmd=None):
 global last
 if cmd is not None:send(remote,cmd)
 a=read(remote,105);last=a
 record(a)
 assert a['event']==name,(name,a['event'],a.get('reason'))
 return a
def online():
 global remote,tabs,last
 assert not (D/'started').exists()
 gate('before locks')
 web('live')
 tabs=starttabs();remote=None;last={};started=False;newtab=False;committed=False
 try:
  tab('open live')
  script=(D/'remote.py').read_text()
  remote=subprocess.Popen(SSH+['python3 -B -u -c '+shlex.quote(script)],stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=(D/'server-stderr.txt').open('a'))
  ready=expect('READY')
  gate('held before backup')
  (D/'started').touch(exist_ok=False)
  started=True;expect('BACKUP','BACKUP')
  payload=TAR.read_bytes();assert sha(payload)==C['sha']
  expect('STAGED',b'UPLOAD '+base64.b64encode(payload))
  gate('held before switch')
  web('live',False)
  sw=expect('SWITCHED','SWITCH');start=time.monotonic()
  tab('open published');newtab=True
  web('published')
  tab('jump live published')
  # Keep the first new tab available for the reverse check.
  with subprocess.Popen(['node',str(D/'tabs.mjs')],stdin=subprocess.PIPE,stdout=subprocess.PIPE,cwd=DIST,env=ENV) as fresh:
   for cmd in ['open published','jump published published']:
    send(fresh,cmd);r=read(fresh);log('fresh '+cmd,**r);assert r['ok'],r
   send(fresh,'end')
  for minute in (0,5,15):
   target=start+minute*60
   while target-time.monotonic()>30:
    time.sleep(29);expect('CHECK','POLL');web('published',False)
   if target>time.monotonic():time.sleep(target-time.monotonic())
   expect('CHECK','AT'+str(minute));web('published');smoke('at'+str(minute))
   expect('CHECK','POLL')
  res=expect('SUCCESS','COMMIT');committed=True
  receipt=res['receipt']
  raw=(json.dumps(receipt,sort_keys=True)+'\n').encode()
  assert sha(raw)==res['receiptSHA']
  (D/'deployed.json').write_bytes(raw)
  assert res['post']['ok']
  assert remote.wait(timeout=20)==0
  log('RELEASED',receipt=res['receiptSHA'],stage=res['cleanup'])
 except BaseException as e:
  log('exception',kind=type(e).__name__,reason=str(e)[:250])
  if started and not committed and last.get('event')!='SUCCESS':
   res=last if last.get('event')=='RECOVERED' else expect('RECOVERED','ROLLBACK')
   problems=[] if res.get('ok') else ['origin']
   checks=[('public',lambda:web(res['version'])),('browser',lambda:smoke('recovery',True))]
   if res['version']=='rollback':
    if newtab:checks.insert(0,('new tab',lambda:tab('jump published rollback')))
    else:problems.append('no new tab at time of recovery')
   for name,fn in checks:
    try:fn()
    except Exception as exc:
     problems.append(name);log('recovery check failed',case=name,reason=str(exc)[:180])
   closed=expect('CLOSED','RECHECK')
   assert closed.get('ok') and not problems,problems
   log('RECOVERY VERIFIED',version=res['version'])
  raise
 finally:
  finish(remote);finish(tabs)
if __name__=='__main__':
 if sys.argv[1:]==['live-'+C['batch']]:online()
 elif sys.argv[1:]==['preflight']:
  gate('dry run');web('live');smoke('serial',True)
 else:raise SystemExit('no action')

