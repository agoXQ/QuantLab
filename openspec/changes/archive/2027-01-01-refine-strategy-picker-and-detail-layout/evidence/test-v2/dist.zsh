set -eo pipefail
E=/Users/agoxq/Documents/Project/QuantLab/openspec/changes/refine-strategy-picker-and-detail-layout/evidence/test-v2
cd /Users/agoxq/.devflow/worktrees/ql-picker-0101/test-1901-retest
export QUANTLAB_BROWSER_URL=http://127.0.0.1:5319
node scripts/strategy-review.browser.mjs 1.1 1.2 1.3 layout layout-grid layout-stress picker-lifecycle row-returns trend-view trend-scope trend-retry trend-denied partial-counts compare-report directory-limit deep-link old-version-backtest diff-entry diff-pair diff-summary diff-plan diff-text diff-refresh diff-layout diff-retry diff-touch > "$E/dist-review.log" 2>&1
tail -9 "$E/dist-review.log"
node scripts/panel-alignment.browser.mjs > "$E/dist-panel.log" 2>&1
tail -9 "$E/dist-panel.log"
(cd dist && shasum -a 256 -c "$E/dist.sha256") > "$E/dist-post.log"
