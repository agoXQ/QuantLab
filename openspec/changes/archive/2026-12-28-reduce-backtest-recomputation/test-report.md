## 环境与版本

候选 QuantLab `e090262dc3035d9fc0b030566d92f60dcd1b5fbb`。2026-12-26，Test 准入已通过。测试和构建各从复核后的同一候选导出。

|项目|记录|
|---|---|
|运行环境|macOS arm64，Go 1.25.0，PostgreSQL 16.16，临时容器独立分库，测试用合成行情|
|代码|基线 `62e483567c827f692e1efad228fa04eff9852fad`，候选树 `5b5bdb94a48f80552dcc7655c384905af46158de`，generation 1|
|Test run 1|`/private/tmp/QuantLab-reduce-backtest-recomputation-e090262-test-1`|
|Build run 2|`/private/tmp/QuantLab-reduce-backtest-recomputation-e090262-build-2`|
|依赖核对|两份导出逐项相同，go.sum 为 `a4a05f77d4f65d917b8f7bc4c426392f9c6b74a3048982dce7ddd875add72c44`，go.work.sum 为 `195d7f5ee62a71af4f042b67dfd31aa1a06b04379abccc133fd53b1fa0f80c8a`|
|本机构建|dist/backtest 为 `6cffa8854d15af2928127b566e0ffb109ac50808715397acb79f6ecdbcf4803a`，dist/mcp 为 `fc9b8ff8842252ffc51de9b87d10ec24cdf6a7c1da0bdfc3f0813707ccca6d24`|
|本地验证包|dist/backtest-mcp.tar 为 `c2bfbaf9b6738110c120a65941be9838471dd5030cfa4dfafe536f2de3bc5e23`。包含两份本机制品、0006 迁移与内部路由配置，未用于生产。|

## AC、场景、命令、预期、实测、结论与证据

|AC|测试预期|
|---|---|
|AC-1.1|研究单项不重读行情，五个同池不同规则一次公共扫描和构块、五项独立提交。修订仅影响新预检。异权、坏块、缺报价、超时和 SQL 错误不会产生伪成功。|
|AC-1.2|已终结或未领取的新任务回收原始明细，保留报告与比较语义。有效失败重试沿用原始输入，过期或损坏拒绝，重试与回收冲突不会阻塞其他项目。|
|AC-2.1|同日同窗同周期只计算一次，跨 60 日边界、缺口或未来改价时与旧可见窗口等价。|
|AC-2.2|上下文不同不共用，复杂公式回退。V2 按全池求值，所有有序业务输出一致，注入差异能定位。|
|AC-3.1|四种固定输入各五对冷、热。五年五策略冷态准备、V2 冷态执行各不超过 70%，各组端到端和最大 RSS 不超过 105%，完整性与环境证据齐备。|

### 候选复验结果

[原始输出](benchmarks/candidate-results.txt)按命令分段收录。未配置其他外部环境的可选长测不计入已执行数。常规 Go 测试 36 个包通过，定向竞态测试 6 包 41 例通过，定向交易与公式 11 例通过。另测领取保护、全池 V2 及四次集成故障与修订。离线迁移和路由 5 例、计量与判定工具 7 例、静态检查和本机构建通过。

|AC|实测及结论|
|---|---|
|AC-1.1|**通过**。CoverageSource、PreparedSourceReplay 及 SharedBatchData 验证同一次完整读取，五份独立证明，72 行、3 块。SharedBatchRevision、PreviewDailyFrontier、VerifiedHistorySQL、SharedBatchFaults 与 SharedSourceTimeout 覆盖同价修订、异源、缺失引用、错误权限、SQL 失败及共用读取超时。TestResearchRun 的 revisions、pre-corrupt、post-timeout 分别通过，注入的读错误没有成功报告。|
|AC-1.2|**通过**。PreviewDeliveryUpgrade、PreviewAcknowledgementAndLoss、PreviewActivation、CompactRelease 和 CompactComparison 验证旧数据兼容、未领取保护、共享引用、回收和结果比较。RetryIntegrity、RetryExpiry、RetryConcurrentCollection 与原始重试核验损坏和期限。TestResearchRun 的 retry 通过，开发阶段曾阻塞 120 秒的并发回收已在干净候选复验，用例耗时 5.33 秒。|
|AC-2.1|**通过**。DailyCloseSinglePoint、Sharing、ActualWindows、Visibility 覆盖同日同窗、交易日边界与未来数据。3,000 只 V2 的 MA 点数由 32,934,000 降至 714,000，历史行情转换量由 16,728,000 降至 0。|
|AC-2.2|**通过**。DailyCloseContextIsolation、Fallback、V2Rotate、RecomputationTrace 和 ReplayMADigest 通过。全池 120 日运行 87 笔成交，逐日逐笔对照零差异。仅计算持仓的反例变为 300 笔，首差定位到 2024-02-29、000011 的退出规则信号。|
|AC-3.1|**阻塞**。小样本验证了四组采集和判定，完整的五年五策略同机固定数据和资源证据不足。不能以历史跨机耗时或短样本签署性能验收。|

### 命令与数据隔离

测试命令在 run 1 根执行。QL_TEST_PG 和 COVERAGE_SCAN_TEST_DSN 各自使用独立临时库。竞态组另给 REPLAY_TEST_DSN 分配新库。PreviewActivation 和四次 TestResearchRun 的 MCP_TEST_DSN 各用不同空库。以下省略本地连接串，最后一条命令逐次单独设置 QL_REPLAY_CASE=retry、QL_REPLAY_CASE=revisions、QL_FREEZE_FAULT=pre-corrupt、QL_FREEZE_FAULT=post-timeout，均退出 0。

```sh
go test -p 5 -count=1 ./app/backtest/... ./app/mcp/... ./app/formula/... ./app/market/infrastructure/postgres ./pkg/replaymetrics
go vet ./app/backtest/... ./app/mcp/... ./app/formula/... ./app/market/infrastructure/postgres ./pkg/replaymetrics
go vet -tags=integration,replaybench ./app/backtest/tests
go test -count=1 -tags replaybench -v -run '^Test(DailyClose.*|Recomputation.*|ReplayMADigest)$' ./app/backtest/tests
python3 -B deploy/production/mcp/test_release.py
python3 -B -m unittest discover -s scripts -p 'test_replay*.py'
go test -p 1 -race -count=1 -timeout 120s -v ./app/backtest/internal/svc ./app/backtest/internal/server ./app/backtest/infrastructure/frozen ./app/market/infrastructure/postgres ./app/mcp/interfaces/transport ./pkg/replaymetrics -run '^Test(PreviewDailyFrontier|VerifiedHistorySQL|Shared.*|Prepared.*|SlotDeadline.*|DaySpool.*|FrozenMarket|Coverage(Source|Compatibility|CodeSets)|PreviewDelivery.*|PreviewAcknowledgement.*|Retry.*|OriginalVersionRetry|Compact.*|Preflight.*|ScheduleSignedPreflight|SixBatchItemsQueue|WarmupGroups|Observation)$'
go test -race -count=1 -v -tags=integration ./app/mcp/interfaces/transport -run '^TestPreviewActivation$'
QUANTLAB_MA_FULL=1 go test -count=1 -v ./app/backtest/tests -run '^TestDailyCloseV2Trading$'
go test -tags=integration -count=1 -v -timeout=150s ./app/backtest/tests -run '^TestResearchRun$'
```

run 2 的构建命令如下。锁文件与测试目录的摘要相同。

```sh
shasum -a 256 go.mod go.sum go.work go.work.sum
mkdir dist
go build -trimpath -o dist/backtest ./app/backtest
go build -trimpath -o dist/mcp ./app/mcp
tar -cf dist/backtest-mcp.tar dist/backtest dist/mcp app/backtest/migrations/0006_preflight_delivery.sql deploy/production/mcp/internal.conf
shasum -a 256 dist/backtest dist/mcp dist/backtest-mcp.tar
```

### 独立版本的配对复验

每个单元五对交替执行，冷态每次新进程，热态各自保持进程，初次预热计入首轮。分母为优化前的独立基线。各组内输入与业务输出摘要相同，无缺失报告、重复计费或超时。

|负载|冷或热|端到端中位，毫秒|候选耗时占比|最大 RSS，MiB|候选内存占比|
|---|---|---:|---:|---:|---:|
|同池五项|冷|2,408.77 → 2,423.56|100.61%|58.02 → 57.66|99.38%|
|同池五项|热|2,410.47 → 2,407.85|99.89%|60.23 → 60.05|99.69%|
|普通单任务|冷|63.57 → 59.72|93.95%|47.34 → 46.64|98.51%|
|普通单任务|热|55.27 → 52.65|95.27%|52.83 → 50.80|96.15%|
|研究单任务|冷|107.98 → 110.11|101.98%|52.89 → 53.27|100.71%|
|研究单任务|热|95.49 → 94.21|98.66%|58.83 → 58.81|99.97%|
|双均线 V2|冷|1,660.51 → 251.08|15.12%|399.84 → 281.52|70.41%|
|双均线 V2|热|1,647.37 → 233.27|14.16%|488.62 → 334.45|68.45%|

五项冷态预检中位数 **2,021.54 → 2,031.41 毫秒**，候选为基线的 100.49%，未达到 ≤70% 的目标。两侧均按既有 2 秒间隔轮询，16 只 × 12 日的合成样本耗时由这一等待主导。没有扣除等待，也没有修改轮询参数。对同一批五策略，旧版每项各做覆盖和构块两次完整行情读取，按区间折算共 10 次，新版共 1 次。读取行数 11,520 → 1,152，构块 15 → 3。这里的完整读取按同一行情区间计数，旧版分块 SELECT 另有 15 次。字节计数只覆盖打包行情，未测旧版构块查询的传输字节。新方案冷态临时写入中位 76,043 字节，业务库逻辑增量 185,730 → 186,680 字节，回收后实测原始输入留存 0。该夹具无额外指数或停牌明细，含这些明细的回收另由 CompactRelease 验证。

V2 使用 3,000 只 × 120 日、双均线及真实执行器。两构建均用 native，冷态耗时减少 84.88%，热态减少 85.84%。含两轮预热，22 次执行的完整业务摘要为 `86ec90fae4d1e26b7bb1384e8eaa09200b47160522d8a08906ff8d17962cc375`，每次 87 笔成交。服务端对照使用已持久化的解释、有序订单、关联成交、逐日组合和报告。其完整未舍入内部状态未单独采集，不能代替正式对照。

[首轮同构建诊断](benchmarks/README.md)中普通热态为 109.53%，在独立版本对照中为 95.27%。首轮超限未复现，保留两轮数据，不择优据此验收。首轮对照已共用新版单次扫描，因此同池基数是 5 次。独立版本原始实现每项另读一轮行情，故为 10 次。

**复算与证据**　用 git archive 从上述基线另取干净副本。复制候选的 pkg/replaymetrics/metrics.go、app/backtest/tests 下的 service_test.go、recomputation_test.go、replay_ma_worker_test.go、daily_close_replay_test.go 和 replay_service_bench_test.go，以及 scripts 的 replay_bench.py、replay_service_pairs.py。对基线副本应用 [观察差异](benchmarks/baseline-observers.diff)，原引擎只计数，旧版不具备的流式 RPC 名称在测试拦截器用同值字符串代替。服务测试脚本按每轮版本选择对应制品。两版本使用相同的时钟、计数策略、输入、单 worker 和解释设置，进程级 RSS 由 getrusage 读取。数据库位于同一临时实例，每个服务测试进程使用独立空库，未额外清除数据库缓存。

在基线副本和 run 1 目录分别执行以下两条编译命令，REV 分别取 62e4835 和 e090262。V2 由候选测量脚本运行。服务测量在对照目录运行，提供 36 个全新空库。最终统计使用候选的判定工具。原始日志保留在规格主仓。

```sh
go test -c -tags replaybench -o /private/tmp/bt-${REV}-v2.test ./app/backtest/tests
go test -c -tags=integration,replaybench -o /private/tmp/bt-${REV}-service.test ./app/backtest/tests
python3 -B scripts/replay_ma_pairs.py --base-binary /private/tmp/bt-62e4835-v2.test --candidate-binary /private/tmp/bt-e090262-v2.test --output /private/tmp/reduce-bt-native-v2.jsonl
python3 -B scripts/replay_service_pairs.py --empty-databases /private/tmp/reduce-bt-native-databases --output /private/tmp/reduce-bt-native-services.jsonl
python3 -B scripts/replay_bench.py --diagnostic /private/tmp/reduce-bt-native-v2.jsonl /private/tmp/reduce-bt-native-services.jsonl
```

|证据|SHA-256|
|---|---|
|[配对汇总](benchmarks/native-summary.json)|`89455c0c5336f7da4ccfcc3cb0bb4ba8838a4a798b54ef90db872fab57d5f015`|
|[三组服务逐轮记录](benchmarks/native-services.jsonl)|`35c7b4920f90311a07c04a8f44dd3a62a147c0c8e28385f7d85144c7c3a2885f`|
|[V2 逐轮记录](benchmarks/native-v2.jsonl)|`080e6fb7058f83b61cef8754ce14d0bd9a6e9c6b27fa7fe65fa22b6f0bd8526f`|
|[基线观测补丁](benchmarks/baseline-observers.diff)|`fe3684d49614c8be74a406488ffeacd1f959496dec4f39eb267480986a832c94`|

## 遗留风险及复验

- AC-3.1 尚缺 2021–2025 年至少 5,000 只、同池五个策略的隔离固定输入。其他需求历史样本的线上读取和补充包仅获该需求授权。本次没有使用其数据、生产数据库或线上凭证。
- 准备数据副本和固定策略清单后，按 D9 分开采集服务与数据库资源、临时峰值、逐阶段时间、完整有序结果与慢轮次，再对全部指标复验。若全量准备仍超限，须回到 Coding 排查读取、构块、逐项发布与轮询等待的占比。不得按读次数推断端到端提速。
- 本地运行仅验证 macOS 制品，未执行生产安装、代理切换、正式平台构建或发布。回测库迁移 0006 应先于新协议启用。对历史任务没有清理或改写。产品验收和生产审批未登记。


## 追加压力测试 · 2026-12-26

[压测结果与复测步骤](benchmarks/pressure-20261226/README.md) · [交互图表](benchmarks/pressure-20261226/pressure.html) · [文件摘要](benchmarks/pressure-20261226/SHA256SUMS)

按用户本次要求复用同一候选及独立基线。检查确认候选与既有 reviewed 摘要一致，Test 准入通过。导出 run 3 `/private/tmp/QuantLab-reduce-backtest-recomputation-e090262-test-3`，run 4 `/private/tmp/QuantLab-reduce-backtest-recomputation-e090262-build-4`，树、提交、依赖锁同前。仅通过 Go 测试覆盖文件调整夹具的证券数、日期、全程测量上限和流式摘要。业务超时、单用户队列、轮询与执行路径不变。临时夹具首编译因整型推断与 int64 不符而中止，显式指定 int64 后两侧编译成功。该环境准备过程未计入样本。回测和 MCP 构建与 run 2 字节一致，run 4 附 V2 测量程序的本地包为 dist/pressure.tar，SHA-256 为 `076c04cd555be17f91bdd4008010d49906ad72965cf6330c4f1027b79dbc8f2f`。

- AC-1.1 与 AC-1.2　5,000 只 × 1,304 个模拟交易日、另含 60 个预热交易日。五对均成功，候选每批只读完整区间一次。首对各产生五份报告，核对账单、订单关联、成交、逐日组合和持久化业务摘要一致，回收后原始输入逻辑留存 0。
- AC-2.1 与 AC-2.2　3,000 只 × 120 日 V2 并发从 1、2、4 到 6，每档 10 轮，共 130 次计量及 13 次预热。结果摘要均一致，各 87 笔成交。
- AC-3.1　五对冷态预检中位数 114.11 → 18.06 秒，首对端到端 202.00 → 61.51 秒。新版在此合成负载达到了预检耗时预算。与前次 16 只短样本的差异见各自记录。此次仅首对执行至报告可读，未开展全套真实历史数据冷、热对照，保留 blocked。没有发布、修改线上参数或迁移历史数据。

## 行情分窗诊断 · 2026-12-26

按用户「继续深入分析一下行情加载和分窗读取」的要求补测。见[诊断和优化建议](benchmarks/loading-20261226/README.md)、[逐次样本](benchmarks/loading-20261226/samples.jsonl)和[文件摘要](benchmarks/loading-20261226/SHA256SUMS)。

- 候选复核和 Test 准入通过。另行导出 run 5 `/private/tmp/QuantLab-reduce-backtest-recomputation-e090262-test-5` 和 run 6 `/private/tmp/QuantLab-reduce-backtest-recomputation-e090262-build-6`。二者提交、树和依赖锁均与前述候选一致。构建命令 `go build -trimpath -o dist/backtest ./app/backtest && go build -trimpath -o dist/mcp ./app/mcp`。两个制品均与 run 4 字节一致，[摘要清单](benchmarks/loading-20261226/build.sha)中 dist/backtest 为 `6cffa8854d15af2928127b566e0ffb109ac50808715397acb79f6ecdbcf4803a`。
- 测试在独立目录通过 Go overlay 加入探针及局部对照。令 `$root` 为测试导出、`$prior` 为上次压测目录。顺序为 `python3 -B analyze.py "$root" ref && VARIANT=ref bash launch.sh ref01 candidate 5000 2021-01-01 2025-12-31 batch 1 1 && bash variants.sh "$root" && bash extra.sh "$root" && bash checks.sh "$root" && python3 -B summarize.py "$prior"`。夹具、数据库限制和各临时原型详见诊断报告。诊断期间提前读取正在写入的 sql01 日志时，汇总器按预期拒绝未完成样本。全部进程完成后重新核对原始记录通过。
- AC-1.1、AC-1.2、AC-2.1 的补充观察　研究组 7 批 35 份和普通组 2 份报告。两类各自的输入与输出摘要一致，研究组每批 85 笔，普通单任务 20 笔，回收后均无复核输入。读路径缺失、损坏、取消和零字段等用例通过。两套后端相关包各通过 39 个顶层用例。没有变更既有功能结论。
- AC-3.1 保持 blocked　研究组带探针对照和组合原型各两次，平均加载 21.92 → 15.40 秒，端到端 63.81 → 52.31 秒，平均峰值 RSS +4.19%，首对 +7.94%。普通回测一对加载 17.31 → 14.05 秒。合成诊断和临时原型不能替代真实候选验收。未改业务实现、候选、审批或上线配置。独立合成库已回收。

## Test v2 · 2026-12-26 真实行情冷热对照

**AC-3.1 通过**　[详细报告](benchmarks/history-20261226/README.md) · [测试前封存](benchmarks/history-20261226/plan.md) · [判定结果](benchmarks/history-20261226/verdict.json) · [逐轮资源](benchmarks/history-20261226/rounds.csv) · [离线验证](benchmarks/history-20261226/verify.py)。此次仅确认性能和相同输入下的结果一致性。AC-1.1、1.2、2.1、2.2 在这个候选上的正式功能验收仍为 untested。此前章节保留历史版本结论。

### 环境、版本与命令

- generation 1，基线 `62e483567c827f692e1efad228fa04eff9852fad`，候选 `0e16491f55694ee0b64c53e0c6fc9b7fefcc60b9`，树 `721efbb08b36432f41eb97340b1cf1c0e82d068e`，候选摘要 `7bd9b1b603a7d9954493e992cc937482eb26487f7fc2ba1f75be38d996ab9a64`。
- Test run 7 在 `/private/tmp/QuantLab-reduce-backtest-recomputation-0e16491-test-7`，Build run 8 在 `/private/tmp/QuantLab-reduce-backtest-recomputation-0e16491-build-8`，由同一候选分开导出，分别见 [7](benchmarks/history-20261226/checks/export7.json) 和 [8](benchmarks/history-20261226/checks/export8.json)。两侧 go.sum 和 go.work.sum 一致，[SHA-256 校验清单](benchmarks/history-20261226/checks/build.sha)包含依赖及两个本机构建制品。
- 测试为本机 Go 1.25.0，darwin/arm64，16 GiB，PostgreSQL 16.16 专用容器 4 核 4 GiB。行情库默认只读，冷进程用独立结果库，热进程各自复用，单 worker。用户对历史补充材料的授权仅限此次隔离压测，先验摘要后使用。临时数据库和新增数据明细已回收。
- 在 run 7 执行 `go test -count=1 -tags=integration ./app/backtest/tests -run '^TestReplayWindowDifferential$' -v`、`go test -count=1 ./app/backtest/infrastructure/frozen ./app/backtest/application/backtest ./app/backtest/infrastructure/marketdata ./pkg/replaymetrics`、`python3 -B -m unittest discover -s scripts -p 'test_replay*.py'`。预期逐窗和异常输入对照一致、缓存边界与统计拒绝条件生效。[数据库差分](benchmarks/history-20261226/checks/diff.log)、[4 包测试](benchmarks/history-20261226/checks/related.log)、[21 项统计测试](benchmarks/history-20261226/checks/stats.log)通过。未重跑本版全部功能回归。
- 在 run 8 执行 `go build -trimpath -o dist/backtest ./app/backtest && go build -trimpath -o dist/mcp ./app/mcp`，成功。dist/backtest 摘要 `5e1e4c547a8fb762070c2e873a20eee1dd4178fba84793c2901fcec7855633e8`，dist/mcp 摘要 `436748d48cb0577b031647088989c3e1ed936ed0bd62108814c09ed2f1c43c6e`。本机构建未发布。
- 在本次隔离目录，用 `git archive 62e483567c827f692e1efad228fa04eff9852fad` 导出原版，`bash prepareOrig.sh` 仅加对照计数与测试入口。执行 `python3 -B compile.py observed-base base a1` 和 `python3 -B compile.py "$test7" candidate b1`，两侧用相同流式观察覆盖和 `go test -c -overlay … -tags=integration,replaybench`，关闭逐股重型计时。实测为该测试制品，非 run 8 分进程部署。全矩阵由 `python3 -B -u run.py hist01 9f9d97ed5e1076d68b02f7cf6f1a67d202e48d16bfa7d9fe99e4ae5d54a1a439`、[独立 V2 运行](benchmarks/history-20261226/v2/README.md)与 `python3 -B "$test7/scripts/replay_bench.py" --manifest plan.json paired.jsonl` 完成。paired.jsonl 依序拼接两组配对文件。判定器退出 0，[独立复查](benchmarks/history-20261226/audit.log)通过。仅临时汇总工具初版对普通任务配置字段作了错误假设，已核验两版的实际读取设置并更正汇总，不影响预先封存的口径、正式判定和实测数据。

### 预期与实测

各组冷、热 5 对 AB/BA 轮换，热态每版本 1 次额外预跑计入成本。2021–2025 年未复权日线 5,166 只，1,212 个交易日，研究含 60 日预热，共 5,886,929 行。普通、研究、同池五项 66 次真实行情执行、154 份报告，另有 22 次固定 V2 模拟夹具执行。实际输入、有序信号、逐日逐笔未舍入轨迹、报告和比较一致，原始输入回收后为 0。未发生 OOM、丢任务、重复计费或缺失采样。

五项冷态完整准备 148.16 → 20.06 秒，每次扫描一次，V2 冷态执行 1,815.30 → 246.07 毫秒，均在原版 70% 以内。八组端到端中位耗时和应用组内最大 RSS 均未超过各自基线 105%。真实组应用最大 RSS 下降 12.4%–24.2%。五项冷、热 PG 核秒累计各减少 84.23%、83.91%，研究单项减少 41.78%、40.00%，普通减少 18.19%、17.50%。

**容量风险**　两个服务共享进程的高水位只能按整体比较。普通回测数据库平均核数上升约 48%。五项热态 PostgreSQL 含文件页的组内采样峰值 3,899.31 → 4,095.27 MiB，增加 5.03%。容器全生命周期确实触及 4 GiB，无交换或 OOM。受控单 worker 的通过结论不等于生产并发安全。后续应优先验证全池预检的聚合与排序落盘。

## Test v2 · 2026-12-26 数据库读取诊断补充

详见[预检与普通行情查询的对照](benchmarks/pg-read-20261226/README.md)。按 AC-3.1 追查现有版本 `0e16491` 的资源开销。复算上轮候选侧 33 条真实服务记录，预检占五项 PG 总 CPU 约 71.8%，研究单项约 92.2%。全部 22 个研究样本的最高容器采样点都在预检期间。普通组未观察到临时文件。

提取既有测试导出 run 7 的 SQL 片段，在独立 PG 16.16 合成库对照按股票和按日期两种布局，4 核 4 GiB，5,000 只，72 次计时、4,442 个采样点、22 次输出核对。命令、预期、错误和局限见详细报告。128 只分批聚合使匿名峰值从 295.70 / 1,126.55 降至 74.36 / 82.84 MiB，未观察到临时文件。普通 128 只减列和移除整批排序使容器 CPU 降低 34.84% / 47.37%。协议、时段和应用工作不同，这些数据不能代替真实端到端回归。未改候选及构建，不重判 AC 或沿用历史包授权。隔离临时库已回收。

## Test v4 · 2026-12-28 · 0630438

**验收未通过，退回 Coding。** 四项功能检查通过。原版八组对照达标，但上一版增量的普通冷态在两个独立六组试验中分别出现数据库和应用峰值超线。不得以扩样或原版的成绩替换首次失败。没有产品验收、合并、推送或生产操作。

### 范围与来源

测试对象为 QuantLab generation 1 复核候选 `0630438680f2b79cf29eb7f9d5bbac037af48dd6`，树 `204ceffacfae56a2da4e7da9a25a7b4d4fc37d3c`，候选摘要 `0a8e5b5a45afc6dabea8b17636bff7930e9bd2040c820bbc79cda3f06e46db76`。测试 run 9 与构建 run 10 在不同空目录导出，逐项核对 isolation.json 和[依赖锁](benchmarks/acceptance-v4-20261228/locks.sha)。用户的「可以」用于继续上线前检查，对补充数据的答复为「允许，仅限本次隔离验收」。只在本轮本机实例使用，临时明细已清理。

- [预先写明的验收条件](benchmarks/acceptance-v4-20261228/expected.md)、[全量结论与复核方法](benchmarks/acceptance-v4-20261228/README.md)、[逐组表](benchmarks/acceptance-v4-20261228/tables.md)、[359 份证据的清单](benchmarks/acceptance-v4-20261228/SHA256SUMS)，清单 SHA-256 为 `7a6b6e8581756e1fec22bf7487467917bec8c80e0ef728189bbedbf8486c6311`。
- 测试环境为 darwin/arm64，Go 1.25.0，GOMAXPROCS=6，GOGC=100，GOMEMLIMIT=2600MiB，PG 16.16 独占 4 核、4 GiB。冷态重启应用，热态同进程计预跑，数据库保留自然缓存。真实历史为 2021–2025 年 5,166 只、1,212 日，含预热 5,886,929 行。摘要核对、筛选、复跑、失败及限制详见完整报告。
- 构建为 linux/amd64，无 CGO。包内有 backtest、mcp、0006_preflight_delivery.sql 及 internal.conf。[四项与归档摘要](benchmarks/acceptance-v4-20261228/build.sha)复核一致。测试运行平台与交付目标不同，未做生产 Linux 启动冒烟。未核实当前生产基线、机器容量、线上实际表锁或备份。

### 逐项检查

|必要项|预期及实测|状态|
|---|---|---|
|AC-1.1|共享仅限同批同输入。研究单项与五项准备均完整扫描一次，候选冷态 57 批、各一次元数据与补证查询，分别有 124、620 次校验读取。严格模式、修订、依赖缺失、取消、损坏和超时行为正确。[场景](benchmarks/acceptance-v4-20261228/tdd/extended/scenario.log)及[并发取消](benchmarks/acceptance-v4-20261228/tdd/feature/concurrentlife.log)通过。|pass|
|AC-1.2|最后有效引用解除后释放，旧报告、预检和有效失败重试受保护。终态原始块保留计数为零。首轮因 frozen 还有独立连接变量跳过 19 项，未计通过。[另建独立空库重跑 41 项](benchmarks/acceptance-v4-20261228/tdd/extended/frozen2.log)无跳过。重试、领取与 ACK 验证通过。[旧库备份恢复及 0006 重入](benchmarks/acceptance-v4-20261228/rehearsal.log)核对两个索引、约束和旧行。|pass|
|AC-2.1|MA5/60 末点复用不影响各日可见结果。边界、轮换、可见性、上下文隔离与回退[回归通过](benchmarks/acceptance-v4-20261228/tdd/feature/strategy.log)。3,000 股实跑 87 笔成交，错误地仅看持仓的反例能定位首个信号差异。|pass|
|AC-2.2|[窗口与交易差分](benchmarks/acceptance-v4-20261228/tdd/feature/integration.log)和 [V2 冷热](benchmarks/acceptance-v4-20261228/v2/README.md)通过。三套完整历史服务试验和两次扩样合计 238 次请求、502 个独立操作，实际输入、逐笔轨迹、有序信号、报告摘要均一致，无重复计费。|pass|
|AC-3.1|对 62e4835 的 8 组通过，五项冷准备 122.14 → 16.05 秒，V2 冷执行 1.668 → 0.225 秒。对 0e16491 的[首次增量](benchmarks/acceptance-v4-20261228/increment/verdict.json)普通冷态 PG 同点匿名加共享峰值 570.29 → 602.14 MiB，为 105.586%。[完整复跑](benchmarks/acceptance-v4-20261228/isolated/verdict.json)同组应用 RSS 362.98 → 383.50 MiB，为 105.652%。各超出 105% 上限，均保留。两次独立 10 对扩样均未重现超额，首次扩样还有 CPU 方向反复。[原始反例复核](benchmarks/acceptance-v4-20261228/reproduce.log)可离线重放。|failed|

### 命令与复验

在专属树通过 Test 检查后，使用 `python3 scripts/devflow.py candidate --root . --change reduce-backtest-recomputation --change-root /Users/agoxq/Documents/Project/QuantLab --action export --commit 0630438680f2b79cf29eb7f9d5bbac037af48dd6 --path <全新运行目录>` 分别取得[测试导出](benchmarks/acceptance-v4-20261228/export9.json)和[构建导出](benchmarks/acceptance-v4-20261228/export10.json)。以下为本次执行索引，环境 T、B、E、X、H 分别指向测试导出、构建导出、本轮证据目录、独立临时目录、2026-12-26 验证资料目录。完整参数、试跑及失败输出见同名脚本和日志。数据授权不跨轮次延续。

1. 用 `bash setup.sh` 和 `bash input.sh` 在专属容器导入。派生汇总路径差异经 `python3 -B "$E/recheck.py"` 验证后，从 seed、addon、filter 继续。执行 `python3 -B population.py` 校验真实批次及窗口。核对开始及结束摘要。
2. 执行 `bash functional.sh`、`bash frozen-recheck.sh`、`bash rehearsal.sh`。其中 regress.sh 跑 Go 包回归、竞态、vet、63 项 Python 判定测试、故障注入、重试和修订。另跑 5 项代理检查、ACK、领取和迁移。保留首次跳过的退出码和补跑证据。
3. 执行 `bash workers.sh`、`python3 -B seal.py`，独立 V2 按子计划生成 20 条配对含 2 个嵌套热预跑。普通和研究试跑通过后，`bash run-all.sh` 先后调用 `replay_history.py --formal-v4` 与 `--increment-v4`，均显式传完整复核提交。返回码分别为 0、1。执行 `python3 -B extend.py`、`bash isolate.sh`、`bash rss-check.sh` 独立复验，六组复跑的判定码仍为 1。核对 `maintenance.sh`、`analyze.sh`、`end-check.sh` 证据。[复核命令](benchmarks/acceptance-v4-20261228/README.md)不需要原始行情。
4. `bash build-linux.sh` 在 B 以 `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -p 5 -trimpath -ldflags='-s -w'` 分别构建两个服务。保留构建目录内 `dist/backtest-mcp-linux-amd64.tar`，SHA-256 为 `6d02051ab983de89408a39032ad4dbda9edebba6a79b4c63af3de6d11ae8ae0e`，仅为未获准发布的候选制品。

### 风险与下一步

首轮旧结果库的自动分析与数据库峰值同时发生，单独分析解释表可复现约 31 MiB 的增长。无法从原始容器指标逐进程扣减。普通冷态 RSS 峰值和外部采样一致，仍需定位最后几个窗口至持久化的对象存活和 GC 时点。保留此前 D30 单段暂停和合成日期布局 CPU 波动。先复现修复并重新验收。已有升级脚本没有覆盖独立 MCP 和内网路由，精简后旧读者回退也未证明安全。生产基线、目标环境授权、真实备份和兼容回滚仍待验证。

交接检查　OpenSpec 严格校验和专属树 Test 准入通过，仅证明流程材料具备。prepare-release 因缺少从目标环境实测的基线退出 3，未传入推测的提交号。gates.json 所列本地对照基线仅用于测试追溯。未进入发布准备。

## Test · generation 2 · 2026-12-28 · 3172430

**新候选独立验收通过。** [复验报告](benchmarks/release-g2-20261228/README.md)、[正式八组](benchmarks/release-g2-20261228/accepted/verdict.json)、[真实增量六组](benchmarks/release-g2-20261228/increment/verdict.json)和[完整对照表](benchmarks/release-g2-20261228/tables.md)。保留 0630438 历次失败，本次据新实测判断。

以生产实测基线 2f0660472f03bc0bde404589f5c210f6a866cb66 承接线上续签。已核实 4 个逐提交差异和 817072 字节完整差异。独立运行 candidate --action export --commit 3172430f9b3f262324af8fe918dd8daffcce5bc0 得到运行 11、12，树 5e6371d5db59f02cae34f79979c788f7430be7bc，摘要 0a8e5b5a45afc6dabea8b17636bff7930e9bd2040c820bbc79cda3f06e46db76。构建执行 bash build-linux.sh 和 python3 -B package.py，交付 [release.sha](benchmarks/release-g2-20261228/release.sha)。锁与上轮相同。验证脚本在本轮证据目录，实际命令为 bash functional.sh、bash rehearsal.sh、go test -race -count=1 -v -tags integration ./app/mcp/infrastructure/oauth -run '^TestRefresh'、python3 -B -m unittest discover -s scripts/mcp、bash input.sh、python3 -B population.py、bash workers.sh、python3 -B seal.py、V2 子计划、bash run-all.sh、bash restart.sh、python3 -B audit.py 和 bash end-check.sh。

|检查|测试条件和实测结果|判定|
|---|---|---|
|AC-1.1|单项与同池批量完整扫描一次。预检、缺失、并发、修订、损坏和超时按预期隔离，所有输出摘要一致。|pass|
|AC-1.2|预检领取、重试、终态释放和并发取消通过。空库备份恢复、0006 重入、两个索引和凭证保护通过。独立 MCP 保留上线修复，6 项 Go 续签用例、12 项本地授权夹具通过。|pass|
|AC-2.1|移动均线末点、边界、预热、窗口可见性、上下文及回退断言通过，完整回归、竞态、静态检查通过。|pass|
|AC-2.2|真实服务逐笔、有序信号、持仓、资金和报告比对无差异，308 个独立操作，反例测试可识别错误。|pass|
|AC-3.1|首轮五项热态因原版采样缺口拒收，重跑双方整组。正式八组有效，专项准备及执行分别为原版 15.02%、14.09%，耗时和 RSS 全在 105% 以内。D22 六组独立判定无超额和方向不确定。|pass|

备份还原及迁移为隔离演练。生产真实备份、互斥与切换后验证按用户指定条件另核实。本机单工作进程结果不能代替生产并发容量验证。
