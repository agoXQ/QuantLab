"""Reconstruct the V2 sample stream from stdout; no engines, services or external inputs."""
import hashlib
import json
import sys
from pathlib import Path
from statistics import median

assert __debug__
d = Path(__file__).resolve().parent
data = d / "pairs"

def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()

def read(name):
    return json.loads((d / name).read_text())

def lines(name):
    return [json.loads(line) for line in (data / name).read_text().splitlines()]

seal = "9d610abbef651755d6ab9699619e717867097be08b683ea7fccd06a28cb29255"
assert sha(d/"plan.json") == (d/"plan.sha").read_text().strip() == seal
p = read("plan.json")
w = p["workloads"]["v2"]
rs = read("resources.json")
observer = read("observer.json")
assert rs["mode"] == "native" and rs["database"] is None
assert rs["resources"] == "darwin arm64 go1.25.0 10 6 100 2600MiB"
assert w["resource_digest"] == hashlib.sha256(rs["resources"].encode()).hexdigest()
assert w["observer_digest"] == sha(d/"observer.json")
assert observer["builder"] == sha(d/"build.py") and observer["controller"] == sha(d/"run.py")
for use,n in (("test",9),("build",10)):
    exp = p["exports"][use]
    assert exp == read(f"../export{n}.json") and exp["run"] == n
    assert exp["commit"] == p["candidate"] and exp["digest"] == p["exports"]["test"]["digest"]
for s in ("cold","warm"):
    assert sha(d/f"{s}-state.json") == w["initial_state_digest"][s]
    assert w["pairs"][s] == 5
versions = ("base","candidate")
for v in versions:
    manifest = read(f"{v}-artifact.json")
    assert sha(d/f"{v}-artifact.json") == w[v]["artifact_manifest_digest"]
    assert manifest["commit"] == p[v] and manifest["binary_sha256"] == w[v]["binary_sha256"]
    assert all(observer["source"][f] == h for f,h in manifest["overlay"].items())
    if len(sys.argv)>1:
        tmp = Path(sys.argv[1])
        assert sha(tmp/f"{v}.test") == manifest["binary_sha256"]
        assert all(sha(tmp/"overlay"/f) == h for f,h in manifest["overlay"].items())

raw, records = lines("raw.jsonl"), lines("pairs.jsonl")
assert len(raw) == len(list(data.glob("*.stdout"))) == 22 and len(records) == 20
expected = [(s,pair,order,v) for s in ("cold","warm")
            for pair in range(int(s == "cold"),6)
            for order,v in enumerate(versions if pair == 0 or pair%2 else versions[::-1],1)]
procs, ids, warm, reconstructed = set(),set(),{},[]
end = 0
for r,(s,pair,order,v) in zip(raw,expected):
    a, row = r["request"], r["row"]
    assert (a["state"],a["pair"],a["order"],a["version"]) == (s,pair,order,v)
    assert a["commit"] == p[v] and a["planned_pairs"] == 5
    assert a["mode"] == "plain" and a["executor"] == "native"
    assert a["profile"] == "acceptance" and a["protocol"] == "read-history-v4"
    assert a["initial_state_digest"] == w["initial_state_digest"][s]
    assert a["observer_digest"] == w["observer_digest"]
    assert all(a[k] == h for k,h in w[v].items())
    if v == "candidate":
        assert a["test_run"] == 9 and a["candidate_digest"] == p["exports"]["test"]["digest"]
    assert row == read(f"pairs/{s}_{pair}_{v}.stdout")
    assert end <= r["started_monotonic_ns"] < r["received_monotonic_ns"]
    end = r["received_monotonic_ns"]
    assert 0 < row["observer_ns"] < row["elapsed_ns"] <= end - r["started_monotonic_ns"]
    assert row["allocated_bytes"] > 0 and row["rss_bytes"] == row["peak_by_service"]["engine"] > 0
    assert row["ok"] and not row["failures"] and row["duplicate_charges"] == 0
    assert row["workload"] == "v2" and row["workload_size"] == 3000
    assert row["portfolios"] == row["explanations"] == 120
    assert (row["orders"],row["trades"],row["reports"],row["evaluations"],row["signal_count"]) == (108,87,1,163,220720)
    assert row["resources"] == rs["resources"]
    assert all(row[k] == w[k] for k in ("input_digest","resource_digest"))
    assert row["output_digest"] == "86ec90fae4d1e26b7bb1384e8eaa09200b47160522d8a08906ff8d17962cc375"
    assert row["ordered_signal_digest"] == "fa8e63b16782377fa6d88c557c18360f34b7e8cb2522fefd861e8dd656c80f39"
    assert row["ordered_trace_digest"] == "6afb78c86626aa78ae7f6f681e2b9866d3fa957c2445e23a194039bc67bc510a"
    assert row["process"] == str(r["worker"])
    if s == "cold" or pair == 0:
        assert row["process"] not in procs
        procs.add(row["process"])
    else:
        assert row["process"] == warm[v]["process"]
    assert len(row["operation_ids"]) == 1 and row["operation_ids"][0] not in ids
    ids.update(row["operation_ids"])
    combined = dict(**a,**row,sampling_complete=True,timed_out=False,oom=False,first_difference=None)
    if s == "warm" and pair == 1:
        combined["warmup"] = warm[v]
    cost = combined.get("warmup",{}).get("elapsed_ns",0)
    combined.update(warmup_ns=cost,elapsed_with_warmup_ns=row["elapsed_ns"]+cost)
    if pair:
        reconstructed.append(combined)
    else:
        warm[v] = combined
assert len(procs) == 12 and len(ids) == 22 and reconstructed == records
print("Verified plan, exports, artifacts, 12 PIDs, 22 stdout records, AB/BA order, preheats and exact business digests.")
full = read("../formal.json")
assert full["workloads"]["v2"] == w
seal_v4 = hashlib.sha256(json.dumps(full,sort_keys=True,separators=(",",":"),ensure_ascii=False,allow_nan=False).encode()).hexdigest()
assert seal_v4 == "41d9b491af223372892d878fd3756bd54200d1c8045b545ade7e16b579682a9b"
linked = [json.loads(line) for line in (d/"formal-v2.jsonl").read_text().splitlines()]
for sample in linked:
    assert sample.pop("plan_digest") == seal_v4
    if sample.get("warmup"):
        assert sample["warmup"].pop("plan_digest") == seal_v4
assert linked == records
print("Verified full plan binding of all 22 records.",seal_v4)
summary = read("pairs/summary.json")
for s in ("cold","warm"):
    stats = summary[s]
    for v in versions:
        rows = [r for r in records if r["state"]==s and r["version"]==v]
        assert len(rows) == 5
        m = stats[v]
        assert m["elapsed_ns"] == median(r["elapsed_with_warmup_ns"] for r in rows)
        assert m["active_ns"] == median(r["elapsed_ns"] for r in rows)
        assert m["allocated_bytes"] == median(r["allocated_bytes"] for r in rows)
        assert m["warmup_ns"] == (0 if s == "cold" else warm[v]["elapsed_ns"])
        assert m["rss_bytes"] == max(r["rss_bytes"] for r in rows + ([] if s == "cold" else [warm[v]]))
        assert m["total_ns"] == sum(r["elapsed_with_warmup_ns"] for r in rows)
        print(s,v,*(f"{k}={m[k]}" for k in ("active_ns","elapsed_ns","rss_bytes","allocated_bytes","warmup_ns","total_ns")))
    ratios = stats["ratios"]
    assert all(ratios[k] == stats["candidate"][k]/stats["base"][k]
               for k in ("active_ns","elapsed_ns","rss_bytes","allocated_bytes"))
    assert ratios["rss_bytes"] <= 1.05 and ratios["elapsed_ns"] <= 1.05
    assert s=="warm" or ratios["active_ns"] <= .70
    assert stats["within_v2_limits"]
    print(s,ratios)
print("V2 only. Full eight-group validation and database metrics are separate.")
