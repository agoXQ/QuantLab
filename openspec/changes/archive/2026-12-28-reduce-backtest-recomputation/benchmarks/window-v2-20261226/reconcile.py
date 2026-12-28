"""Run from this evidence directory. Pass the reviewed QuantLab working tree and its commit."""
from pathlib import Path
import hashlib
import json
import statistics
import sys
import re

root, commit = sys.argv[1:3]
sys.path.insert(0, str(Path(root) / "scripts"))
import replay_bench as bench

assert re.fullmatch(r"[0-9a-f]{40}", commit) and commit not in (bench.WINDOW_BASELINE, bench.BASELINE)
builds = {n: k for k, n in (line.split() for line in Path("batch-build.log").read_text().splitlines()[1:])}
def load(name):
    lines = Path(name + ".log").read_text().splitlines()
    assert lines[-1].startswith("finish ") and "PASS" in lines and not any("FAIL" in x for x in lines), name
    row, = [json.loads(x[14:]) for x in lines if x.startswith("REPLAY_SAMPLE ")]
    return row

def business(row):
    return {k: v for k,v in row.items() if k.startswith("slot_") or k in (
        "start", "end", "workload", "workload_size", "input_digest", "output_digest", "resource_digest", "submitted", "reports")}
old = {w: business(load("../loading-20261226/" + n)) for w,n in [("batch","ref01"),("ordinary","web01")]}
assert Path("input.sha").read_text().split()[0] == Path("../loading-20261226/input.sha").read_text().split()[0]
assert old["batch"]["output_digest"] == "d516a0a1bcf01b96f7239e162718d90ecc143ed6d9c2fa5011335d6c80ba36ec"
assert old["ordinary"]["output_digest"] == "dab8e9659c339e72f891735b3d1b8de26414eeba2b56f0e73a180f83f1b5ec3d"
def read(name, binary, **options):
    r = load(name)
    bench.validate_sample(r)
    assert r["profile"] == "diagnostic" and r["state"] == "cold" and r["pair"] == 1
    assert r["binary_sha256"] == builds[binary+".test"], name
    assert business(r) == old[r["workload"]], name
    assert all(r["storage"]["after"][k] == 0 for k in ("raw","manifests","blocks"))
    assert r["counters"]["raw_retained"] == 0
    for i,n in enumerate([20,20,19,15,11][:r["submitted"]]):
        assert [r[f"slot_{i}_table_{k}"] for k in range(5)] == [1304,n,n,1304,1]
    if binary == "ref" and r["workload"] == "batch":
        bench.check_batch_counts(r["counters"])
    if binary != "ref":
        bench.validate_window_counters(r, **options)
    return r

def resource(name):
    rows = [list(map(int,line.split())) for line in Path(name+".pg").read_text().splitlines()]
    assert len(rows)>10 and all(len(r)==5 for r in rows)
    records = [v.split("|") for v in Path(name+".db").read_text().splitlines()]
    assert len(records)==2 and all(int(v[3])==0 for v in records)
    return dict(samples=len(rows), max_gap_ns=max(b[0]-a[0] for a,b in zip(rows,rows[1:])),
                db_cpu_ns=(rows[-1][1]-rows[0][1])*1000,
                db_peak_bytes=max(r[2] for r in rows), db_anon_bytes=max(r[3] for r in rows),
                db_file_bytes=max(r[4] for r in rows), db_temp_bytes_at_end={v[0]: int(v[2]) for v in records})

def rows_for(names):
    out = []
    for name, base, pair in names:
        r = read(name, "ref" if base else "bound")
        r.update(pair=pair, version="base" if base else "candidate", commit=bench.WINDOW_BASELINE if base else commit)
        out.append(r)
    return out

# The raw workers all use the batch-capable RPC. Version labels refer to
# comparison sides, not the unary-compatibility switch in the old fixture.
groups = [("rebase", True, 1), ("best", False, 1), ("best2", False, 2), ("rebase2", True, 2),
          ("finalbase", True, 1), ("finalweb", False, 1)]
rows = rows_for(groups)
resources = {}
variants = {}
for name,binary,options in [
    ("ref01","ref",{}),("new01","new",{}),("ready01","ready",{}),("ready02","ready",{}),
    ("ref02","ref",{}),("web01","ref",{}),("direct01","new",{}),("daily01","ready",{}),
    ("baseweb","ref",{}),("bestweb","earlyweb",{}),("norankopt","earlyweb",{"direct":False}),
    ("nohash","bound",{"server_hash":False}),("noindex","bound",{"current_index":False}),
    ("noreuse","bound",{"reuse":False}),("nodecode","bound",{"decode":False}),("nodaily","bound",{"direct":False}),
] + [(name,"ref" if isbase else "bound",{}) for name,isbase,_ in groups]:
    row = read(name,binary,**options)
    if Path(name+".pg").exists():
        resources[name] = resource(name)
    variants[name] = dict(binary=binary, options=options, **{k:row[k] for k in (
        "binary_sha256","elapsed_ns","stages","rss_bytes","allocated_bytes","counters","output_digest")})
for row,(name,_,_) in zip(rows,groups):
    row.update({k:resources[name][k] for k in ("db_cpu_ns","db_peak_bytes")})
result = bench.report(rows, incremental=True)
assert result["groups"] and not result["passed"],result.get("failures")
assert not bench.report(rows)["passed"]
Path("pairs.jsonl").write_text("".join(json.dumps(r,sort_keys=True)+"\n" for r in rows))
for name,data in [("resource",resources),("variants",variants),("report",result)]:
    Path(name+".json").write_text(json.dumps(data,sort_keys=True,indent=2)+"\n")
print(result["status"],result["failures"])
for name,r in result["groups"].items():
    print(name, r["ratios"])
for n,v in variants.items():
    rr = resources.get(n,{})
    print(n, *(round(x,3) for x in [v["elapsed_ns"]/1e9,v["stages"]["load"]/1e9,v["stages"]["verify"]/1e9,
        v["rss_bytes"]/2**20,v["allocated_bytes"]/2**30,rr.get("db_cpu_ns",0)/1e9,rr.get("db_peak_bytes",0)/2**20]))

