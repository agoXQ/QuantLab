set -eu -o pipefail
root=$1
dir=$(pwd)
docker exec ql-load-e090262-20261226 createdb -U press edgecheck
export QL_TEST_PG="$(cat server)/edgecheck?sslmode=disable"
export COVERAGE_SCAN_TEST_DSN="$QL_TEST_PG"
for mode in ref stream; do
python3 -B - "$root" "$mode" <<'PY'
import json,sys
from pathlib import Path
p=Path(sys.argv[1])/'app/backtest/infrastructure/frozen/window_probe_test.go'
d=json.load(open(sys.argv[2]+'.json'))
d['Replace'][str(p)]=str(Path('window_probe_test.go').resolve())
Path(sys.argv[2]+'_guard.json').write_text(json.dumps(d))
PY
(cd "$root" && go test -overlay "$dir/${mode}_guard.json" -count=1 -v ./app/backtest/infrastructure/frozen ./app/backtest/application/backtest) >"${mode}_checks.log" 2>&1 || { tail -20 "${mode}_checks.log";exit 1; }
grep -E '^(ok|FAIL|--- (SKIP|FAIL)|--- PASS: TestWindowProbe)' "${mode}_checks.log" |head -30
done
