import json, sys
from pathlib import Path
import replay_read_bench as rr
from run import BASE,ROOT,sha,digest,HERE
f=HERE/"signal1"/"raw.jsonl"
data=list(map(json.loads,f.read_text().splitlines()))
assert len(data)==6
workloads={}
for r in data:
 if r["version"]=="base":
  fields=["resource_digest","input_digest","ordered_signal_digest","ordered_trace_digest","actual_input_digest"]
  v=workloads[r["workload"]]={k:r[k] for k in fields}
  if r["workload"]!="ordinary":
   v["pool"]=dict(start="2020-10-09",end="2025-12-31",mode="strict",version="price-test",requested=rr._fixture_codes(0,5000),ordered=rr._fixture_codes(0,5000))
plan=dict(profile="read-v3",base=BASE,candidate=(ROOT/'candidate/source.sha').read_text().strip(),layouts=["stock","date"],concurrency=1,pairs=5,workloads=workloads)
plan["files"]={v:sha(ROOT/v/"worker.test") for v in ("base","candidate")}
plan["inputs"]={k:sha(HERE/k) for k in ("build.py","run.py","seed.sql")}
refs={}
for r in data:
 assert r["binary_sha256"]==plan["files"][r["version"]]
 rr._evidence(r,workloads[r["workload"]],plan,refs)
with open("plan.json","x") as f:json.dump(plan,f,indent=2)
print("preliminary probes matched",sha('plan.json'))
