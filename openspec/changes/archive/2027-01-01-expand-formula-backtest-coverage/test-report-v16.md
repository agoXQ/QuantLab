# PRD v2.6 · TD v1.6 测试报告

## 环境与版本

2026-12-29，Test。QuantLab abb3be7、QuantLab-FE 14e1b7b。候选分离导出，测试前不访问生产数据。

## AC、场景、命令、预期、实测、结论与证据

预期 168 项映射唯一、40 个调用不放行，开放参数可单独预检。撤回预热数据拒绝重复创建，旧任务原版重试。资金不足仅成交可付整手，禁止负现金、超卖与超仓。退市应中断并展示明确原因。前端过滤暂缓项，保留旧策略编辑及错误提示。延期项目不记通过。

### 实测结论

**未通过。** AC-18 新增退市反馈用例失败，按流程退回 Coding。全量多年跑通与并发优化均不再阻止本次验收。未申请发布。

|场景|本次证据|结论|
|---|---|---|
|AC-01、02、09、11、19 目录和分支|TestAdmissionMatrix 168 个调用，94 个静态就绪、28 个需状态、6 个需快照、40 个拒绝。TestRestrictedAdmission、TestCatalogueAdmission、TestDirectDeferred、TestDeferredBeforeFreeze 通过|所列测试通过，不能推导 128 项均可实际交易|
|AC-10、12、15、19 预热、撤回和旧版|TestThreeDayWithdrawal、TestWithdrawnPreview、TestOriginalVersionRetry、TestFrozenReuse 通过|所列测试通过|
|AC-16、17 现金与持仓|TestBudget、TestCashOrder、TestCashFence、TestCashOpen 通过。浏览器夹具核验申请 1,000 股、成交 900 股、余款 995 元|专项通过|
|AC-18 退市中断|下方最小反例，已知退市与一般缺证公开消息相同|失败|
|AC-18、19 页面|Chrome 桌面和移动视口共 2 个浏览器用例，模拟接口验证结算明细、预检拒绝和重试。5 项前端单测通过|模拟通过，真实网关到界面联验未执行|
|AC-03–08、13–14、20–22|常规包回归及[历史证据](acceptance-v15.md)。本轮未复取生产样本，未单独复验全部 AC 分支|未整体验收。新增来源、补采和开放验证延后|

### 失败复现及复验要求

[独立测试源码](retirement-feedback_test.go.txt) 通过 Go overlay 映射到 app/backtest/internal/logic/retirement_feedback_test.go。对照持有 000732 时 2023-08-04 的缺开盘错误，有无已证退市日期，调用 FailureCode 与 jobToProto。运行 go test -overlay=../overlay.json -count=1 ./app/backtest/internal/logic -run '^TestRetirementFeedback$'。实测两者均为 EXECUTION_FAILED。该测试使用模拟的撮合错误检验公开投影，未访问真实账户或重跑全市场。前端 BacktestDetail.tsx 直接显示 error_message。修复要区分已确认退市和普通缺证，给出可操作的安全提示，不透传内部错误。复验失败状态、禁止生成成功报告、普通缺证、历史回放及页面提示。

另有显式 zero_recovery_stress_v1 压力假设。TestRetireZero 验证该路径移除仓位且不增加现金。这是特定研究情形，未证明普通回测会进入。新规则与此模式的边界需单独核对，不能用压力测试抵消本次失败。旧报告保持原值。

### 候选、运行与构建

macOS arm64，Go 1.25.0，Node 24.11.1，npm 11.6.2。本轮用 scripts/devflow.py candidate --action export 分别导出每仓 run 1 测试、run 2 构建，同仓 tree 一致。运行路径和完整提交见 [isolation.json](isolation.json)。两仓依赖锁和制品 SHA-256 见 [gates.json](gates.json)。构建用于本地验证，不是生产制品。

- 后端 GOMAXPROCS=4，QL41_PG 与 QL_TEST_PG 指向本机一次性 PostgreSQL 16。go test -json -p 1 -count=1 -timeout 10m ./app/backtest/... ./app/formula/... ./app/gateway/interfaces/handler ./app/mcp/interfaces/transport ./cmd/market-backfill。34 包通过，1,415 条通过、126 条跳过（含子测试），另 57 个包级 skip。独立失败用例另计。容器退出时自动移除。
- 首次 go build 无缓存写权限，允许使用本机缓存后重新构建成功。go build -p 2 -o dist/ ./app/backtest ./app/formula ./app/gateway ./app/mcp ./cmd/market-backfill。后端锁摘要按 go.work、go.work.sum、app 下按路径排序的 go.sum、根 go.sum 顺序拼接。
- 前端两个副本均 npm ci --offline --no-audit --no-fund。测试运行 npm run test:formula 和 node --test scripts/settlement.browser.mjs，后者使用本机 Playwright 和 Chrome、本地 Vite。构建运行 npm run build。前端摘要为 dist 内各文件按路径排序后的 shasum -a 256 输出再取 SHA-256。

## 遗留风险及复验

不将 114 项交易专项、14 项中断、40 个受限调用重标为 168 项成功。真实网关联验待做。历史并发对比方向不一致，新增提交重验耗时未测，独立跟踪。
