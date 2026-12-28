#!/bin/bash
set -euo pipefail
test "$PWD" = "$E"
candidate=0630438680f2b79cf29eb7f9d5bbac037af48dd6
test "$(shasum -a 256 v2/formal-v2.jsonl | cut -d' ' -f1)" = 5ddcb5e5c702c12c789ced5a65e00f1bc83cfd0351859f36e814ad4f72e7a617
for phase in formal increment; do
  test ! -e "$phase.log"
  python3 -B -u trial.py "$phase" "$phase" > "$phase.log" 2>&1
  grep -q " COMPLETE $phase$" "$phase.log"
  files=("$phase/pairs.jsonl")
  if [[ "$phase" = formal ]];then files+=(v2/formal-v2.jsonl);fi
  rc=0
  python3 -B "$T/scripts/replay_history.py" "--$phase-v4" "$candidate" "$phase.json" "${files[@]}" >"$phase/verdict.json" || rc=$?
  python3 -B - "$phase" "$rc" <<'PY'
import json,sys
phase=sys.argv[1]
r=json.load(open(phase+'/verdict.json'))
print(phase,'exit',sys.argv[2],r['status'],r['failures'],r.get('uncertain'))
assert len(r['groups'])==(8 if phase=='formal' else 6)
PY
done
