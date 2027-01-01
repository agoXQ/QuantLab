# 2027-01-01 · 运行记录

在绑定工作树 /Users/agoxq/.devflow/worktrees/ql-strategy-cards-0101/QuantLab-FE 启动。实际命令如下，T 与 B 分别是从同一冻结提交首次导出的测试和构建目录。复跑须使用新导出与新证据目录，避免覆盖本次证据。静态检查退出码均为 0，tsc 成功时日志为空。两个导出在安装前逐文件比较无差异。测试目录仅在构建成功后引用构建目录 dist 以执行产物断言。

```bash
set -eo pipefail
E=/Users/agoxq/Documents/Project/QuantLab/openspec/changes/streamline-strategy-cards-and-detail/evidence/test-v1
T=/Users/agoxq/.devflow/worktrees/ql-strategy-cards-0101/validation-1609-test
B=/Users/agoxq/.devflow/worktrees/ql-strategy-cards-0101/validation-1609-build
test "$(git rev-parse 399d53e5f10e828b2f790f39dfc79b05cc4b0dbd^{tree})" = "$(git rev-parse HEAD^{tree})"
diff -qr "$T" "$B"
(node -v; npm -v; shasum -a 256 "$B/package-lock.json" "$T/package-lock.json"; git show -s --format='%H %P %T' 399d53e5f10e828b2f790f39dfc79b05cc4b0dbd) |tee "$E/versions.log"
(
cd "$B"
npm ci --offline --no-audit --no-fund > "$E/ci-build.log" 2>&1
VITE_FORWARD_ENABLED=true npm run build > "$E/build.log" 2>&1
find dist -type f |LC_ALL=C sort |while read -r f; do shasum -a 256 "$f"; done > "$E/dist.sha256"
shasum -a 256 "$E/dist.sha256"
SQL_TEST_DIST=1 node scripts/sql-console.browser.mjs > "$E/sql.log" 2>&1
) &
bp=$!
cd "$T"
npm ci --offline --no-audit --no-fund > "$E/ci-test.log" 2>&1
npm run lint > "$E/lint.log" 2>&1
node node_modules/typescript/bin/tsc -b > "$E/tsc.log" 2>&1
wait "$bp"
ln -s "$B/dist" "$T/dist"
node --test scripts/*.test.mjs > "$E/unit.log" 2>&1
tail -8 "$E/unit.log"
VITE_FORWARD_ENABLED=true node node_modules/vite/bin/vite.js --host 127.0.0.1 --port 5278 --strictPort > "$E/vite.log" 2>&1 &
dev=$!
trap 'kill "$dev"' EXIT
sleep 2
QUANTLAB_BROWSER_URL=http://127.0.0.1:5278 node --test --test-concurrency=2 scripts/{strategy-version,strategy-entry,formula-profile,screen-feedback,research,research-acceptance,research-language,training-records,deletion,settlement,strategy-review}.browser.mjs > "$E/regression.log" 2>&1
tail -8 "$E/regression.log"
```

## 构建包复测

沿用上面的目录变量。在独立会话启动预览，复测结束后已停止。

```bash
cd "$B"; node node_modules/vite/bin/vite.js preview --host 127.0.0.1 --port 5281 --strictPort
```

两个独立测试进程分别执行以下两组命令。前者覆盖产品用例及全站响应式回归，后者使用[独立数据与断言](acceptance.mjs)。依赖 Vite 源码导入的用例在 5278 上执行。

```bash
cd "$T"
export QUANTLAB_BROWSER_URL=http://127.0.0.1:5281
REVIEW_SHOTS="$E/web-" node scripts/strategy-review.browser.mjs 1.1 1.2 1.3 2.1 2.2 2.3 3.1 3.2 3.3 3.4 layout directory-limit report-error historical-run deep-link share-conflicts double-submit partial-counts old-version-backtest no-version-and-retry community-sharing list-state verified-share compare-report > "$E/dist-review.log" 2>&1
tail -9 "$E/dist-review.log"
TEST_URL="$QUANTLAB_BROWSER_URL" node scripts/unified.browser.mjs > "$E/unified.log" 2>&1
tail -2 "$E/unified.log"
```

```bash
cd "$T"
node "$E/acceptance.mjs" > "$E/acceptance.log" 2>&1
tail -8 "$E/acceptance.log"
```

产物复核，在 B 运行 shasum -a 256 -c "$E/dist.sha256"，123 个文件全部匹配，find dist -type f 计数 123。构建清单 SHA-256 为 c1ad8ae0e46cb6bd17393a04f562ed0725e2fe4e9c89bd5da6d1139e39bce65b。
