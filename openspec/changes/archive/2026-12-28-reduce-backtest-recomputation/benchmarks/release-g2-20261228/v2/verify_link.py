"""Verify the G2 formal plan and equality of all linked samples to raw measurements."""
import json
import hashlib
from pathlib import Path

d = Path(__file__).resolve().parent
f = json.loads((d.parent/"formal.json").read_text())
p = json.loads((d/"plan.json").read_text())
seal = hashlib.sha256(json.dumps(f,sort_keys=True,separators=(",",":"),ensure_ascii=False,allow_nan=False).encode()).hexdigest()
assert seal == "c6ba47b271211e80c1ca7745e7f1d6591f8917cc1b14eac2e3202cd717d4d8e8"
assert f["workloads"]["v2"] == p["workloads"]["v2"]
assert all(f[k]==p[k] for k in ("candidate","base","protocol","exports"))
linked = [json.loads(line) for line in (d/"formal-v2.jsonl").read_text().splitlines()]
original = [json.loads(line) for line in (d/"pairs"/"pairs.jsonl").read_text().splitlines()]
n = 0
for sample in linked:
    assert sample.pop("plan_digest") == seal
    n += 1
    if sample.get("warmup"):
        assert sample["warmup"].pop("plan_digest") == seal
        n += 1
assert n == 22 and len(linked) == 20 and linked == original
print("Verified full plan binding of all 22 records.",seal)
