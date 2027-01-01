set -eo pipefail
E=/Users/agoxq/Documents/Project/QuantLab/openspec/changes/refine-strategy-picker-and-detail-layout/evidence/test-v2
T=/Users/agoxq/.devflow/worktrees/ql-picker-0101/test-1901-retest
B=/Users/agoxq/.devflow/worktrees/ql-picker-0101/test-1901-build
/Users/agoxq/Documents/Project/AiNativeDevFlow/bin/devflow release --root . --change refine-strategy-picker-and-detail-layout --change-root /Users/agoxq/Documents/Project/QuantLab --json --action export --input "$E/export-test.json" --release d030ec9cf42afab182202f96df83cb7dfb139ded31cedb1d434888cad6822c70 --path /Users/agoxq/.devflow/worktrees/ql-picker-0101/test-1901-retest |tee "$E/out-export-retest.json" |tail -c 570
echo
python3 - "$E" <<'PY'
import json,sys,pathlib
b,t=[json.loads((pathlib.Path(sys.argv[1])/('out-export-'+n+'.json')).read_text()) for n in ['build','retest']]
assert all(b[k]==t[k] for k in ['commit','tree','releaseId']) and t['purpose']=='test'
PY
diff -qr -x node_modules -x dist -x tsconfig.tsbuildinfo "$T" "$B"
cd "$T"
(cd "$B/dist" && shasum -a 256 -c "$E/dist.sha256") > "$E/dist-check.log"
shasum -a 256 package-lock.json | tee "$E/retest-lock.log"
ln -s "$B/dist" "$T/dist"
export VITE_FORWARD_ENABLED=true
npm ci --offline --no-audit --no-fund >"$E/ci-retest.log" 2>&1
npm run lint >"$E/lint-retest.log" 2>&1
node_modules/.bin/tsc -b >"$E/tsc-retest.log" 2>&1
node --test scripts/*.test.mjs > "$E/unit-retest.log" 2>&1
tail -8 "$E/unit-retest.log"

export QUANTLAB_BROWSER_URL=http://127.0.0.1:5318
node node_modules/vite/bin/vite.js --host 127.0.0.1 --port 5318 --strictPort > "$E/dev.log" 2>&1 &
pid=$!
trap 'kill "$pid" 2>/dev/null || true' EXIT
curl -fsS --retry 10 --retry-delay 1 --retry-connrefused "$QUANTLAB_BROWSER_URL" >/dev/null
node --test --test-concurrency=3 scripts/{strategy-version,strategy-entry,formula-profile,screen-feedback,research,research-acceptance,research-language,training-records,deletion,settlement,strategy-review,panel-alignment}.browser.mjs > "$E/regression.log" 2>&1
tail -9 "$E/regression.log";date
