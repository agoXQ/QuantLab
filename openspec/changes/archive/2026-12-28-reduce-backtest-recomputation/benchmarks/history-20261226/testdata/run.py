#!/usr/bin/env python3
from pathlib import Path
import sys,subprocess,os,time,hashlib,json,contextlib,statistics,threading,tempfile,math,traceback
home=Path(__file__).resolve().parent
os.chdir(home)
C='ql-real-history-20261226'
roots={'base':home/'observed-base','candidate':Path('/private/tmp/QuantLab-reduce-backtest-recomputation-0e16491-test-7')}
shas=dict(base='62e483567c827f692e1efad228fa04eff9852fad',candidate='0e16491f55694ee0b64c53e0c6fc9b7fefcc60b9')
binpath={'base':home/'a1','candidate':home/'b1'}
workloads=['batch','research','ordinary']
sys.path.insert(0,str(roots['candidate']/'scripts'))
import replay_bench as checker
server=Path("server").read_text().strip()
assert server.startswith('postgres://press:') and '@127.0.0.1:' in server
def sha(path):
 h=hashlib.sha256()
 with open(path,'rb') as f:
  for chunk in iter(lambda:f.read(1<<20),b''):h.update(chunk)
 return h.hexdigest()
def obj_hash(o):return hashlib.sha256(json.dumps(o,sort_keys=True,ensure_ascii=False).encode()).hexdigest()
def dump(x):return json.dumps(x,sort_keys=True,ensure_ascii=False)
def log(*args):print(time.strftime('%Y-%m-%d %H:%M:%S'),*args,flush=True)
def save(path,x):
 with open(path,'x') as f:f.write(json.dumps(x,sort_keys=True,ensure_ascii=False,indent=2)+'\n')
def sql(s):
 return subprocess.check_output(['docker','exec',C,'psql','-X','-U','press','-d','postgres','-Atc',s],text=True).strip()
def makeplan():
 full=json.loads(Path('v2/handoff/plan.json').read_text())
 assert full['base']==shas['base'] and full['candidate']==shas['candidate']
 env=json.loads(next(l[14:] for l in Path("asmall.log").read_text().splitlines() if l.startswith('REPLAY_SAMPLE ')))
 obs=dict(cgroup=sha('cgroup.sh'),script=sha('run.py'),sample_target_ms=250,max_gap_ms=1500,instrumentation='same-process engine and in-memory gRPC MCP, streamed history traces',trace=sha('trace/prepare.py'),src=sha('original.go.txt'),pool=sha('universe'),fixture=sha("compile.py"),cpu='PostgreSQL container cgroup usage_usec inclusive of background and sampling')
 assert sha("universe")==json.loads(Path("universe.json").read_text())['pool_digest']
 spec=dict(machine=env['resources'],cores=4,limit=4294967296,interval_seconds=2,worker_count=1,application='GOMAXPROCS=6 GOGC=100 GOMEMLIMIT=2600MiB',db_cache='persist across AB/BA, no eviction',output_db='empty per process; warm retained',observer=obs)
 save('spec.json',spec)
 cert={}
 for v,root in roots.items():
  b=binpath[v]
  meta=dict(commit=shas[v],binary=sha(b/'worker.test'),locks={file:sha(root/file) for file in ['go.mod','go.sum','go.work','go.work.sum']},settings=spec,overlay=json.loads((b/'trace.sources.json').read_text()),baseline_observers=sha('origin.diff') if v=='base' else None,build="go test -c -overlay trace.json -tags=integration,replaybench ./app/backtest/tests")
  p=v+'-artifact.json'
  save(p,meta)
  cert[v]=dict(binary_sha256=meta["binary"],artifact_manifest_digest=sha(p))
 for w in workloads:
  req=dict(workload=w,source='TDX non-adjusted with verified halt records',version='tdx-none-64e4a632',quality='strict',adjustment='none',window=['2021-01-01','2025-12-31'],expected=json.loads(Path("universe.json").read_text()),hashes={name:sha(name) for name in ['universe','input.json','supplement/dual.json','supplement/anchors.json','sql.sha']},strategies=[(i,2,'MA(CLOSE,5)>20.%02d'%(i+6))for i in range(1,6 if w=='batch' else 2)])
  save(w+'-request.json',req)
  full['workloads'][w]=dict(**cert,input_kind='historical',input_digest=sha(w+'-request.json'),observer_digest=obj_hash(obs),resource_digest=env['resource_digest'],initial_state_digest={s:obj_hash([s,w,spec]) for s in ('cold','warm')},pairs=dict(cold=5,warm=5))
 save("plan.json",full)
 log("sealed",sha("plan.json"))

def point():
 proc.stdin.write('sample\n')
 proc.stdin.flush()
 r=list(map(int,proc.stdout.readline().split()))
 if len(r)!=11:raise RuntimeError("incomplete cgroup sample")
 return [time.monotonic_ns()]+r

def monitor():
 global proc
 proc=subprocess.Popen(['docker','exec','-i',C,'bash','-c',Path("cgroup.sh").read_text()],text=True,stdin=subprocess.PIPE,stdout=subprocess.PIPE,bufsize=1)
 return point()

def dbio():
 return sql("select datname,temp_files,temp_bytes,blks_read,blks_hit,deadlocks from pg_stat_database where datname='quotes' order by datname")
class Probe:
 def __init__(self,tag):
  self.tag=tag
  self.samples=[point()]
  self.stop=threading.Event()
  self.worker=threading.Thread(target=self.sample)
  self.worker.start()
 def sample(self):
  while not self.stop.wait(.25):
   self.samples.append(point())
 def finish(self):
  self.stop.set()
  self.worker.join()
  self.samples.append(point())
  data=self.samples
  outdir.joinpath(self.tag+'.tsv').write_text(''.join('\t'.join(map(str,r))+'\n' for r in data))
  span=(data[-1][0]-data[0][0])/1e9
  gaps=[(y[0]-x[0])/1e9 for x,y in zip(data,data[1:])]
  delta=lambda i:data[-1][i]-data[0][i]
  cpu=[(y[1]-x[1])*1000/(y[0]-x[0]) for x,y in zip(data,data[1:]) if y[0]-x[0]>100000000]
  peak=lambda i:max(t[i] for t in data)
  return dict(db_samples=len(data),db_elapsed_ns=data[-1][0]-data[0][0],db_gap_s=max(gaps),db_cpu_ns=delta(1)*1000,db_user_ns=delta(2)*1000,db_system_ns=delta(3)*1000,db_throttle_count=delta(4),db_throttle_ns=delta(5)*1000,db_mean_cores=delta(1)/1e6/span,db_high_cores=max(cpu),db_p95_cores=sorted(cpu)[math.ceil(.95*len(cpu))-1],db_peak_bytes=peak(6),db_anon_peak=peak(7),db_file_peak=peak(8),db_shmem_peak=peak(9),oom=bool(delta(10)),temp_peak_bytes=peak(11),sampling_complete=max(gaps)<1.5 and len(data)>=3)

@contextlib.contextmanager
def service(w,s,v,pair):
 global serial
 serial+=1
 name=f'{prefix}_{serial}_{s}_{w}_{v}'
 log('create',name)
 assert name.isidentifier()
 subprocess.run(['docker','exec',C,'createdb','-U','press',name],check=True)
 cfg=plan['workloads'][w]
 source=binpath[v]/'worker.test'
 assert sha(source)==cfg[v]['binary_sha256']
 env=dict(os.environ,PRESS_CODES=str(home/'universe'),PRESS_SIZE='5166',PRESS_FROM='2021-01-01',PRESS_TO='2025-12-31',PRESS_QUALITY='strict',PRESS_PROFILE='acceptance',PRESS_SHA=cfg['input_digest'],PRESS_ENV=cfg['resource_digest'],GOMAXPROCS='6',GOMEMLIMIT='2600MiB',GOGC='100',REPLAY_STATE=s,REPLAY_WORKLOAD=w,REPLAY_VERSION=v,PRESS_QUOTES=server+'/quotes?sslmode=disable',MCP_TEST_DSN=server+'/'+name+'?sslmode=disable')
 cmd=[str(source),'-test.v','-test.run=^TestReplayServiceBench$','-test.timeout=120m']
 with subprocess.Popen(cmd,env=env,text=True,stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,bufsize=1) as p:
  try:
   yield name,p
  finally:
   p.stdin.close()
   p.stdin=None
   tail,_=p.communicate(timeout=90)
   with (outdir/(name+'.log')).open('a') as f:f.write(tail.replace(server,'[DSN]'))
   if p.returncode:raise RuntimeError(f'{name} worker failed with status {p.returncode}')
   log("exit",name,p.returncode)

def measure(worker,w,s,v,pair,order):
 name,p=worker
 cfg=plan['workloads'][w]
 tag=name+'_'+str(pair)
 tfile=outdir/(name+'.log')
 log('start',tag)
 stats=None
 meter=None
 begun=False
 before=dbio()
 print(pair,order,file=p.stdin,flush=True)
 with tfile.open('a',buffering=1) as f:
  for line in p.stdout:
   if line.startswith('PRESS begin'):
    meter=Probe(tag)
    begun=True
   if line.startswith('PRESS readable'):
    stats=meter.finish()
    meter=None
   f.write(line.replace(server,"[DSN]"))
   if line.startswith('PRESS '):log(tag,line.strip()[:80])
   if line.startswith('REPLAY_SAMPLE '):
    r=json.loads(line[14:])
    break
  else:
   if meter:meter.finish()
   raise RuntimeError('missing row: '+tag)
 assert begun and stats and r['binary_sha256']==cfg[v]['binary_sha256']
 after=dbio()
 stats['sql_before']=before
 stats['sql_after']=after
 stats['host_temp_spool_bytes']=r['counters']['spool_bytes']
 stats['db_meter_vs_app']=stats['db_elapsed_ns']/r['elapsed_ns']
 if abs(stats['db_meter_vs_app']-1)>.035:stats['sampling_complete']=False
 r.update(stats)
 peaks={'engine':r['rss_bytes']}
 if w!='ordinary':peaks['mcp']=r['rss_bytes']
 r.update(commit=shas[v],artifact_manifest_digest=cfg[v]['artifact_manifest_digest'],planned_pairs=cfg['pairs'][s],input_kind=cfg['input_kind'],initial_state_digest=cfg['initial_state_digest'][s],observer_digest=cfg['observer_digest'],timed_out=False,peak_by_service=peaks,shared_process=True,db_tag=tag)
 with (outdir/'raw.jsonl').open('a') as f:
  print(dump(r),file=f,flush=True)
 log("done",tag,*[round(x,3) for x in [r['elapsed_ns']/1e9,r['rss_bytes']/1048576,stats['db_cpu_ns']/1e9,stats['db_mean_cores'],stats["db_meter_vs_app"]]],r["output_digest"][:10],r['ordered_trace_digest'][:10],r['ordered_signal_digest'][:10],r['actual_input_digest'][:10])
 assert r["effective_count"]==5166 and r["workload_size"]==5166
 assert r['actual_version']=='tdx-none-64e4a632' and r.get('excluded_count',0)==0
 assert all(r[f"slot_{i}_table_0"]==r[f"slot_{i}_table_3"]==1212 and r[f"slot_{i}_table_4"]==1 for i in range(r["reports"]))
 if w!='ordinary' and v=='candidate':
  if r['counters']['source_scans']!=1 or r['counters']['source_rows']!=5886929:log("check source_scans",r['counters'])
 if not stats['sampling_complete']:log("gap",tag,stats)
 identity=tuple(r[k] for k in ['actual_input_digest','output_digest','ordered_signal_digest','ordered_trace_digest'])
 if ref.setdefault(w,identity)!=identity:log("DIFFERENCE",tag,identity,ref[w])
 return r

def paired(w,s):
 with contextlib.ExitStack() as stack:
  live,warm={},{}
  if s=='warm':
   for v in ["base","candidate"]:
    live[v]=stack.enter_context(service(w,s,v,0))
    warm[v]=measure(live[v],w,s,v,0,0)
  for pair in range(1,6):
   order=['base','candidate'] if pair%2 else ['candidate','base']
   for pos,v in enumerate(order,1):
    if s=='cold':
     with service(w,s,v,pair) as worker:
      r=measure(worker,w,s,v,pair,pos)
    else:
     r=measure(live[v],w,s,v,pair,pos)
     if pair==1:
      r["warmup"]=warm[v]
      r["warmup_ns"]=warm[v]["elapsed_ns"]
      r["elapsed_with_warmup_ns"]=r["elapsed_ns"]+r["warmup_ns"]
    with (outdir/'pairs.jsonl').open('a') as f:print(dump(r),file=f,flush=True)
 log("finished",w,s)

if __name__=='__main__':
 if sys.argv[1]=='plan':
  makeplan()
  sys.exit(0)
 prefix=sys.argv[1]
 outdir=home/prefix
 outdir.mkdir(exist_ok=False)
 serial=0
 ref={}
 plan=json.loads(Path('plan.json').read_text())
 assert sha('plan.json')==sys.argv[2]
 assert sha('universe')==json.loads(Path("universe.json").read_text())['pool_digest']
 assert sha('run.py')==json.loads(Path('spec.json').read_text())['observer']['script']
 log("start",prefix,sha("plan.json"),monitor())
 try:
  for w in (sys.argv[3:] or workloads):
   for state in ('cold','warm'):paired(w,state)
 finally:
  proc.stdin.write("bye\n")
  proc.stdin.flush()
  proc.wait(timeout=20)
 log('COMPLETE')

