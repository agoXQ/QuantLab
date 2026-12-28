"""Read-only independent replay of this evidence bundle, Python 3, no database."""
import csv
import io
import json
import os
from pathlib import Path
import subprocess
import sys
import analyze

os.chdir(Path(__file__).resolve().parent)
if not __debug__:
    raise RuntimeError("Checks require normal Python mode")
sys.path.insert(0, "scripts")
import replay_bench

read = analyze.read
check = analyze.check
raw = read("hist01/raw.jsonl")
samples = read("hist01/pairs.jsonl") + read("v2/pairs.jsonl")
plan = json.loads(Path("plan.json").read_text())
result = replay_bench.report(samples, manifest=plan)
check(result == json.loads(Path("verdict.json").read_text()), "verdict mismatch")
check(len(samples) == 80 and len(result["groups"]) == 8, "incomplete matrix")
for cmd in [["v2/verify.py", "."], ["testdata/trace/verify.py", "hist01/raw.jsonl"]]:
    subprocess.run([sys.executable, "-B", *cmd], check=True)
analyze.out, rows = analyze.analyze(raw)
analyze.check_set(raw)
check(analyze.out == json.loads(Path("resources.json").read_text()), "resource summary mismatch")
out = io.StringIO()
writer = csv.DictWriter(out, fieldnames=rows[0].keys(), lineterminator="\n")
writer.writeheader()
writer.writerows(rows)
check(Path("rounds.csv").read_text() == out.getvalue(), "round summary mismatch")
for label in ("script", "cgroup", "src", "fixture", "trace"):
    name = dict(script="run.py", cgroup="cgroup.sh", src="original.go.txt", fixture="compile.py", trace="trace/prepare.py")[label]
    check(analyze.digest("testdata/" + name) == json.loads(Path("spec.json").read_text())["observer"][label], name)
for name in ("batch", "ordinary", "research"):
    req = json.loads(Path(name+"-request.json").read_text())
    check(req["expected"] == json.loads(Path("universe.json").read_text()), "pool mismatch")
    for key,path in [("input.json","input.json"),("sql.sha","checks/sql.sha"),("supplement/dual.json","testdata/supplement/dual.json")]:
        check(req["hashes"][key] == analyze.digest(path), path)
    check(req["hashes"]["universe"] == req["expected"]["pool_digest"], name)
    check(req["hashes"]["supplement/anchors.json"]+"  anchors.json" in Path("testdata/supplement/proof.sha256").read_text().splitlines(), name)
check(Path("checks/sql.sha").read_bytes() == Path("checks/sql-end.sha").read_bytes(), "source changed")
check(sum(r["reports"] for r in raw) == 154, "unexpected task count")
check(all(r["db_storage"]["after"]["raw"] == 0 for r in raw), "retained payload")
for r in raw:
    name = r["db_tag"].rsplit("_", 1)[0]
    log = Path("hist01",name+".log").read_text()
    originals = [json.loads(s[14:]) for s in log.splitlines() if s.startswith("REPLAY_SAMPLE ")]
    matches = [s for s in originals if s["pair"] == r["pair"]]
    check(len(matches)==1 and all(r[k]==v for k,v in matches[0].items()), name+" sample mismatch")
check(result["passed"], result["failures"])
print("Verified 80 paired records, 8 warmups, 154 service reports and",sum(r["db_samples"] for r in raw),"cgroup readings.")
