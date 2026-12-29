## 实现版本与范围

### 发布准备后复测（2026-12-29）

**最新前端**　`887c01c172367b43256f29e4f1cdbd106b032ba6`。运行 5 中 [MA20 断言失败](evidence/fe-5-failure.txt)。`VITE_MARKET_BREADTH=true node --test --test-name-pattern='independent trend lines' scripts/breadth.browser.mjs` [单独复现](evidence/ma20-red.txt)，等待父面板时延迟加载的 BreadthTrend 尚未出现。测试先等待 MA20 可见，再执行原本唯一性和交互断言。[单例和宽度 7 项复跑](evidence/ma20-green.txt)及 ESLint 通过。与 8dbd7db 仅此一行测试差异。原运行 5、6 不用于交付。

后端当前候选为 `d7f55928af4c3ed70d684aaea8fdfe00de1f5730`，前端沿用 8dbd7db 的源代码。按用户决定重放已交付的四个监控提交后，`git diff --exit-code bfb589d 9b496c3 -- . ':(exclude)openspec/**'` 通过。再用 `git cherry-pick -x a9c7ec0` 迁入唯一资金榜提交，`git range-diff bfb589d..a9c7ec0 9b496c3..d7f5592` 只有来源行变化。资金榜前后端补丁分别与首轮通过的测试驱动实现完全一致。

前端运行 4 的市场全景分包不包含“市场宽度”面板。`WEB_DIST="$PWD/dist" node --input-type=module < .../evidence/web-release-check.mjs` 在本机 Chromium 复现[面板缺失](evidence/release-red.txt)。恢复线上构建环境量 `VITE_MARKET_BREADTH=true`，复测必须使用重新解包的产物，结果见当前报告。

**原验收版本**　按 2026-12-29 用户确认的前端基线迁移决定，后端保留第一代 a9c7ec0，前端采用第 2 代 `8dbd7db79e39ff2c4f3a21f9bd9d73b55c4e9cd9`。以下初代记录和任务证据保留。

### 前端迁移及复测（2.1、2.2）

- 仅从本变更初代 cc7a123 迁入测试。新基线 7e7b1b1 离线安装锁定依赖后运行 `node --test --test-name-pattern='independent full rankings and layout at 656px' scripts/fund-rankings.browser.mjs`，仍得“前 12”，预期“共 23 条”。见[原始断言](evidence/date-red.txt)。
- 仅迁入 API、MarketFunds 及局部样式。执行第 2.2 项同一组 TypeScript、ESLint、资金榜及市场宽度回归，分别通过静态检查、11/11 及 7/7。见[回归](evidence/date-green.txt)。两代资金榜补丁的完整差异一致，SHA-256 均为 `b4494c19a6f5c5ddb425e867311ac822b66de334b286d8fd65132963a246589d`。
- `git diff --exit-code cc7a123 HEAD -- scripts/fund-rankings.browser.mjs src/api/marketDashboard.ts src/pages/MarketFunds.tsx src/pages/marketCenter.css` 返回 0。新工作树干净，仅新增一条本地提交，保留旧工作树。独立导出后的市场全景日期、跨页和前后端联调见测试报告。

### 初代工作树

2026-12-29，PRD v1 与 TD v1 的四个任务。两个已确认基线分别建立第 1 代工作树，编码检查通过，提交均在本地 `codex/paginate-fund-rankings-1`。未使用共享工作区中的修改。

| 仓库 | 基线 | 候选 |
| --- | --- | --- |
| QuantLab | bfb589ddb37e7ed9ae2f6795723a691185ea3dfc | a9c7ec0f783a5c6ac0acb7210a06bff1e0fda05e |
| QuantLab-FE | ba9bc15c476dbfdb407444ce79a18b2550cd921e | cc7a123bb5c0f3e9d5462618d149182d012ce25b |

## 任务、验收条件和测试证据

### 1.1 网关与契约（AC-1.1、AC-1.3）

- Red　`go test -count=1 ./app/gateway/interfaces/handler -run '^TestFundRankingsInvalidPage$'`。0、空、负数、小数及溢出页码原先均得 404，预期 400 与 10001。缓存权限问题另行解决后取证。
- Green　追加 FundRankings 与四字段请求，用 `/private/tmp/ql-del-proto/bin/python -m grpc_tools.protoc -I. --go_out=. --go_opt=module=github.com/agoXQ/QuantLab --go-grpc_out=. --go-grpc_opt=module=github.com/agoXQ/QuantLab api/market/v1/dashboard.proto` 生成绑定。新增 GET 路由，校验正 int32，复用 dashboard 和 grpcErr。`go test -count=1 ./app/gateway/interfaces/handler -run '^TestFundRankings'` 的路由、错误和兼容用例通过。
- 回归　`go test -count=1 ./app/gateway/...` 及 `go vet ./app/gateway/interfaces/handler ./app/market/pb` 通过。四个网关单测覆盖默认页、最大页、四类双向、400/503/504 及原 Funds、Turnover、ChartContext。编译器标头变为 6.31.1，两个 Go 插件版本不变。

### 1.2 真实分页与排序（AC-1.1、AC-1.3）

- Red　隔离 PostgreSQL 16.16 的 ql_funds_test，`go test -count=1 -v ./app/market/internal/server -run "^TestFundRankings(Validation|RPC)$"`。概念流入第 2 页返回 Unimplemented，预期 23 条中的第 11 至 20 名，非法条件也未返回 InvalidArgument。
- Green　DashboardServer 约束日期、分类、方向、页码。Dashboard.FundRankings 的同一 SQL 返回计数、页内行及批次，64 位偏移处理最大页码。原命令两项通过。
- 回归　四类八榜逐页核对旧榜摘要、全量顺序、同额、零与 NULL、金额、单向、日期、越界及上次成功数据。首次共用临时库重跑时，其他用例的日历使固定一条趋势的假设失效。改为提供并断言完整 20 个交易日及末日金额。仓储测试自身重复写入信号样本，复跑改用单独新库 ql_repo_dev，TestResearchCalendarAndAdjustedReturns 及整个 market_ingest 包通过。行情服务、网关回归、相关 go vet 和 `go build ./app/market ./app/gateway` 通过。[首末页执行计划](evidence/plan.txt)使用事务回滚样本。

### 2.1 双榜展示（AC-1.1、AC-1.2）

- Red　`npm ci --offline --no-audit --no-fund` 后运行 `node --test scripts/fund-rankings.browser.mjs`。初始 0/3，1280 和 656 两档均得“前 12”，预期“共 23 条”。
- Green　按收盘日拆分两个独立请求，显示各榜总数和页码，保留名称链接及涨跌幅与金额格式。原三例通过。
- 回归　桌面末页不满时两组按钮相差 266px，追加对齐断言先失败再通过。模拟登录 656 × 665 时，按钮底部命中导航，缩小窄屏单元格内边距并按实际滚动下限校正末榜定位，双榜点击均通过。三个屏宽另做视觉复核。

### 2.2 切换与恢复（AC-1.2、AC-1.3）

- Red　同一浏览器测试 3/4。净流出第 2 页延迟后连续返回 503，4.5 秒内未找到该榜“重试”按钮。
- Green　按交易日、分类、方向隔离组件，查询键包含页码。增加加载、失败重试、同步提示、越界恢复和返回操作。复跑 4/4。
- 回归　`./node_modules/.bin/tsc --noEmit && ./node_modules/.bin/eslint src/api/marketDashboard.ts src/pages/MarketFunds.tsx scripts/fund-rankings.browser.mjs && node --test scripts/fund-rankings.browser.mjs && VITE_MARKET_BREADTH=true node --test scripts/breadth.browser.mjs` 通过，分页 11/11、市场宽度 7/7。实际日期、迟到请求、旧缓存、单向零条、缺失、详情往返均覆盖。设置本机一次性库和 FUND_RANKINGS_FE，`go test -count=1 -v -run '^TestFundRankingsBrowserRPC$' ./app/market/internal/server` 经真实网关、gRPC、PG 和 Chromium 核对概念双榜第 13 名、总数及页码通过。
