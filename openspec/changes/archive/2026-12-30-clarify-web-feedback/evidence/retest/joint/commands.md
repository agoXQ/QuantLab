# 兼容性复测步骤 · 新候选 246c9551

2026-12-30 · 上海时间 · macOS arm64 · Node 26.9.0 · npm 11.19.1 · Playwright 1.61.0 · Chromium · Go 1.25.0（模块内） · PostgreSQL 16.16

## 独立试合和来源

按[导出命令](export-command.txt)从新候选 `246c9551` 取源，只对临时副本叠加 `2958332f` 相对共同基线的补丁。先验证本轮已包含的两文件与股票目录版本完全一致，再从补丁排除这两个路径。检查反馈 39 个文件和股票目录余下 24 个文件的交集为零，逐一校验两个新导出的 Git 对象和实际内容。以前一次 `a5b3acb0` 加股票目录 26 个文件的临时副本为附加对照。先前副本只读，不取其测试结果。

复现时在新的独立临时根目录替换脚本中的绝对路径。将当前目录保存的 [4 个附加脚本](script-digests.txt)复制到临时根目录的 `fixtures/stock`，确保用于逐字节对照的前次试合源树位于临时根目录的 `joint/fe`。测试从新导出的 joint-final/fe 和 joint-final/be 执行。第二份前端副本只校验取源一致性，未再创建部署包。

## 运行条件

各终端从 joint-final 根目录执行下方相应块。PGROOT 为受限私有目录，已有专用 PostgreSQL 实例，仅开放 Unix 套接字。测试服务分别创建 62 行和 5,266 行临时表，绝不能指向其他数据库。浏览器连接两个回环 HTTP 端口，复现时替换为本次启动日志打印的端口。

```sh
export PGROOT=/private/tmp/ql-fb-retest-nhCYZZtv
set -eo pipefail
export GOPROXY=off GIN_MODE=release SIDEBAR_TEST_DSN="host=$PGROOT port=58571 user=postgres dbname=postgres sslmode=disable"
unset QUANTLAB_BROWSER_URL QUICK SIDEBAR_LIVE SIDEBAR_ORIGIN VITE_MARKET_BREADTH
export NO_COLOR=1
export E="$PWD/evidence"
```

独立安装、单元和静态检查、后端测试。

```sh
(
cd fe
npm ci --offline --no-audit --no-fund
cd fe
./node_modules/.bin/tsc --noEmit --pretty false
npm run test:formula
node --test scripts/stock-*.test.mjs scripts/screen-navigation.test.mjs scripts/query-display.test.mjs scripts/screen-session.test.mjs
npm run lint
)
(
cd be
go version
go test -count=1 -v ./app/market/internal/server ./app/market/infrastructure/postgres ./app/gateway/interfaces/handler -run '^TestSidebar'
)
```

联调服务与回归命令。控制终端一、二各自执行，第三个终端执行 HTTP 及浏览器回归。两个附加脚本从标准输入执行以便解析测试副本的依赖和 `./scripts`。

```sh
# 联调终端一
cd be
SIDEBAR_SERVE=1 go test -count=1 -timeout 90m -v ./app/gateway/interfaces/handler -run '^TestSidebarDirectoryIntegration$' >live62.log 2>&1
# 联调终端二
cd be
python3 live5266.py
# 测试终端
(
cd be
python3 directory-probe.py
)
cd fe
mkdir -p shots
export SIDEBAR_ORIGIN=http://127.0.0.1:49696 SIDEBAR_LIVE=http://127.0.0.1:49701
run_suite() {
 local key="$1"
 shift
 local rc=0
 "$@" > "$E/$key.log" 2>&1 || rc=$?
 echo "$key exit=$rc"
}
run_suite core node --test --test-concurrency=2 scripts/stock-{directory,navigation,sidebar,watchlist,scope}.browser.mjs
unset SIDEBAR_ORIGIN SIDEBAR_LIVE
run_suite visual node --input-type=module < "$E/stock-directory-visual.mjs"
run_suite acceptance node --input-type=module < "$E/stock-directory-acceptance.mjs"
run_suite other node --test --test-concurrency=2 scripts/{market-overview-date,screen-return,fund-rankings,stock-data}.browser.mjs
VITE_MARKET_BREADTH=true run_suite breadth node --test scripts/breadth.browser.mjs
VITE_MARKET_BREADTH=false run_suite flag node --test --test-name-pattern='disabled flag' scripts/breadth.browser.mjs
```

62 行联调结束后向其控制终端发送中断并复核 Go 测试结果。5,266 行服务按约定在 `be/live5266/stop` 创建空文件，等待网关和市场进程退出。专用临时数据库由主任务统一管理。

