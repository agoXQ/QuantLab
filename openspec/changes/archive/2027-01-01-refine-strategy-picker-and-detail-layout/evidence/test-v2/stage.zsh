set -eo pipefail
E=/Users/agoxq/Documents/Project/QuantLab/openspec/changes/refine-strategy-picker-and-detail-layout/evidence/test-v2
cd /Users/agoxq/.devflow/worktrees/ql-picker-0101/test-1901-stage
S=c10044d9aeeca266b3ebf71a53992cda880c4157
P=1977399120d4c0d9ac67a53a9546f9cdfd2c8c24
D=399d53e5f10e828b2f790f39dfc79b05cc4b0dbd
diffDigest(){ git diff --no-ext-diff --no-textconv --binary --full-index "$@" | shasum -a 256 |cut -d' ' -f1; }
{
git merge-base --is-ancestor "$D" "$P"
git merge-base --is-ancestor "$D" "$S"
git diff --cached --check
git diff --cached --stat "$P"
echo 'P to staged, D to S, S to staged, D to P'
for x in "$P" "$S"; do y=$S; if [ "$x" = "$S" ]; then y=$P;fi
a=$(diffDigest --cached "$x")
b=$(diffDigest "$D" "$y")
echo "$a $b"; test "$a" = "$b"
done
node -v; npm -v;shasum -a 256 package-lock.json
} |tee "$E/merge.txt"
npm ci --offline --no-audit --no-fund >"$E/stage-ci.log" 2>&1
export VITE_FORWARD_ENABLED=true QUANTLAB_BROWSER_URL=http://127.0.0.1:5317
node node_modules/vite/bin/vite.js --host 127.0.0.1 --port 5317 --strictPort >"$E/stage-vite.log" 2>&1 &
pid=$!
trap 'kill "$pid" 2>/dev/null || true' EXIT
curl -fsS --retry 8 --retry-connrefused --retry-delay 1 "$QUANTLAB_BROWSER_URL" >/dev/null
node scripts/panel-alignment.browser.mjs > "$E/stage-panel.log" 2>&1
tail -8 "$E/stage-panel.log"
node scripts/strategy-review.browser.mjs picker-lifecycle layout row-returns trend-view diff-summary diff-layout > "$E/stage-strategy.log" 2>&1
tail -8 "$E/stage-strategy.log"
git diff --exit-code
git ls-files --others --exclude-standard
