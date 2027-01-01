set -eo pipefail
E=/Users/agoxq/Documents/Project/QuantLab/openspec/changes/refine-strategy-picker-and-detail-layout/evidence/test-v2
T=/Users/agoxq/.devflow/worktrees/ql-picker-0101/test-1901-test
B=/Users/agoxq/.devflow/worktrees/ql-picker-0101/test-1901-build
export VITE_FORWARD_ENABLED=true
{
date;node -v; npm -v;sw_vers
shasum -a 256 "$T/package-lock.json" "$B/package-lock.json"
for w in "$T" "$B"; do
test "$(shasum -a 256 "$w/package-lock.json"|cut -d' ' -f1)" = "0d38f6305b3baf52f5d7d1c94d44eb63d7951d6c4587683a2ecfd4239cb2f0d9"
done
} |tee "$E/versions.log"
(
cd "$B"
npm ci --offline --no-audit --no-fund >"$E/ci-build.log" 2>&1
npm run build >"$E/build.log" 2>&1
test -s dist/index.html
(cd dist && find . -type f |LC_ALL=C sort |while read -r f;do shasum -a 256 "$f";done) > "$E/dist.sha256"
shasum -a 256 "$E/dist.sha256"
tail -8 "$E/build.log"
) &
build=$!
cd "$T"
npm ci --offline --no-audit --no-fund >"$E/ci-test.log" 2>&1
npm run lint >"$E/lint.log" 2>&1
node_modules/.bin/tsc -b >"$E/tsc.log" 2>&1
node --test scripts/*.test.mjs > "$E/unit.log" 2>&1
tail -8 "$E/unit.log"
wait "$build"
export QUANTLAB_BROWSER_URL=http://127.0.0.1:5318
node node_modules/vite/bin/vite.js --host 127.0.0.1 --port 5318 --strictPort > "$E/dev.log" 2>&1 &
pid=$!
trap 'kill "$pid" 2>/dev/null || true' EXIT
curl -fsS --retry 10 --retry-delay 1 --retry-connrefused "$QUANTLAB_BROWSER_URL" >/dev/null
node --test --test-concurrency=3 scripts/{strategy-version,strategy-entry,formula-profile,screen-feedback,research,research-acceptance,research-language,training-records,deletion,settlement,strategy-review,panel-alignment}.browser.mjs > "$E/regression.log" 2>&1
tail -9 "$E/regression.log";date
