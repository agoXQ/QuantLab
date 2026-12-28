### 7.1 · 普通回测观察补充（AC-3.1）

- Red　`go test -count=1 -run TestObservedReplayBatches ./app/backtest/infrastructure/marketdata` 实际报 `expected two batches and four converted rows, got map[]`。
- Green　适配器按每 128 只记一次 batch_calls，逐批累计 ordinary_rows，129 只夹具中只返回 4 行，未逐行加锁。相同包完整回归通过。D14 的实际 SQL 分支另由 10.2 记录。
- 原始记录　market-red-71.log、market-green-71.log。下列 PG 回归的 COVERAGE_SCAN_TEST_DSN 仅指向本次独立 PostgreSQL 16 的 markettest 数据库，每例使用私有临时表。

### 10.2 · 修订和边界、跨窗与缺口（AC-1.1、AC-2.1）

- Red　`go test -count=1 -run '^TestDailyWindowQuery$' ./app/market/infrastructure/postgres` 通过可选入口缺省回退调用旧仓储，闰日等于上限与低于上限两例均报 `want direct_queries=1, got map[]`。增加 SQL 分支后结果相同，但实际计划检查又报 `ranked=false observed=false table scans=1 WindowAgg loops=1 rows=0`。过滤条件放在排名下方仍会启动 WindowAgg 节点。
- Green　新增 RangeDailyWindow。显式日线、非空版本、双边 UTC 零偏移午夜及日历跨度不超每股上限才可考虑快路。同一语句检查实际解析关系的 DATE 类型、普通表无继承和立即生效的完整唯一键。互斥分支在排名子查询外使用一次性 LIMIT，合格时整个排名子树不启动。通用 RangeBatch 维持原查询。仅观察开启且有资格判定时额外返回布尔标志，成功的非空批次分别计 direct_queries、ranked_queries，空批次计 empty_queries。
- 回归　20 个真实库差分子例覆盖边界、闰日、同日多版本、旧库无有效唯一键、视图、继承、延迟约束、表达式及部分索引、NULL、缺股、顺序和时间语义。EXPLAIN ANALYZE 开关观察各一次，合格均为一次行情扫描、WindowAgg 循环 0 次，旧库回退为一次扫描、WindowAgg 循环 1 次处理 60 行。单测覆盖反向日期、空白版本及超长跨度。取消、Scan 溢出、读取时表达式出错、SQL 失败均传出错误。未对实际 Timescale 超表运行性能测试，无法证明全局唯一时保留排名。
- 原始记录　market-red-102.log、market-green-102.log、market-plan-red-103.log、market-green-103.log、market-regression.log。

### 10.3 · 上下文隔离、交易等价（AC-2.2）

- Red　`go test -v -count=1 -run 'TestDailyWindow(Plan|Bounds|OptIn)$' ./app/market/infrastructure/postgres ./app/backtest/infrastructure/marketdata` 在 TestDailyWindowOptIn 报 `n=127 daily=0 generic=1 err=<nil>`。
- Green　普通日线适配器按可选接口分流，保留每批 128 只、每股 10,000 条上限和原复权校验。非日线、未实现可选能力及测试关闭 daily 时走原入口。不会更改同仓储上公式使用的 RangeBatch。127、128、129 只、缺股和大小写映射、取消以及缺少复权因子均通过。
- 重构回归　`go test -count=1 -v ./app/market/infrastructure/postgres ./app/backtest/infrastructure/marketdata ./app/formula/infrastructure/dataport` 三包共通过 24 个顶层测试。10 项另需显式规模测试或独立数据源的旁支用例未启用，完整名单见 market-regression.log，不作通过处理。本次新增 6 个顶层测试均运行通过。`go vet ./app/market/infrastructure/postgres ./app/backtest/infrastructure/marketdata` 通过。`go test -race -count=1 -run 'Test(DailyWindow|ObservedReplayBatches|LoadBarsBatch)' ./app/market/infrastructure/postgres ./app/backtest/infrastructure/marketdata` 两包通过。原始记录另见 market-plan-red-103.log、market-green-103.log、market-race.log。端到端结果与资源另由 11 组核对。
