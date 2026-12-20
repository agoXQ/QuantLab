## 实现版本与范围

2026-12-19，按用户确认的原型、设计 v1 及任务在两个专属工作树开发，分支 codex/add-strategy-forward-tracking-1。后端 4d3deea263471235dd518d6e49610d28dcb2ced5，前端 06f951b3fb118d3fcee40f858d092994e20b8a98。仅本地提交。当前为 Coding，以下是开发阶段回归，未进入正式 Test。

## 任务、AC、测试路径与 Red / Green / Refactor 证据

|任务|AC|首次可复现行为失败|实现与通过证据，重构后回归见下|
|---|---|---|---|
|1.1|AC-1|TestLock 对合法日期未得到首个收盘，wrong close|创建时按作者和版本加载、冻结规则并存摘要。TestLock、TestCloseBoundaryAndRecheck、TestLateAndCorrupt 覆盖重复提交、预约、收盘切换、删除源版本和摘要破坏。数据库拒绝原地修改|
|1.2|AC-2|TestForwardPlan 未生成应有的计划，expected intent only|复用 decide，序列化预算、持仓周期、上次决策日。TestForwardSwapAndIdle 和 TestForwardResumedSchedule 验证有无计划和两种周调仓游标恢复|
|1.3|AC-2|TestForwardOpen 缺少 A 开盘证据时未等待|调用 NextOpenEngine、settle、ApplyTrade，区分未知和停牌。A 保留，B 成交含成本，历史撮合包回归通过|
|1.4|AC-3|TestQuote 未得到 101000，estimate must be isolated|持仓去重、版本化估值及日结，TestQuote、TestMarkLoad、TestRestart 验证乱序拒绝、交易与报价分离，停牌沿用上次收盘|
|1.5|AC-4|TestStop 本人停止返回 invalid account or input|事件、租约和修订号保护账本，TestStoppedLease、TestRestart、TestLateAndCorrupt 覆盖旧租约、停止后写、跳过及恢复。Go 竞态检测通过|
|2.1|AC-6|建表后 TestSeason 合规报名被拒，TestEndMustTrade 接受休市日结束|锁赛季、唯一占位和起止日核验，TestSeasonGuards 覆盖未同意、导入和迟到。TestForwardLocalExchange 六个同时报名仅一条成功|
|2.2|AC-7|TestCommonDay 访客无法查询榜单|按共同日发布，TestRanks 验证 1、1、3、缺一等待、退赛无名次及曲线截至共同日|
|2.3|AC-5|TestForwardRoutes 原来四条路径均为 404|新增独立 RPC、签名身份、owner 条件和脱敏查询。TestForwardHTTP 验证签名、跨用户查询和停止均拒绝，TestForwardOff 验证开关关闭|
|3.1|AC-1、6|浏览器锁定版本用例落入 404，无法预览|实现版本入口与报名，验证未同意时按钮禁用，换版清空预览，409 后保留版本，再提交成功|
|3.2|AC-2、3、4|账户明细页面 404，未显示突破均线|实现持仓、订单、净值和停止确认。浏览器验证延迟提示、待执行未计成交、停止后冻结及窄屏|
|3.3|AC-5、7|公开赛页面 404，找不到云岭动量|实现公开榜和曲线，验证访客只读取公开接口、等待结算及退赛状态|
|3.4|AC-1、2、3、4、7|TestForwardLocalExchange 在停牌日缺失行情而无法日结。改为仅当日触发信号后，时区差导致次日无订单|修复已证实全天停牌的估值与日线日期对齐。真实公式执行器和隔离市场表跑通跨日，前后端联调、负载夹具、开关关闭及常规回归通过。授权盘中时效和容量未验证，保持未勾选|

### 命令和环境

- 后端使用 Go 1.25，独立 PostgreSQL 16 Alpine 容器仅绑定本机随机端口。FORWARD_TEST_DSN 指向一次性本机测试库。执行 go test -count=1 ./app/backtest/... ./app/gateway/interfaces/handler ./app/gateway/internal/svc ./app/market/infrastructure/postgres/market_ingest ./pkg/privatecommand，19 个有测试的包通过。相同路径 go vet 通过。应用层夹具在 app/backtest/application/forward 的 service_test.go、integration_test.go，执行逻辑在 app/backtest/application/backtest/forward_test.go，市场表夹具在 app/backtest/internal/svc/forward_test.go。
- go test -race -count=1 ./app/backtest/application/forward ./app/backtest/application/backtest ./app/backtest/internal/svc -run 'Test(Forward|CloseBoundary|Restart|Late|Ranks|Stop|MarkLoad|Quote|Season|Lock)' 三包通过。
- 前端 npm ci --offline --no-audit --no-fund，node_modules/.bin/tsc --noEmit 通过。ESLint 覆盖新增功能、测试、App、AppLayout、StrategyDetail 和 Rankings，通过。node_modules/.bin/vite build 默认关闭及 VITE_FORWARD_ENABLED=true 均成功。曾有 11 处全角空格 lint 错误，已修正。
- 启动 VITE_FORWARD_ENABLED=true npm run dev -- --host 127.0.0.1 --port 5269 --strictPort。用 PLAYWRIGHT_MODULE 指向本机 Playwright，node --test scripts/forward.browser.mjs 三项通过。另在后端设置 FORWARD_BROWSER_TEST 指向前端 scripts/forward-live.browser.mjs，go test -count=1 -v ./app/gateway/interfaces/handler -run TestForwardHTTP 通过。该联合测试使用实际 HTTP 路由、内存 gRPC、签名校验和 PostgreSQL，身份与策略版本、日历使用夹具。未接生产服务。临时服务与容器已关闭。
- 系统 protoc 因 abseil 动态库缺失无法运行。用已有同版独立 libprotoc 33.2 和 protoc-gen-go、protoc-gen-go-grpc 从本次 forward.proto 生成两份 Go 绑定。工具故障、建表前的缺表与测试夹具初始化错误不计入 Red。

### 开关、运行条件与未验证项

- 数据库增量为 app/backtest/migrations/0004_forward.sql。网关及回测服务默认关闭，FORWARD_ENABLED=true 和两端相同的独立 FORWARD_RPC_SECRET（至少 32 字节）启用接口。FORWARD_WORKER_ENABLED=true 才会调度。前端构建开关为 VITE_FORWARD_ENABLED。赛季由运营在 forward_seasons 预置，须使用有效交易日起止。未写入生产配置或赛季。
- 本版使用可验证的 TDX 日线策略和满足预热窗口的股票。无法固定的引用或不支持的数据字段拒绝创建。执行依赖 market_ingest.session、每日完整日线、停牌及涨跌停批次。基准仅在沪深 300 数据齐备时显示。盘中尝试用 FORWARD_DAOSHARE_TOKEN 对接已有分钟源，开盘仅使用经校验的开盘字段，缺失时等待，可能延后到日线数据到齐。刷新有效期暂按 3 分钟，未作时效承诺。
- TestMarkLoad 用 32 个账户分别覆盖 1 只共享标的和 32 只不同标的，内存模拟报价加本机数据库的一次刷新分别约 36.1、36.7 毫秒。单次结果不代表行情源吞吐。当前 StockChart 复用 daoshare-chart 每日共享 200 次交互预算，按标的逐个取分钟数据，无法保证全天分钟更新。还要确认行情库预算表写权限、数据许可、开盘证据到达时间及覆盖率。
- 3.4 阻塞。开发环境未配置本需求授权的盘中数据源，执行日为周六。需在授权测试环境覆盖完整交易日，按设计测量共享和分散持仓的请求量、报价年龄、开盘证据与计划完成时间、P50/P95、最慢耗时和积压。配额不足时须调整供给并重测，当前保持功能关闭。未执行生产操作。
