import sys,os,hashlib,base64,gzip,json,subprocess as sp,time,shlex,re,datetime as dt
from pathlib import Path as F
P=F(__file__).resolve().parent
change=P.parents[1]
spec=change.parents[2]
E=P.parent/'test'
D=P.parent/'deploy01'
T=F('/Users/agoxq/.devflow/test-runs/filter-1231-01')
work={'BE6':F('/Users/agoxq/.devflow/worktrees/ql-filter-1230/QuantLab'),'FE4':F('/Users/agoxq/.devflow/worktrees/ql-filter-1230/QuantLab-FE')}
df='/Users/agoxq/Documents/Project/QuantLab/../AiNativeDevFlow/bin/devflow'
server='root@43.139.151.228'
opts=['-o','BatchMode=yes','-o','StrictHostKeyChecking=yes','-o','ConnectTimeout=10','-o','ServerAliveInterval=15','-o','ServerAliveCountMax=6']
def get(p):return json.loads(p.read_text())
def sha(b):return hashlib.sha256(b).hexdigest()
def write(p,obj):
 with p.open('x') as f:json.dump(obj,f,ensure_ascii=False,indent=2)
def runner(args,cwd=spec,env=None,timeout=120):
 r=sp.run(args,cwd=cwd,capture_output=True,timeout=timeout,env=env)
 if r.returncode:
  print('failed',args[0],r.returncode,flush=True)
  raise RuntimeError('command failed',args[0],r.returncode)
 return r.stdout
def cli(k,a,label,trigger='check',suffix='supp-deploy'):
 b=build[k]
 cmd=[df,trigger,'--root',str(work[k]),'--change-root',str(spec),'--change',change.name,'--action',a,'--release',b['releaseId'],'--input',str(P/(k+'-'+suffix+'.json')),'--json']
 if trigger=='check':cmd+=['--observed-base',deploy[k]['observed']['base']]
 data=json.loads(runner(cmd,cwd=work[k]))
 write(P/(k+'-'+label+'.json'),data)
 assert data['allowed'],data['missing']
 return data
def active_attempt(k,label):
 b=build[k]
 d=deploy[k]
 active=get(P/(k+'-deploy-ready.json'))
 assert active['state']=='ready' and active['next']=='deploy'
 op=d['execution']['attempt']
 assert active['operationId']==op==d['execution']['operationId'] and active['releaseId']==b['releaseId']
 assert active['commit']==b['commit'] and active['members']==[change.name]
 assert get(P/(k+'-supp-deploy.json'))==d and get(E/(k+'-out-build.json'))==b
 cmd=[df,'release','--root',str(work[k]),'--change-root',str(spec),'--change',change.name,'--action','status','--input',str(P/(k+'-status-post.json')),'--json']
 state=json.loads(runner(cmd,cwd=work[k]))
 write(P/(k+'-'+label+'-query.json'),state)
 assert state['allowed'] and state['state']=='pending' and state['next']=='query'
 assert state['members']==[change.name] and state['operationId']==op and state['releaseId']==b['releaseId']
 entries=[get(x) for x in (change/'releases').glob('*/'+b['releaseId']+'/*.intent.json')]
 intent,=[i for i in entries if i['operationId']==op]
 assert intent['target']==d['target'] and intent['execution']==d['execution'] and intent['op']=='deploy'
 assert intent['expectedBase']==d['observed']['base'] and intent['expectedRevision']==d['observed']['revision']
 assert active['main']==d['observed']['main']==intent['commit']==b['commit']
 assert intent['artifact']==sha(pack[k].read_bytes())==d['execution']['artifact']
 auth=get(P/(k+'-lock-authorized.json'))
 assert auth['allowed'] and auth['releaseId']==b['releaseId'] and auth['groups']==intent['groups']
 assert get(P/(k+'-lock-accepted.json'))['allowed']
 for a in ('production','prepare-release'):
  row=intent['decisions'][change.name][a]
  assert row in get(change/'gates.json')['approvals'] and row['reference'] in (change/'review.md').read_text()
  assert row['scope']==auth['scopes'][a] and row['group']==auth['groups'][a] and row['status']=='approved'
 print('verified registered attempt',k,op,flush=True)
def gate(label):
 runner(['openspec','validate',change.name,'--strict'])
 for k,w in work.items():
  h=build[k]['commit']
  assert runner(['git','rev-parse','origin/dev'],w).strip().decode()==h
  sync=runner(['sh','.devflow/skills/deploy/scripts/check-baseline.sh',h,h],w)
  (P/(k+'-'+label+'.log')).write_bytes(sync)
  assert runner(['git','rev-parse','origin/dev'],w).strip().decode()==h
  if label=='preswitch':
   active_attempt(k,label)
   continue
  cli(k,'prepare-release',label+'-accepted')
  cli(k,'production',label+'-authorized')
def configuration():
 facts=(P/'post-observed.txt').read_text()
 c={'html':facts.splitlines()[6].split()[0],'old':dict((n,h) for h,n in re.findall(r'([0-9a-f]{64})  /opt/quantlab/bin/(\S+)',facts+'\n'+(P.parent/'production01'/'window-now.txt').read_text()))}
 assert set(c['old'])=={'backtest','strategy','mcp','gateway','formula','market','community','market-backfill','market-sync'}
 c['old'].pop('community')
 for k,kind in [('BE6','backend'),('FE4','frontend')]:
  d=deploy[k]
  assert sha(pack[k].read_bytes())==d['execution']['artifact']
  c[k]={'hash':d['execution']['artifact'],'items':{n.removeprefix('./'):h for h,n in [r.split(None,1) for r in (E/(k+'-'+kind+'.sha256')).read_text().splitlines()]}}
 c['heads']={k:v['commit'] for k,v in build.items()}
 c['rehearsal']='with prior'+(P/'reference-61.sql').read_text().split('with prior',1)[1].split('rollback;')[0]
 c['paired']=(P/'pairs-61.sql').read_text()
 c['expectedPair']='sh.000001|292|292|292||46|0\nsh.000300|292|292|292||46|0'
 return c
deploy={k:get(P/(k+'-supp-deploy.json')) for k in work}
build={k:get(E/(k+'-out-build.json')) for k in work}
pack={k:F(build[k]['path'])/deploy[k]['execution']['file'] for k in work}
def send(p,s):p.stdin.write((s+'\n').encode());p.stdin.flush()
def extcheck(label):
 assert sha(runner(['curl','--max-time','15','-fsS','https://quantlab.wang/']))==C['FE4']['items']['index.html']
 env=dict(os.environ,QUANTLAB_SERVER='43.139.151.228',QUANTLAB_SSH_PORT='22',QUANTLAB_URL='https://quantlab.wang')
 (P/(label+'.txt')).write_bytes(runner(['bash','deploy/verify-web.sh'],T/'FE4-test',env,timeout=80))
def main():
 global C
 C=configuration()
 if sys.argv[1:] == ['--verify-only']:
  print('both packages and original manifest checked')
  return
 assert sys.flags.optimize==0 and sys.argv[1:] in (['--execute-authorized'],['--readiness'])
 approval=get(P/'approved-supplement.json')
 assert approval['from']=='2025-09-25' and approval['days']==292 and approval['versions']==584 and approval['reference'] and approval['reference'] in (change/'review.md').read_text()
 C.update({'from':approval['from'],'count':approval['days'],'supplement':True})
 for k in work:assert approval['reference'] in deploy[k]['execution']['permission']
 assert not (P/'live.jsonl').exists()
 if sys.argv[1:]!=['--readiness']:
  assert get(P/'retry-decision.json')['reference'] in (change/'review.md').read_text()
  assert all(get(P/'retry-decision.json')['reference'] in deploy[k]['execution']['permission'] for k in work)
  gate('start')
 marker=base64.b64encode(json.dumps(C).encode()).decode()
 source=(P/'remote.py').read_bytes()
 if sys.argv[1:]==['--readiness']:
  source=source.split(b"\ntry:\n dispatch()")[0]+b"""
assert not started
protect()
checkold()
checkapps(False)
websmoke()
assert query(mkt,C['paired'])==C['expectedPair']
assert query(mkt,C['rehearsal'])=='305|305|292|305|242|242|60'
assert len(inventory(old))==1603
assert query(mkt,sample4)=='253|250|0|3|1'
with psycopg.connect(environment()['MARKET_SYNC_DSN'],autocommit=True) as db:
 db.execute("set default_transaction_read_only=on")
 assert db.execute("select current_database()").fetchone()[0]==mkt
print('guard, site, quote pairs, source, window and service health confirmed')
"""
 bootstrap='import gzip,base64;exec(compile(gzip.decompress(base64.b64decode("'+base64.b64encode(gzip.compress(source)).decode()+'")),"release-remote","exec"))'
 cmd=['ssh',*opts,'-p','22',server,shlex.join(['/opt/quantlab/market-data-venv/bin/python','-Bu','-c',bootstrap,marker])]
 if sys.argv[1:]==['--readiness']:
  sys.exit(sp.run(cmd,timeout=100).returncode)
 events=[]
 with (P/'live.jsonl').open('xb',buffering=0) as log,(P/'server-stderr.log').open('xb') as err:
  p=sp.Popen(cmd,stdin=sp.PIPE,stdout=sp.PIPE,stderr=err)
  try:
   for ln in p.stdout:
    if not ln.startswith(b'{'):continue
    log.write(ln)
    row=json.loads(ln)
    k=row['event']
    events.append(k)
    print(row['at'],k,row.get('msg',''),row.get('line',''),row.get('database',''),flush=True)
    if k=='locked':
     gate('lock')
     for x in work:
      res=cli(x,'begin','deploy-ready','release')
      assert res['state']=='ready' and res['next']=='deploy' and res['operationId']==deploy[x]['execution']['attempt']
     send(p,'proceed')
    elif k=='upload':
     assert row['path']=='/opt/quantlab/.stage-filter-6a7984ba-9109c653-04'
     for x in work:
      runner(['scp','-q',*opts,'-P','22',str(pack[x]),server+':'+row['path']+'/'+x+'.tgz'],timeout=720)
     send(p,'transferred')
    elif k=='pre-cutover':
     gate('preswitch')
     send(p,'switch')
    elif k=='calendar-pass':
     env=dict(os.environ,PLAN_DAYS=json.dumps(row['dates']),FORWARD_TEST_DSN='postgres://postgres@127.0.0.1:55488/postgres?sslmode=disable')
     data=runner([str(T/'preview-v2.test'),'-test.run','^TestReleaseWindow$','-test.v'],T/'BE6-test',env)
     assert b'--- PASS: TestReleaseWindow' in data
     (P/'preview-live.txt').write_bytes(data)
     send(p,'preview-passed')
    elif k=='backend-live':
     assert all(x in events for x in ('calendar-pass','suspension-verified','index-pass','migrations-pass','backups-ready'))
     send(p,'web-live')
    elif k=='web-live':
     extcheck('web-live')
     send(p,'accept')
    elif k=='restored-jobs':
     time.sleep(25)
     extcheck('web-checked')
     send(p,'complete')
    elif k=='deployed':
     remote='/opt/quantlab/backups/filter-6a7984ba-9109c653-04/deployed.json'
     data=runner(['ssh',*opts,'-p','22',server,'cat '+remote])
     assert sha(data)==row['digest'] and json.loads(data)==row['receipt']
     (P/'deployed.json').write_bytes(data)
     for x,d in deploy.items():
      operation=d['execution']['attempt']
      outcome=dict(operationId=operation,status='success',targetId=d['target']['targetId'],attempt=operation,commit=build[x]['commit'],artifact=d['execution']['artifact'],receipt=remote+' SHA256 '+sha(data)+' evidence/production04/deployed.json',proof='evidence/production04/live.jsonl 备份恢复、跨年、停牌及指数验收，preview-live.txt、web-live.txt 及 web-checked.txt 复验。',smoke={change.name:'pass'})
      write(P/(x+'-outcome.json'),dict(version=1,target=d['target'],outcome=outcome))
      assert cli(x,'record','recorded','release','outcome')['state']=='success'
     send(p,'recorded')
   assert p.wait(timeout=120)==0 and events[-1]=='done'
  except BaseException:
   if p.poll() is None:
    p.stdin.close()
    for ln in p.stdout:
     if ln.startswith(b'{'):log.write(ln);print(ln.decode().strip(),flush=True)
    p.wait(timeout=300)
   raise
if __name__=='__main__':main()


