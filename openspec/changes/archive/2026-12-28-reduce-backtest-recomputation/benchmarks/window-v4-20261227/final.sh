set -euo pipefail
plan=$1
expected=$2
tag=$3
test "$(shasum -a 256 "$plan" | awk '{print $1}')" = "$expected"
python3 -B - "$plan" <<'PY'
import json, sys
from run import HERE, ROOT, sha
plan = json.load(open(sys.argv[1]))
assert all(sha(HERE/path)==sha256 for path,sha256 in plan['inputs'].items())
assert all(sha(ROOT/v/"worker.test")==sha256 for v,sha256 in plan['files'].items())
assert sha(ROOT/"candidate/source.json")==plan['candidate']
PY
export READ_PAIRS=5
python3 -B -u run.py "$tag" stock/ordinary/cold stock/ordinary/warm date/ordinary/cold date/ordinary/warm stock/research/cold stock/research/warm date/research/cold date/research/warm stock/batch/cold stock/batch/warm date/batch/cold date/batch/warm >"$tag.log" 2>&1
python3 -B "$PYTHONPATH/replay_read_bench.py" "$plan" "$tag/pairs.jsonl" > "$tag/verdict.json"
