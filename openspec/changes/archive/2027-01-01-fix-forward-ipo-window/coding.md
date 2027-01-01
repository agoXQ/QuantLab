# 模拟盘新股与候选股缺行情修复 · 开发记录

2027-01-01，QuantLab，retained-v2 第 1 代。开发基线 `2582ccb1bd1524de8ae847b321364ab304c06226`，来源提交 `3198b034878ae7df988ffc95cdabb6195bfce410`，分支 `codex/fix-forward-ipo-window-1`。本记录对应 [技术设计 v2](design.md) 和 [7 项任务](tasks.md)。仅交接开发分支，未试合、发布或修改生产账户。

## 行为和边界

- 生产装配为模拟盘增加有限窗口入口。以收盘交易日的上海次日零点为可见性上界，先选目录修订，再检查整版和撤回，核对主表、全码、上市及退市区间。301698.SZ 和 920316.BJ 在首日可参与单日窗口，长于上市历史的窗口会排除它们。不会把上市前日期记为缺数，也不会回写主表。
- 开盘前保留原持仓、待成交和冻结股票引用，撮合后合并持仓。按账户判定，只共享原始行情。已确认上市且仅参与选股的普通候选缺行时，从本轮计算中移除，并按剩余股票计算。保护对象、无法核实的身份、有损坏或冲突的行情、整批缺失、全无可交易股票均等待。保留原来完整上市历史和回测的严格入口。
- 短窗口逐日核对行情与停牌。长窗口和多日有限 FILTER 在同一可重复读快照内预检全部批次，过滤后重算各股所需前缀，再准备依赖并执行。两个路径都核对末日整行缺失。旧版无 Plan 时从冻结规则校验纯量价及所需窗口，不访问新策略版本，不能证明则走旧严格路径。
- 内部事件 `forward_window_check` 按脱敏跟踪、结算日、代次及分段关联。普通缺行和必需缺行分开记录，最多 100 个日期项一段。正常新股和全天停牌单独计数。日志仅说明窗口检查，提交以账户库为准。账户证据只附加分类摘要，公开及私密查询没有新增跳过清单。

## 逐任务 TDD

[实现前的失败断言](evidence/red.txt) 摘自原始执行输出，保留当时行号。实现后复用用例名，在 [常规回归](evidence/all.tsv) 和 [竞态回归](evidence/race.tsv) 中可按名称核验。测试路径相对 app/backtest。

|任务|先失败的行为|最小实现|重构与回归，均已通过|
|---|---|---|---|
|1.1 · AC-8|TestFiniteIPO 因 301698 窗口短而等待|保留交易所后缀并按当日可见整版目录校验身份|finite_catalog.go 隔离查询。TestFiniteIdentity、TestFiniteDelisted、TestFiniteMatrix 检查跨午夜、撤回、重复、同码、退市和首日|
|1.2 · AC-8/9|TestFiniteMissing 因 600002 首个缺日停止，未处理末日无行情的另一股|原始缓存分离，按交易日对齐，逐股分类|TestClassify、TestFiniteRejectsInvalidInputs、TestFiniteSharedCache 覆盖窗口边界、重复行、双日历缺日、批次不全、停牌冲突和缓存重用|
|2.1 · AC-4/9|TestFiniteProtected 将普通候选代码写入持仓账户的等待原因|合并开盘前后角色，保护名单未知时拒绝宽松处理|TestWindowRoleSnapshot、TestFiniteExplicit、TestFiniteHaltEstimate、TestForwardReferenceExchange、TestPostCloseAtomic 验证同号指数、必需依赖和持仓保护|
|2.2 · AC-8/9|TestFiniteBatch 读到第 130 只的缺日后公式失败|分离预检与正式执行，复用分批历史、首日停牌和 FILTER 规则|TestFiniteMatrix 在第 1、64、65、130 只制造缺口并加入两只新股。TestFiniteRankControl 对照预先移除问题股的账户，比较 FILTER、待执行订单、组合、订单载荷和次日重新参与。TestFiniteBoundary、TestFinitePrefix、TestFiniteLongVersion 检查前收、两段停牌扩展和版本冲突|
|2.3 · AC-9|TestFiniteLog 缺少逐股事件和全部缺日|按有序核验结果输出内部日志，用户只收到阻塞所需原因|TestWindowLogPages 覆盖 99、100、101、250 项和写失败。TestFiniteBlockDiagnostics、TestFiniteLog、TestPublicAccess、TestRanks 验证混合缺口、私密详情、访问控制和榜单。两股三个缺日的测试日志实测 598 字节|
|3.1 · AC-4/8|TestFiniteRetry 仅发布可见目录后仍等待 301698|命中行情缓存时重新读取目录，以冻结规则验证旧版本，沿用租约和原子提交|TestFiniteLegacy、TestFiniteLease、TestWindowAtomicFailure、TestRestart、TestStoppedLease、TestLateAndCorrupt 覆盖重试、停止、过期接管和回滚|
|3.2 · AC-9|TestFiniteShared 在 600064 缺行时失败，无法得到剩余股票订单|预检按批释放行情，账户各自生成可用集合并复用原始缓存|TestFiniteSharedCache 并发切换保护名单，TestFiniteShared、TestForwardReplayParity、TestForwardHistoryMarketScale 和 TestFiniteScale 核对结果、批次及开销|

## 写入一致性

|注入点|故障时观察|后续观察|
|---|---|---|
|原账户只有首日日线，主表缺交易所，目录证据暂缺|保留等待和旧检查点|只补目录，未刷新价格批次，重复触发后 revision=1、blocked 为空、日结 1 条。旧版快照摘要不变|
|读取完成后、提交前由用户停止|停止状态生效，due 为空，旧任务提交失败|订单、日结和事件均为 0|
|相同位置令租约过期并由第二个 worker 接管|旧任务校验失败|generation=2、revision=1、lease_until 及 blocked 为空，订单、日结和事件各 1 条|
|写日结后在成交写入处触发约束失败|revision、due、checkpoint、订单载荷、成交、事件及日结数量与失败前相同|移除故障重试，revision=2、generation=3、日结 2 条、成交 1 条，等待及租约清空。重复触发无变化|

旧集成夹具仅有一只股票且其停牌日无法选股。为独立验证停牌持仓估值，加入始终不触发信号的可交易对照股，FILTER 指定原股票检查，保留原逐日数值断言。另测全不可用时等待。150 日夹具将主表上市日和原引用资料、扩展行情对齐。

## 命令和实测

Go 1.25.0 darwin/arm64，回环地址专用 PostgreSQL 16.16，合成数据。FORWARD_TEST_DSN 指向仅本次使用的实例，夹具逐例建空库。规模测试另设 FORWARD_SCALE_DSN，加载 pg_stat_statements。两项回测 SQL 测试各用独立空库设置 REPLAY_TEST_DSN。

```sh
cd app/backtest
go test -count=1 ./internal/svc -run '^TestFinite(IPO|Missing|Protected|Batch|Log|Retry|Shared)$'
go test -count=1 -json ./...
go vet ./...
go test -race -json -count=1 ./domain/forwardwindow ./application/forward ./internal/svc ./tests -run 'TestFinite|TestForward|TestWindow|TestClassify|TestRestart|TestPostClose|TestStoppedLease' -skip '^(TestFiniteScale|TestForwardHistoryMarketScale)$'
go test -c -o /private/tmp/ql-ipo-scale-ca6885 ./internal/svc
GOMEMLIMIT=770MiB /usr/bin/time -l /private/tmp/ql-ipo-scale-ca6885 -test.run '^TestForwardHistoryMarketScale$' -test.v -test.timeout 10m
GOMEMLIMIT=770MiB /usr/bin/time -l /private/tmp/ql-ipo-scale-ca6885 -test.run '^TestFiniteScale$' -test.v -test.timeout 10m
```

- 常规回归按 Go JSON 含子测试计 690 通过、151 跳过、0 失败。跳过中的 [TestVerifiedHistorySQL](evidence/TestVerifiedHistorySQL.txt)、[TestSupplement](evidence/TestSupplement.txt) 和两项规模测试单独通过。其余 147 项按未验证记录，多为其他独立数据库、行情副本和文档依赖，详见逐项清单。四项无跳过说明的原测试分别依赖 QL_CHECK_SERIES、QL_READ_ONLY_VERIFY、QL_PACK_VERIFY 或 QL_PREPARE_YEARS。
- 竞态回归 66 通过，0 失败，TestWindowExtremes 缺指定版本独立行情副本而跳过，上述 147 项已含此项。压力用例在无竞态探针的独立进程计时。go vet、gofmt 和 git diff --check 通过。

## 规模与代价

[有限窗口 40 次观测](evidence/TestFiniteScale.txt) 使用 5,577 股同库合成行情。每种情况记录连续两次，首次与复用指适配器调用顺序，数据库页缓存未清空。严格对照使用同一测试程序中的原 Inputs 路径，未单独编译旧版本。128 日以内读取发布日线，129 和 250 日按 64 股上限每遍 88 批，250 日带 FILTER 和 RANK。缺口组在末批制造当日及前一日缺行。单日排除 1 股，多日排除 2 股。对照组多日遇到缺行情会失败，新入口均选中预期第一名。

|窗口|完整行情严格对照，秒|完整行情新入口，秒|缺行情新入口，秒|缺行情新入口 SQL 次数|
|---|---|---|---|---|
|1|0.089 / 0.007|0.102 / 0.023|0.054 / 0.022|12 / 11|
|60|0.781 / 0.012|0.830 / 0.035|0.678 / 0.025|12 / 11|
|128|1.697 / 0.017|1.773 / 0.045|1.467 / 0.026|12 / 11|
|129|3.349 / 2.217|3.507 / 3.429|3.235 / 3.573|283 / 282|
|250|4.309 / 5.162|6.895 / 8.188|6.260 / 7.121|286 / 286|

- 最终独立复测单步最大 8.19 秒。250 日完整行情比严格路径增加一次预检。缺行情时准备输入耗时 2.11 / 2.24 秒，包含该次预检，诊断主体 491 字节。原始记录的 elapsed 包括准备和执行，setup 是到首次调用 consume 的时间，rows 是数据库返回或影响的行数，未测物理扫描行数。查询统计排除 pg_stat_statements 自查。首次与其他数据库测试并行时统计值有波动，表格采用单独复跑数据。
- 有限窗口进程最大 RSS 为 664,420,352 字节（约 634 MiB），[完整历史](evidence/TestForwardHistoryMarketScale.txt) 进程为 174,522,368 字节。使用 Go 软内存目标，实测低于设计的 1 GiB 参照值与单步 150 秒时限。数据未覆盖生产并发负载或部署环境，不据此估算线上分位数。
- 现场 9 条等待记录只作为问题来源。开发验证使用隔离数据，未对线上账户执行重试，不推断所有账户的其他依赖都已满足。下一阶段需按 retained-v2 试合并验证整版。

## 来源复核

第 1 代专用工作树复核时为 clean、persistent，未覆盖文件为零。候选只有一个非合并提交，14 个文件均在 app/backtest。完整差异与提交前暂存范围及 candidate inspect 返回的 diff 一致，SHA-256 为 `73698e8fd567b41ba9becb9f268c9cac00f2c91e49d7b19c75c96d3d45fd4228`。无其他需求提交或主工作区未提交文件，无数据库迁移和客户端契约变更。

## 2027-01-01 整版验证回退修复 2.2

第一轮整版在独立目录用生产等价旧程序产生真实等待后，服务轮询到 270 日账户时，普通候选 688766.SH 在 2025-11-26 只有部分时段报告且缺行情，27 日及随后交易日为全天停牌。预检在发现缺行后又试图跨缺口求前收，导致整户阻塞。[原始结果](evidence/integration/failed-state.txt) 保留，第二个 61 日版本在失败中止时取消。未更改用户范围。

先运行 go test -count=1 ./internal/svc -run '^TestFiniteGapBeforeHalt$'，5 日及 150 日路径均提前失败，[失败](evidence/integration/red-halt.txt)。短窗口先比对日期，仅当已有窗口内缺日处于前收到停牌之间时保留缺口判定。长窗口预检遇到紧随缺行的停牌不生成跨缺口的估值，保留原缺日。缺行情的持仓、待成交和显式引用仍等待。停牌与交易冲突、窗口边界锚点无效仍按原严格处理。普通候选无信号计算，无跳过清单写入账户。[通过](evidence/integration/green-halt.txt) 后回归 internal/svc、domain/forwardwindow、application/forward、tests 的相关非压力用例及 go vet ./internal/svc，见[回归](evidence/integration/regression-halt.txt)。新增提交 7ef9b358f1bc8cf8bda91d5baad36edc2b28d6e9，完整来源差异 afb4d6a4ceae36d9881919f6351ad3457cb862edf8d889eba8ac6012caba3677。重新试合与验收范围见 test-report.md。
