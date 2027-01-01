# 验证命令

在对应仓库的独立 test 或 build 导出根目录用 zsh 执行。E 和 EVIDENCE 都指向本目录的绝对路径。每项记录单独保存，路径变化时重新生成 overlay 映射。测试用本地临时 PostgreSQL 16，连接通过环境变量注入。业务库为空，pg_stat_statements 只在临时容器启用。FORWARD_TEST_DSN 和 FORWARD_SCALE_DSN 指向该容器 postgres 库，另备空库 boards_test 与 community_test。GOMEMLIMIT 为 1800MiB。禁止指向共享数据库。

两份前端导出各执行一次 npm ci --offline --no-audit --no-fund。仅测试导出执行 VITE_FORWARD_ENABLED=true node node_modules/vite/bin/vite.js --host 127.0.0.1 --port 5294 --strictPort。QUANTLAB_BROWSER_URL 和 COMMUNITY_BASE_URL 均为 http://127.0.0.1:5294，FORWARD_BROWSER_TEST 指向前端测试目录的 scripts/forward-live.browser.mjs。浏览器夹具提供身份、策略和交易日历。主服务的浏览器联测经过 HTTP、签名 gRPC 和本地 PostgreSQL。补充用例用 Go overlay 或 Node 标准输入装载，未改候选源码。

## 后端测试

```sh
# unit
export QL_TEST_PG="$FORWARD_TEST_DSN"
go test -count=1 -v ./app/backtest/application/forward ./app/backtest/interfaces/forwardrpc ./app/backtest/migrations ./pkg/forwardissue
go test -count=1 -v ./app/backtest/internal/svc ./app/gateway/interfaces/handler -run '^TestForward' -skip '^TestForwardHistoryMarketScale$'

# migrate
QL_TEST_PG="$FORWARD_TEST_DSN" go test -count=1 -v ./app/backtest/migrations

# extra
go test -count=3 -overlay="$E/extra.json" -vet=off -v ./app/backtest/application/forward -run '^TestAcceptance(Publish|Deadline|Owner)$'

# flow
go test -count=1 -overlay="$E/flow.json" -vet=off -v ./app/backtest/application/forward -run '^TestAcceptanceSeasonReplay$'

# tick
go test -count=1 -overlay="$E/tick.json" -vet=off -v ./app/backtest/application/forward -run '^TestTickAcceptance$'

# live
go test -count=1 -v ./app/gateway/interfaces/handler -run '^TestForwardHTTP$'

# race
go test -race -count=4 -v ./app/backtest/application/forward -run 'Test(Tracking|Monthly|AdminSeason|SeasonClosure)'

# scale
go test -count=1 -v ./app/backtest/internal/svc -run '^TestForwardHistoryMarketScale$'

# vet
go vet ./app/backtest/application/forward ./app/backtest/internal/svc ./app/backtest/interfaces/forwardrpc ./app/gateway/interfaces/handler ./app/backtest/migrations ./pkg/forwardissue

# load
go test -count=1 -overlay="$E/load.json" -vet=off -timeout 22m -v ./app/backtest/application/forward -run '^TestAcceptanceLoad$'

# http
go test -count=1 -overlay="$E/http.json" -vet=off -timeout 22m -v ./app/gateway/interfaces/handler -run '^TestHTTPDistribution$'

# community
export COMMUNITY_TEST_FE=/Users/agoxq/.devflow/validation/forward-0101-2130/f-test BOARDS_TEST_FE=/Users/agoxq/.devflow/validation/forward-0101-2130/f-test
base="${FORWARD_TEST_DSN%/*}"
export COMMUNITY_TEST_DSN="$base/community_test?sslmode=disable" BOARDS_TEST_DSN="$base/boards_test?sslmode=disable"
go test -count=1 -v ./app/gateway/interfaces/handler -run 'TestBoardShared|TestCommunityReactionsBrowser'
go test -count=1 ./app/community/...

# neighbors
export COMMUNITY_TEST_FE=/Users/agoxq/.devflow/validation/forward-0101-2130/f-test BOARDS_TEST_FE=/Users/agoxq/.devflow/validation/forward-0101-2130/f-test
base="${FORWARD_TEST_DSN%/*}"
export COMMUNITY_TEST_DSN="$base/community_test?sslmode=disable" BOARDS_TEST_DSN="$base/boards_test?sslmode=disable"
go test -count=1 -v ./app/gateway/interfaces/handler ./app/user/internal/server -run 'Test(Community|Board|Admin|Password|Login|Session)'
go test -count=1 -v ./app/market/internal/server ./app/training/infrastructure/formula ./app/community/tests -run 'TestBoard|TestCommunity'
```

## 前端测试

```sh
# browser
node --test scripts/forward{,-tracking}.browser.mjs

# viewport
(sed '/^test(/,$d' scripts/forward-tracking.browser.mjs; cat "$E/viewport.mjs") | node --input-type=module

# boundary
(sed '/^test(/,$d' scripts/forward-tracking.browser.mjs; cat "$E/boundary.mjs") | node --input-type=module

# frontend
node_modules/.bin/eslint src/features/forward src/pages/Admin.tsx src/App.tsx src/components/AppLayout.tsx scripts/forward{,-live,-tracking}.browser.mjs
node scripts/password-reset.browser.mjs
node scripts/boards.browser.mjs

# boards
node scripts/boards.tags.mjs
node scripts/boards.tools.mjs
node "$E/edges.mjs"
node "$E/quote.mjs"
node "$E/dialog.mjs"
npm run test:formula
node --test scripts/{screen-diagnostic,screen-navigation,screen-session,training-model,training-quote,personal-formulas}.test.mjs
```

## 后端构建

```sh
# build-go
export GOOS=linux GOARCH=amd64 CGO_ENABLED=0
for svc in gateway backtest; do
go build -trimpath -buildvcs=false -ldflags='-s -w' -o "../$svc" "./app/$svc"
file "../$svc"
shasum -a 256 "../$svc"
done
shasum -a 256 go.mod go.sum

```

## 前端构建

```sh
# build-web
VITE_FORWARD_ENABLED=true npm run build
node --test scripts/forward-config.test.mjs scripts/forward-history.test.mjs scripts/forward-web.test.mjs
find dist -type f -print0|LC_ALL=C sort -z|xargs -0 shasum -a 256 >"$E/dist.sha256"
shasum -a 256 "$E/dist.sha256" package-lock.json
```

## 主干走势及策略回归

后端另建空库 ql_trend_test，先生成网关响应，再由前端读取。

```sh
# trend
export TREND_TEST_DSN="${FORWARD_TEST_DSN%/*}/ql_trend_test?sslmode=disable" TREND_CONTRACT_OUT="$E/benchmark.json"
go test -count=1 -v ./app/backtest/infrastructure/marketdata ./app/backtest/internal/logic ./app/gateway/interfaces/handler -run '^Test(Trend|Benchmark|IndexCoverage)'
test -s "$TREND_CONTRACT_OUT"

# strategy
export TREND_CONTRACT="$E/benchmark.json"
test -s "$TREND_CONTRACT"
node scripts/strategy-trend.browser.mjs
node scripts/strategy-review.browser.mjs

# lint
npm run lint
node --test scripts/*.test.mjs
```

## 首期开放边界

calendar-days.tsv 仅含源站 SSE、daoshare 在 2027 年一季度每日日期与是否交易。仅在本轮隔离库回放。

```sh
go test -count=1 -overlay="$E/calendar.json" -vet=off -v ./app/backtest/application/forward -run '^TestAcceptanceCalendarReplay$'
```

## 构建预览和交付包

前端测试目录的全量 Node 测试包含 Vite preview。首次 lint 命令后直接测试缺少 dist。复验使用如下顺序。

```sh
VITE_FORWARD_ENABLED=true npm run build
test -s dist/index.html
npm run lint
node --test scripts/*.test.mjs
find dist -type f -print0|LC_ALL=C sort -z|xargs -0 shasum -a 256 >"$E/dist-test.sha256"
diff "$E/dist.sha256" "$E/dist-test.sha256"
```

独立构建目录执行上面的 build-go、build-web 后分别执行以下命令。脚本逐项核对构建日志及清单，封装后重新读包验证内容，包保存在本机对应构建导出根目录。

```sh
# b-build
python3 "$E/pack.py" b
# f-build
python3 "$E/pack.py" f
```
