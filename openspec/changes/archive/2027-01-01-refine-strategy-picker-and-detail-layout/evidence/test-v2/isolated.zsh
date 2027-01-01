set -eo pipefail
E=/Users/agoxq/Documents/Project/QuantLab/openspec/changes/refine-strategy-picker-and-detail-layout/evidence/test-v2
cd /Users/agoxq/.devflow/worktrees/ql-picker-0101/test-1901-retest
export VITE_FORWARD_ENABLED=true
export QUANTLAB_BROWSER_URL=http://127.0.0.1:5320
node node_modules/vite/bin/vite.js --host 127.0.0.1 --port 5320 --strictPort > "$E/perf-vite.log" 2>&1 &
pid=$!
trap 'kill "$pid" 2>/dev/null || true' EXIT
curl -fsS --retry 10 --retry-delay 1 --retry-connrefused "$QUANTLAB_BROWSER_URL" >/dev/null

node scripts/research.browser.mjs performance > "$E/isolated.log" 2>&1
tail -12 "$E/isolated.log"
node --test scripts/research.browser.mjs > "$E/research-final.log" 2>&1
tail -10 "$E/research-final.log"
