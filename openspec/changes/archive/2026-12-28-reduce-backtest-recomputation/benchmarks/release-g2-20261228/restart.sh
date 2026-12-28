#!/bin/bash
set -euo pipefail
test "$PWD" = "$E"
test "$(wc -l <formal/pairs.jsonl)" -eq 50
# The first attempt aborted in pair 1 of the last group. Keep it intact.
test ! -e warmretry.log
python3 -B -u trial.py formal warmretry batch/warm >warmretry.log 2>&1
mkdir accepted
cat formal/pairs.jsonl warmretry/pairs.jsonl >accepted/pairs.jsonl
python3 -B - <<'PY'
from audit import *
trial=list(rows('formal/raw.jsonl'))
assert len(trial)==57 and trial[-1]['sampling_issues']==['sampling gap']
assert all(r['workload']=='batch' and r['state']=='warm' for r in trial[-3:])
assert not any(r['workload']=='batch' and r['state']=='warm' for r in trial[:-3])
with open('accepted/raw.jsonl','x') as f:
    for r in trial[:-3]+list(rows("warmretry/raw.jsonl")): print(json.dumps(r,separators=(',',':'),sort_keys=True),file=f)
PY
python3 -B "$T/scripts/replay_history.py" --formal-v4 3172430f9b3f262324af8fe918dd8daffcce5bc0 formal.json accepted/pairs.jsonl v2/formal-v2.jsonl >accepted/verdict.json
echo 'full formal pass'
sed 's/for phase in formal increment/for phase in increment/' run-all.sh |bash
