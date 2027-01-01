# Test 01 · 命令与运行目录

本记录用于复验。原始日志和导出目录须保留。复跑使用全新导出和独立证据目录，替换以下路径、端口和 overlay 中的绝对路径。Git 试合和导出输入见同目录 b/f 的 status、plan、stage、freeze、export 文件。对应 .out 为启动器回执。校验依赖和归档内容可用 python3 verify.py。

## 隔离依赖

本机 Docker postgres:16.16 临时库，端口 127.0.0.1:54978，独立 ql_trend_test、ql_ingest_test、tdx_drill_ingest。测试后已停。前端用本机 Vite 在测试导出提供 5289，在构建导出预览 dist 使用 5290，原版对照 5292。VITE_FORWARD_ENABLED=true。浏览器使用测试账号和模拟列表，网关联调与旧客户端对照脚本按文件指定的路由转至 httptest 服务。Go overlay 只增加测试文件。后端先导出 benchmark.json 给前端契约用例。

## B 后端测试

```sh
cd /Users/agoxq/.devflow/worktrees/ql-trend-0101/test-01/b-c85d8002-test
set -eo pipefail
export E=/Users/agoxq/Documents/Project/QuantLab/openspec/changes/link-strategy-trend-to-backtests/evidence/test-01
export TREND_TEST_DSN='postgres://postgres@127.0.0.1:54978/ql_trend_test?sslmode=disable'
export MARKET_INGEST_TEST_DSN='postgres://postgres@127.0.0.1:54978/ql_ingest_test?sslmode=disable'
export MARKET_DRILL_TEST_DSN='postgres://postgres@127.0.0.1:54978/tdx_drill_ingest?sslmode=disable'
export TREND_CONTRACT_OUT=/Users/agoxq/Documents/Project/QuantLab/openspec/changes/link-strategy-trend-to-backtests/evidence/test-01/benchmark.json

go test -p 4 -count=1 ./app/backtest/... ./app/gateway/... ./cmd/market-backfill/... >$E/b-unit.log 2>&1 || { grep -E 'FAIL|\.go:[0-9]+:' $E/b-unit.log |head -15;exit 1; }
go test -count=1 -v ./app/market/infrastructure/postgres/market_ingest -run 'TestHistoricalDayReplacementIsAtomic|TestDailyPublication|TestExpandedDaily' >$E/b-market.log 2>&1
go test -count=1 -v ./app/backtest/infrastructure/marketdata -run 'TestBenchmark|TestIndexCoverage' >$E/b-sql.log 2>&1
go vet -p 4 ./app/backtest/... ./app/gateway/... >$E/b-vet.log 2>&1
go test -race -p 3 -count=1 ./app/backtest/internal/logic ./app/backtest/infrastructure/marketdata ./app/gateway/interfaces/handler -run 'Trend|Benchmark|IndexCoverage|Board' >$E/b-race.log 2>&1;tail -4 $E/b-race.log
```

## B 构建

```sh
cd /Users/agoxq/.devflow/worktrees/ql-trend-0101/test-01/b-c85d8002-build
set -eo pipefail
export E=/Users/agoxq/Documents/Project/QuantLab/openspec/changes/link-strategy-trend-to-backtests/evidence/test-01 CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOMAXPROCS=2
mkdir artifacts
for svc in backtest gateway; do
 go build -p 2 -trimpath -ldflags='-s -w' -o artifacts/$svc ./app/$svc >>$E/b-build.log 2>&1
 file artifacts/$svc |tee -a $E/b-build.log
done
COPYFILE_DISABLE=1 tar -czf ../trend-c85d8002.tar.gz -C artifacts backtest gateway
shasum -a 256 artifacts/{backtest,gateway} ../trend-c85d8002.tar.gz|tee $E/b-artifact.sha256
```

## F 测试和枚举

```sh
cd /Users/agoxq/.devflow/worktrees/ql-trend-0101/test-01/f-7269807a-test-02
set -eo pipefail
export E=/Users/agoxq/Documents/Project/QuantLab/openspec/changes/link-strategy-trend-to-backtests/evidence/test-01 VITE_FORWARD_ENABLED=true QUANTLAB_BROWSER_URL=http://127.0.0.1:5289 COMMUNITY_BASE_URL=http://127.0.0.1:5289 TREND_CONTRACT=/Users/agoxq/Documents/Project/QuantLab/openspec/changes/link-strategy-trend-to-backtests/evidence/test-01/benchmark.json TREND_SHOTS=/Users/agoxq/Documents/Project/QuantLab/openspec/changes/link-strategy-trend-to-backtests/evidence/test-01/screenshot-

npm ci --offline --no-audit --no-fund >$E/f-install.log 2>&1
npm run build >$E/f-test-build.log 2>&1 || { tail -15 $E/f-test-build.log;exit 1; }
node --test scripts/*.test.mjs >$E/f-unit.log 2>&1 || { tail -18 $E/f-unit.log;exit 1; }; tail -8 $E/f-unit.log
npm run lint >$E/f-lint.log 2>&1 || { tail -14 $E/f-lint.log;exit 1; }
node $E/oracle.mjs |tee $E/oracle.log
```

## F 构建

```sh
cd /Users/agoxq/.devflow/worktrees/ql-trend-0101/test-01/f-7269807a-build
set -eo pipefail
export E=/Users/agoxq/Documents/Project/QuantLab/openspec/changes/link-strategy-trend-to-backtests/evidence/test-01 VITE_FORWARD_ENABLED=true QUANTLAB_BROWSER_URL=http://127.0.0.1:5289 COMMUNITY_BASE_URL=http://127.0.0.1:5289 TREND_CONTRACT=/Users/agoxq/Documents/Project/QuantLab/openspec/changes/link-strategy-trend-to-backtests/evidence/test-01/benchmark.json TREND_SHOTS=/Users/agoxq/Documents/Project/QuantLab/openspec/changes/link-strategy-trend-to-backtests/evidence/test-01/screenshot-

npm ci --offline --no-audit --no-fund >$E/f-build-ci.log 2>&1
npm run build >$E/f-build.log 2>&1 || { tail -12 $E/f-build.log;exit 1; }
COPYFILE_DISABLE=1 tar -czf ../trend-7269807a.tar.gz -C dist .
shasum -a 256 ../trend-7269807a.tar.gz |tee $E/f-artifact.sha256
```

## T 浏览器

```sh
cd /Users/agoxq/.devflow/worktrees/ql-trend-0101/test-01/f-7269807a-test-02
set -e
export E=/Users/agoxq/Documents/Project/QuantLab/openspec/changes/link-strategy-trend-to-backtests/evidence/test-01 VITE_FORWARD_ENABLED=true QUANTLAB_BROWSER_URL=http://127.0.0.1:5289 COMMUNITY_BASE_URL=http://127.0.0.1:5289 TREND_CONTRACT=/Users/agoxq/Documents/Project/QuantLab/openspec/changes/link-strategy-trend-to-backtests/evidence/test-01/benchmark.json TREND_SHOTS=/Users/agoxq/Documents/Project/QuantLab/openspec/changes/link-strategy-trend-to-backtests/evidence/test-01/screenshot-

test -s "$TREND_CONTRACT"
node scripts/strategy-trend.browser.mjs >$E/f-trend.log 2>&1 || tail -16 $E/f-trend.log
node scripts/strategy-review.browser.mjs >$E/f-review.log 2>&1 || tail -16 $E/f-review.log
node scripts/boards.browser.mjs >$E/f-boards.log 2>&1 || { tail -14 $E/f-boards.log;exit 1; }
tail -6 $E/f-trend.log $E/f-review.log $E/f-boards.log
```

## J 联调

```sh
cd /Users/agoxq/.devflow/worktrees/ql-trend-0101/test-01/b-c85d8002-test
set -eo pipefail
export TREND_TEST_DSN='postgres://postgres@127.0.0.1:54978/ql_trend_test?sslmode=disable'
export MARKET_INGEST_TEST_DSN='postgres://postgres@127.0.0.1:54978/ql_ingest_test?sslmode=disable'
export MARKET_DRILL_TEST_DSN='postgres://postgres@127.0.0.1:54978/tdx_drill_ingest?sslmode=disable'
export TREND_CONTRACT_OUT=/Users/agoxq/Documents/Project/QuantLab/openspec/changes/link-strategy-trend-to-backtests/evidence/test-01/benchmark.json

export E=/Users/agoxq/Documents/Project/QuantLab/openspec/changes/link-strategy-trend-to-backtests/evidence/test-01 VITE_FORWARD_ENABLED=true QUANTLAB_BROWSER_URL=http://127.0.0.1:5289 COMMUNITY_BASE_URL=http://127.0.0.1:5289 TREND_CONTRACT=/Users/agoxq/Documents/Project/QuantLab/openspec/changes/link-strategy-trend-to-backtests/evidence/test-01/benchmark.json TREND_SHOTS=/Users/agoxq/Documents/Project/QuantLab/openspec/changes/link-strategy-trend-to-backtests/evidence/test-01/screenshot-

export LIVE_JS=$E/joined.mjs GOMAXPROCS=2
go test -p 2 -count=1 -overlay "$E/overlay.json" -v -timeout 150s ./app/gateway/interfaces/handler -run '^TestTrendJoined$' >"$E/joined.log" 2>&1 || { tail -18 $E/joined.log;exit 1; }
tail -4 $E/joined.log
```

## 原版 Web 对照

```sh
cd /Users/agoxq/.devflow/worktrees/ql-trend-0101/QuantLab-FE
set -eo pipefail
export E=/Users/agoxq/Documents/Project/QuantLab/openspec/changes/link-strategy-trend-to-backtests/evidence/test-01 VITE_FORWARD_ENABLED=true
mkdir /Users/agoxq/.devflow/worktrees/ql-trend-0101/test-01/control-7d624ab0
git archive 7d624ab0169e95398eae6de1acb94d8124d05836 | tar -x -C /Users/agoxq/.devflow/worktrees/ql-trend-0101/test-01/control-7d624ab0
cd /Users/agoxq/.devflow/worktrees/ql-trend-0101/test-01/control-7d624ab0
shasum -a 256 package-lock.json >$E/control.log
npm ci --offline --no-audit --no-fund >>$E/control.log 2>&1
npm run dev -- --host 127.0.0.1 --port 5292 --strictPort
```

## 原版网关对照

```sh
cd /Users/agoxq/.devflow/worktrees/ql-trend-0101/QuantLab
set -eo pipefail
mkdir /Users/agoxq/.devflow/worktrees/ql-trend-0101/test-01/control-c4e49443
git archive c4e49443290cf80222bcc446f8daaf26d8737269 | tar -x -C /Users/agoxq/.devflow/worktrees/ql-trend-0101/test-01/control-c4e49443
cd /Users/agoxq/.devflow/worktrees/ql-trend-0101/test-01/control-c4e49443
go test -p 3 -count=1 ./app/gateway/interfaces/handler -run 'Test.*Backtest' >/Users/agoxq/Documents/Project/QuantLab/openspec/changes/link-strategy-trend-to-backtests/evidence/test-01/control-gateway.log 2>&1; tail -3 /Users/agoxq/Documents/Project/QuantLab/openspec/changes/link-strategy-trend-to-backtests/evidence/test-01/control-gateway.log
```

## L 旧端交叉

```sh
cd /Users/agoxq/.devflow/worktrees/ql-trend-0101/test-01/b-c85d8002-test
set -eo pipefail
export E=/Users/agoxq/Documents/Project/QuantLab/openspec/changes/link-strategy-trend-to-backtests/evidence/test-01 LIVE_JS=/Users/agoxq/Documents/Project/QuantLab/openspec/changes/link-strategy-trend-to-backtests/evidence/test-01/legacy.mjs QUANTLAB_BROWSER_URL=http://127.0.0.1:5292 GIN_MODE=release
for k in btest11 oldB11;do
  if [ "$k" = oldB11 ];then cd /Users/agoxq/.devflow/worktrees/ql-trend-0101/test-01/control-c4e49443;fi
  go test -count=1 -p 3 -overlay "$E/$k.json" -v -timeout 60s ./app/gateway/interfaces/handler -run '^TestControlClient$' >"$E/legacy-$k.log" 2>&1 || { tail -18 "$E/legacy-$k.log";exit 1; }
  tail -3 "$E/legacy-$k.log"
done
diff <(grep -o 'PASS old client.*' "$E/legacy-btest11.log") <(grep -o 'PASS old client.*' "$E/legacy-oldB11.log")
```

## P 性能

```sh
cd /Users/agoxq/.devflow/worktrees/ql-trend-0101/test-01/f-7269807a-test-02
set -eo pipefail
export E=/Users/agoxq/Documents/Project/QuantLab/openspec/changes/link-strategy-trend-to-backtests/evidence/test-01
for mode in original strategy index;do
  (unset TREND_ORIGINAL TREND_ONLY
   export QUANTLAB_BROWSER_URL=http://127.0.0.1:5289
   if [ "$mode" = original ];then export TREND_ORIGINAL=1 QUANTLAB_BROWSER_URL=http://127.0.0.1:5292;fi
   if [ "$mode" = strategy ];then export TREND_ONLY=1;fi
   node --test --test-name-pattern='^5[.]1-' scripts/strategy-trend.browser.mjs >$E/perf-$mode.log 2>&1 || { tail -18 $E/perf-$mode.log;exit 1; }
   tail -7 $E/perf-$mode.log)
done
```

## N 小屏

```sh
cd /Users/agoxq/Documents/Project/QuantLab
cd /Users/agoxq/Documents/Project/QuantLab/openspec/changes/link-strategy-trend-to-backtests/evidence/test-01; QUANTLAB_BROWSER_URL=http://127.0.0.1:5290 node narrow.mjs > narrow.log 2>&1; flag=$?; tail -18 narrow.log; exit $flag
```

联调的构建版使用相同 overlay，将 QUANTLAB_BROWSER_URL 设为 http://127.0.0.1:5290，输出写到 joined-dist.log。额外边界用同一预览运行 QUANTLAB_BROWSER_URL=http://127.0.0.1:5290 node edge.mjs 。首次独立枚举用 node oracle-first.mjs，可重现首次断言。T 组首两份日志须分别核对 pass、fail、cancelled 和 skipped，最终命令退出码不能代表前两组。
