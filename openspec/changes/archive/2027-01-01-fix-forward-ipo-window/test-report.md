# 模拟盘 301698 等待恢复 · 整版集成测试

**2027-01-01，第三轮整版必要测试通过，待验收。** 9 个隔离跟踪全部由正常后台轮询完成收盘。另一个带历史和待成交订单的 270 日跟踪只成交、扣费一次。线上只做了只读核对，实际账户尚未运行此修复。

**恢复条件**　版本切换后，已启用的后台服务在原租约到期后自动重试。无需重建跟踪或清除等待状态。若存在其他必需数据缺口，仍按保护规则等待。

## 环境与版本

使用 Go 1.25.0 darwin/arm64、回环隔离 PostgreSQL 16.16、Linux amd64 静态构建。先登记[独立预期](evidence/integration3/expectations.md)，再查代码和执行。用户报告与只读查询给出 9 条等待，其中 8 条旧版无 Plan，1 条为新版。生产服务启用了模拟盘和后台处理，所有记录均已到期。[按窗口聚合的结果](evidence/integration2/risk-count.txt)显示，3 个相关代码 301698、920316、688766 与这些跟踪的持仓、待成交、冻结显式引用的重叠计数为零。只查汇总，未提取用户标识、策略、资产或交易记录。

### 如何复现

1. 按[行情覆盖](evidence/integration/coverage.sql)、[交易日修订](evidence/integration/calendar.sql)和[建库脚本](evidence/integration/fixture.py)，使用真实上市资料、交易日、停牌、行情行的有无及历史零成交标记，生成隔离行情库。覆盖 285 个交易日，发布日线和版本行情各 1,570,150 条。12 月 31 日发布日线 5,580 行，301698 只有首日一行。选用当晚可见目录 31513。未导出价格，报价与策略为合成值。窗口终点均为 2026-12-31。
2. 从模拟盘等价旧源 f9259212 与候选 H 分别编译[外加测试](evidence/integration3/upgrade_test.go.txt)。旧程序创建跟踪，旧版样本在冻结时不写 Plan。先结算历史，再由旧程序真实触发 301698 等待。检查原租约仍有效，测试从未用 SQL 把 blocked 写成预期错误。
3. 更换为候选程序，复用原数据库和冻结摘要，断开策略解析器。调用 Service.Run，15 秒轮询，等待原 1 分钟租约自然到期。业务时钟固定在下一开盘前，数据库时钟正常走时。未清租约、手动调用新版 Step、删除账户、改写等待状态、补写新股价格或触发线上任务。
4. 测试先确认全部原账户推进，再等待超过一次轮询核对幂等。另测[独立待成交夹具](evidence/integration3/pending_test.go.txt)，前三日用受控单股行情生成一笔 600000 待买订单，目标日还原同一套全市场覆盖。真实策略中的其他字段或引用仍可能独立阻塞，不能把隔离恢复率当作线上到账证明。

### 核心结果

|窗口|旧版 / 新版样本数|原等待|自动恢复且各新增 1 条日结|判定|
|---|---:|---:|---:|---|
|60 日，10 月 9 日起|2 / 0|2|2|正常|
|61 日，10 月 8 日起|4 / 1|5|5|正常|
|120 日，7 月 9 日起|1 / 0|1|1|正常|
|270 日，2025 年 11 月 24 日起|1 / 0|1|1|688766 缺 11 月 26 日，跳过该候选，后续全天停牌不计作缺日|

[旧版](evidence/integration3/retry-old.txt)保留 9 笔等待和 19 条日结。[候选后台](evidence/integration3/retry-new.txt)启动后约 61.35 秒首批完成，77.52 秒全部完成。[提交后逐户复核](evidence/integration3/settlement.txt)日结 19 → 28，原记录差异 0，新增 9 个不同账户的 9 条收盘事件。每户 revision 和 generation 各加 1，摘要不变，等待原因和租约清除，详情 stale 为 false，无候选缺数提示。无信号策略未下单，下次到期为 1 月 4 日 15 时。时间为本机观测值。

首次从 12 月 28 日准备 270 日旧历史时，旧程序在 688766 处先行失败，见[历史准备记录](evidence/integration/setup-history.txt)。九户主回放将该样本从 31 日开始，其余 7 个旧样本有历史。另用带三天真实落账记录和待成交订单的 270 日样本覆盖该差异。[旧版](evidence/integration3/pending-old.txt) revision=3、订单=1、成交=0，等待时原检查点不变。[新版](evidence/integration3/pending-new.txt)约 72.16 秒后 revision=4，原订单在 12 月 31 日 09:30 记成交一次，开盘和收盘事件各一，手续费仅 5.00 一笔，历史和摘要不变，持仓存在。再等 18 秒检查没有重复入账。[计数与费用](evidence/integration3/pending-final.txt)依次为修订、代次、等待原因、日结数、订单数、成交数、费用合计。

## AC、场景、命令、预期、实测、结论与证据

|规格与预期|实际结果与用例|结论|
|---|---|---|
|AC-4 等待补数、恢复去重、停止私密跟踪|旧日结及检查点保留。故障回滚、停止、租约接管、过期跳过和不可重复写入由 TestRestart、TestPostCloseAtomic、TestWindowAtomicFailure、TestFiniteLease、TestStoppedLease、TestLateAndCorrupt 及待成交回放覆盖|通过|
|AC-8 首日、同日多只新股、满足窗口|TestFiniteIdentity、TestFiniteMatrix、TestClassify、TestFinitePrefix 覆盖 301698 与 920316，单日及临界窗口符合资格，短历史排除，无上市前填价|通过|
|AC-8 证据不足或冲突、已有跟踪恢复|未来或撤回及冲突资料等待，TestFiniteRetry 只补目录热缓存恢复。TestFiniteLegacy 与两次进程切换验证旧版快照可恢复|通过|
|AC-9 多股缺行情、排名和恢复|TestFiniteMissing、TestFiniteRankControl、TestFiniteMatrix、TestFiniteGapBeforeHalt 检查跨批、逐股缺日、剩余集合排序、订单与 FILTER 恢复，停牌后无伪报价参与|通过|
|AC-9 持仓与待成交、显式引用、整批或全部不可用|TestFiniteSharedCache、TestFiniteProtected、TestFiniteExplicit、TestFiniteRejectsInvalidInputs、TestFiniteBoundary、TestFiniteLongVersion 验证强制等待，故障时不执行部分结算|通过|
|AC-9 内部诊断|TestWindowLogPages、TestFiniteBlockDiagnostics、TestFiniteLog、TestPublicAccess、TestRanks 和实际详情核对覆盖分段、隐私与权限。270 日诊断仅记录 688766 一个缺日|通过|

[常规回归](evidence/integration3/all.tsv)含子测试 691 通过、151 跳过、0 失败。另设独立环境补跑 TestSupplement、TestVerifiedHistorySQL、TestForwardHistoryMarketScale、TestFiniteScale 全部通过。剩余 147 项依赖其他数据库、行情版本、文档等，未验证，不计通过。[竞态回归](evidence/integration3/race.tsv) 68 通过、0 失败、0 跳过。TestForwardReplayParity 及 [HTTP 路由与 RPC 集成](evidence/integration3/gateway.txt)通过。go vet 和依赖文件校验[通过](evidence/integration3/commands.txt)。

[5,577 股压力矩阵](evidence/integration3/TestFiniteScale.txt)的 250 日缺口样本用时 11.65 和 13.94 秒，286 次 SQL，进程最大 RSS 714,473,472 字节。严格对照多日缺行按预期失败，有限窗口保留 5,575 只并选出正确首名。[完整历史压力](evidence/integration3/TestForwardHistoryMarketScale.txt)也通过。本轮两次耗时高于第二轮的 6.33、6.06 秒，仍低于单步 150 秒限制。实测使用 Go 软内存目标，未模拟生产并发，样本不足以判断长期性能。

## 整版清单与验证（retained-v2 生产交付）

- 目标为 github.com/agoXQ/QuantLab，refs/heads/dev，prod/quantlab.wang/backend，手动交付。P=M=908bab73387871a15959639c89672a67305393ed。生产批次 sql-0b46dae-da55eb1-05 对应 0b46dae0，后续合入及归档与已部署代码的差异仅限 OpenSpec。见[生产映射](evidence/integration3/baseline.md)、[冻结前](evidence/integration3/observed9.txt)及[回放后复核](evidence/integration3/observed10.txt)。
- 仅 fix-forward-ipo-window。第 1 代开发起点 2582ccb1，来源 3198b034 和 7ef9b358f1bc8cf8bda91d5baad36edc2b28d6e9。无同版前置依赖、撤销项或前端变更。[状态](evidence/integration3/out-status.json)无未决操作。[试合](evidence/integration3/merge.txt)无冲突，14 个文件，来源完整差异与暂存差异一致，无额外补丁。网关、用户服务和部署文件沿用主干。网关路由、SQL 控制台访问保护及认证回归通过。
- [冻结清单](evidence/integration3/out-freeze.json) R 为 729f3b870d3d54cf7e1818c0ee27d60c66c025140975380a9fe9a96f3e9980ab。H 为 e675dc23ce49dedb517b32cf23cb884274a108ee。树为 395dda95d85cbe886f280bf9bf917616d8530563。
- [testRun](evidence/integration3/out-export-test.json) af1aa1aaa52a4536a448e640f70c8542 位于 /Users/agoxq/.devflow/test-runs/forward-ipo-7ef9b358-03-test。[buildRun](evidence/integration3/out-export-build.json) 3de36c3bd89a43dcaa3f4079f6189b73 位于 /Users/agoxq/.devflow/test-runs/forward-ipo-7ef9b358-03-build。提交和树相同。[命令](evidence/integration3/runbook.txt)及[依赖](evidence/integration3/test-lock.txt)已核对，四份锁文件摘要清单 SHA-256 为 be5274f7593e3c8a2f936e89242db9e3f93bd8170ce30adf89a8dd2cfa1f97d9。
- [Linux 构建](evidence/integration3/build.txt)使用 CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -mod=readonly -trimpath -buildvcs=false -ldflags='-s -w' -o dist/backtest ./app/backtest。制品 SHA-256 为 e6967c799ceb20496a5e45265c15cf938958b1f925acb2c15095fb4989f5f420。制品仅保留用于追溯，未部署。

## 遗留风险及复验

第一轮 R=a35541581ab29884f1b7e1810c17684497304c19ed336fbd2a02e4d772b98385、H=2e3d055ec4d63c63a654eee638b362ee38a7ccf1。[首轮失败](evidence/integration/failed-state.txt) 7 条确认成功，另 1 条等待 688766，测试提前停止打断最后一条。已回 Coding 补充两种窗口的失败用例并修复。第二轮以新目录重新导出、构建及验证，未继承第一轮结果。外部待成交用例首次编译有未用导入，去除后重编，编译问题不作为业务失败或成功证据。

[第二轮报告](test-report-round2.md)保留了并行网关发布引起的基线变化及兼容性复核。生产网关已合入 dev 并归档，第三轮从新基线重新试合、冻结、分别导出测试与构建目录、重建跟踪样本并执行回归。前两轮不作为本轮验收依据。实际账户恢复情况须在取得独立生产授权、完成部署后再只读核对。
