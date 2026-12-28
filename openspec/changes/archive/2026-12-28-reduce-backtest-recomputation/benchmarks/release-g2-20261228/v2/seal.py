"""Add the pre-approved full-plan digest, preserving all local V2 evidence."""
import json
import hashlib
from pathlib import Path

d = Path(__file__).resolve().parent
formal = json.loads((d.parent / "formal.json").read_text())
plan = json.loads((d / "plan.json").read_text())
assert formal["workloads"]["v2"] == plan["workloads"]["v2"]
assert formal["base"] == plan["base"] and formal["candidate"] == plan["candidate"]
seal = hashlib.sha256(json.dumps(formal, sort_keys=True, separators=(",", ":"), ensure_ascii=False, allow_nan=False).encode("utf-8")).hexdigest()
assert seal == "c6ba47b271211e80c1ca7745e7f1d6591f8917cc1b14eac2e3202cd717d4d8e8"
rows = [json.loads(line) for line in (d/"pairs"/"pairs.jsonl").read_text().splitlines()]
assert len(rows) == 20
count = 0
for row in rows:
    for sample in [row, row.get("warmup")]:
        if sample is None:
            continue
        assert sample["workload"] == "v2" and sample["mode"] == "plain"
        assert sample["protocol"] == formal["protocol"] == "read-history-v4"
        assert "plan_digest" not in sample
        sample["plan_digest"] = seal
        count += 1
assert count == 22
with (d/"formal-v2.jsonl").open("x") as f:
    for r in rows:
        print(json.dumps(r,sort_keys=True,allow_nan=False),file=f)
print("formal-v2.jsonl",len(rows),count,seal)
