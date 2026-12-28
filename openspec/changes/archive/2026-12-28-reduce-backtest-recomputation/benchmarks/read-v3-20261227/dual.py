"""Two real service workers. Never infer concurrent peaks by summing high-water marks."""
from concurrent.futures import ThreadPoolExecutor
from contextlib import ExitStack
from time import monotonic_ns,sleep
import json,threading,sys
import run
from run import HERE,C,SERVER,ROOT,sha,log,service,quote,replay_profile
from replay_read_bench import validate_read

def worker(w, signal):
 name,p,layout,kind,state,version,without,raw=w
 ready,readable=threading.Event(),threading.Event()
 def run_one():
  try:
   signal.wait(timeout=20)
   print(1,1 if version=="base" else 2,file=p.stdin,flush=True)
   with (run.outdir/(name+'.log')).open('a') as f:
    for line in p.stdout:
     f.write(line.replace(SERVER,'[DSN]'))
     if line.startswith('PRESS begin'): ready.set()
     if line.startswith('PRESS readable'): readable.set()
     if line.startswith('REPLAY_SAMPLE '):
      if not ready.is_set() or not readable.is_set():raise RuntimeError("missing measurement boundary")
      sample=json.loads(line[14:])
      assert sample['binary_sha256']==sha(ROOT/version/'worker.test')
      return sample
   raise RuntimeError('no worker result')
  finally:
   ready.set(); readable.set()
 return run_one,ready,readable

def measure(monitor,layout,kind,v,plan):
 with ExitStack() as stack:
  workers=[stack.enter_context(service(layout,kind,'cold',v)) for _ in range(2)]
  # Start after migration in both fresh DBs. No overlap with other trials.
  sleep(2)
  before=monitor.dbio([quote(layout)]+[w[0] for w in workers])
  signal=threading.Barrier(3)
  tasks=[worker(w,signal) for w in workers]
  with ThreadPoolExecutor(max_workers=2) as pool:
   futures=[pool.submit(fn) for fn,_,_ in tasks]
   probe=monitor.start([w[1].pid for w in workers])
   began=monotonic_ns()
   signal.wait(timeout=10)
   for _,ready,_ in tasks:assert ready.wait(10)
   start_delay=monotonic_ns()-began
   for _,_,done in tasks:assert done.wait(400)
   elapsed=monotonic_ns()-began
   data=probe.stop()
   rows=[f.result(timeout=90) for f in futures]
  # The two processes start at a barrier. Keep both report latencies
  # and charge all consumption through the later report to the group.
  group=dict(layout=layout,version=v,workload=kind,concurrency=2,elapsed_ns=elapsed,start_delay_ns=start_delay,workers=rows,
             stages=dict(preparation=max(r['stages']['preparation'] for r in rows)))
  group.update(monitor.finish(data,before,group))
  run.save('groups.jsonl',group)
  assert group['sampling_complete'] and len({r['process'] for r in rows})==2 and all(len(x['rss'])==2 for x in data)
  for r in rows:
   assert r['ok'] and r['reports']==1 and not r['duplicate_charges']
   for key in ('ordered_trace_digest','ordered_signal_digest'):
    assert r[key]==plan['workloads'][kind][key]
   assert r['input_digest']==plan['workloads'][kind]['actual_input_digest']
   if v=='candidate':validate_read(r)
  log('concurrent',layout,kind,v,[round(r['elapsed_ns']/1e9,2) for r in rows],round(group['app_sampled_rss_bytes']/1048576,1),round(group['db_cpu_ns']/1e9,2),group['temp_written_bytes'])

if __name__=='__main__':
 run.prefix=sys.argv[1]
 run.outdir=HERE/run.prefix
 run.outdir.mkdir(exist_ok=False)
 run.serial=0
 plan=json.loads((HERE/'plan.json').read_text())
 with replay_profile.Monitor(C) as monitor:
  for layout in ('stock','date'):
   for kind in ('ordinary','research'):
    for v in (('base','candidate') if layout=='stock' else ('candidate','base')):
     measure(monitor,layout,kind,v,plan)
