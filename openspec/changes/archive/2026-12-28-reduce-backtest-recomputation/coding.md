## 实现版本与范围

QuantLab，generation 1，分支 `codex/reduce-backtest-recomputation-1`，基线 `62e483567c827f692e1efad228fa04eff9852fad`。所有命令在专属工作树根执行，记录开发回归，正式候选验收另计。PG 记录中的 QL_TEST_PG、MCP_TEST_DSN 与 COVERAGE_SCAN_TEST_DSN 指向独立临时 PostgreSQL 16 的分库。

## 任务、AC、测试路径与 Red / Green / Refactor 证据

### 1.1 AC-2.2 · 交易等价（D8、D9，G2，无依赖）建立逐日逐笔对照

`go test ./app/backtest/tests -run '^TestRecomputationTrace$' -count=1` 首次丢掉卖出信号却返回 nil（2024-02-29，000010）。在 `recomputation_test.go` 记录真实 V2 执行、逐笔关联和有序信号，补入交换信号、净值偏移一个浮点单位及错误订单关联。双跑与负例复测通过。

### 1.2 AC-3.1 · 配对压测（D9，G3，依赖 1.1）建立双版本观察与采样

`go test ./app/backtest/tests ./pkg/replaymetrics -run 'Test(RecomputationTrace|Observation)$' -count=1` 首次 `lost repeated scans: map[]`。按 context 隔离计量并加锁和复制，接入 Run 耗时及累计分配。复测通过，`go test -race ./pkg/replaymetrics -count=1` 通过。`python3 -B -m unittest discover -s scripts -p test_replay_bench.py` 首轮 6 个无效样本未拒绝。增加输入、阶段、预热和资源证据校验后通过。底层读写及公式点数随对应任务接入。

### 3.1 AC-1.1 · 同批同池（D1、私有 RPC，G1，依赖 1.2）搭建签名批量契约

先用 /private/tmp/ql-del-proto/bin/python -m grpc_tools.protoc -I. --go_out=. --go_opt=module=github.com/agoXQ/QuantLab --go-grpc_out=. --go-grpc_opt=module=github.com/agoXQ/QuantLab api/backtest/v1/backtest.proto 生成新增消息及 Go 桩。系统 protoc 缺 abseil，改用该本机 libprotoc 31.1，插件版本与原产物一致。go test -count=1 ./app/backtest/internal/server -run TestPreflightBatch 原先对五槽的签名篡改、重复槽等仅返回 Unimplemented，私有入口缺两条路由。补验签、约束、按槽累计预算的阶段与独立终帧、精确私有路由，旧单项签名不动。go test -count=1 ./app/backtest/internal/server ./app/backtest -run 'Test(PreflightBatch|PrivateFeeOptions|ResearchTimeout)' 通过，真实 bufconn 五项含单项超时与单项业务拒绝。默认确认接口在实现保护前为 Unimplemented。

### 4.1 AC-1.2 · 终态释放（D5、兼容性、数据迁移与回滚，G1，依赖 3.1）区分旧凭证和新凭证

`QL_TEST_PG=… go test ./app/backtest/internal/server -count=1 -run TestPreviewDeliveryUpgrade` 升级旧库后读到 missing。追加 0006_preflight_delivery.sql 与 embed，原行默认 0，新协议密封写 1，消费限制为 0 或 2。重复迁移、待领取提交拒绝、原重试与签名契约复测 `-run 'Test(PreviewDeliveryUpgrade|OriginalVersionRetry|PreflightBatch)'` 通过。

### 4.3 AC-1.2 · 终态释放（D5，G1，依赖 4.1）用紧凑证据保持查询与比较

`QL_TEST_PG=… go test ./app/backtest/internal/server -count=1 -run TestCompactComparison` 初次缺失 8 项来源、限价、指数、上市与停牌证据。类型化 evidence_v1 保存原摘要、计数与校验和。建单生成，普通 ResolveInputs 清除外来值。原用例与 `TestComparison`、`TestPreviewDeliveryUpgrade`、`TestOriginalVersionRetry`、`TestPreflightBatch`、`go test ./app/backtest/domain/backtestjob ./app/backtest/application/backtest -count=1` 通过，含大整数、篡改检测和三种可比等级。

### 2.1 AC-1.1 · 单次准备（D2，G1，依赖 1.2）从覆盖扫描输出原始行

M 为 `app/market/infrastructure/postgres`，F 为 `app/backtest/infrastructure/frozen`。M/coverage_source_test.go，M 中先运行 go test -count=1 -v -run '^TestCoverageSource$/codes=3' .，旧 PreviewInView 仅输出覆盖摘要，断言报 raw day stream lost rows, precision or nulls: map[] 与 receiver error discarded。实现 PreviewWithRows，在解析完原始 token 后、闭市和补齐之前交付原始数值，长路径保留原 TradingDigest 缺省行为。go test -count=1 -v -run '^TestCoverage(Source|CodeSets|Compatibility)$' . 通过，含 3、999、1000 只及 999 × 2003 个开市日，与旧路径逐字段相同。闭市、空行、空金额、小数精度和写失败均覆盖。 回归见 3.3 行情与仓储命令。

### 2.2 AC-1.1 · 单次准备（D2，G1，依赖 2.1）实现有界暂存及开盘限价核验

F/prepared_test.go，F 中先运行 go test -count=1 -v -run '^TestPreparedOpening$' .，PostgreSQL 计数视图确认窄池和 1000 只严格模式均报 raw day reads = 8, want 4。增加 0600 匿名分段文件与原精度 opening 参数查询。go test -count=1 -v -run '^Test(PreparedOpening|DaySpoolChecksAndCleanup)$' . 通过，两种规模各只读 4 行，撤回、重复、未知限价及开盘证明与旧路径相同。校验截断、摘要翻转、写入故障及目录无留存。最初校验损坏夹具写错尾页，改为对指定桶的摘要字节逐位翻转后复测。补充停牌、取消释放用 TestPreparedSupplementAndCancellation，修复夹具未载入 DDL 后，断言观察到 supplement_queries=2，增加分开的补充查询计数后通过。 回归见 3.3 行情与仓储命令。

### 2.3 AC-1.1 · 单次准备（D2、D3，G1，依赖 2.2）从有效样本生成格式 2 块

F 中 go test -count=1 -v -run '^TestPrepared(SourceReplay|GroupPublication)$' .，旧 Capture 令 TestPreparedSourceReplay 报 raw day reads = 127, want 64。按有效代码分区构建 31 天块，日期按数据库 DATE 扫描时区，保留 int64 成交量、空金额、闭市记录与原序列化，复跑通过。64 行输入仅一次扫描、3 次压缩，与旧 Capture 的整套清单 ID 完全相同。加入错误样本及 Sessions 断言，原先 accepted changed sample/proof，复核分区及证据后 TestPreparedRejectsChangedSelection、TestPreparedRejectsDamagedOutput 均通过。 回归见 3.3 行情与仓储命令。

### 3.2 AC-1.1 · 同批同池（D1，G1，依赖 3.1、4.1）逐槽占位和排队

go test -count=1 ./app/mcp/interfaces/transport -run '^TestScheduleSignedPreflight$' 原先提示 wanted one signed stream, got 5 unary calls。按批统一占位，保留槽序和队列预算，按阶段切换累计等待，单槽重试独立发出，首帧前确认 Unimplemented 才降级。改造 research_run_test.go 的慢请求注入覆盖新流。go test -count=1 ./app/mcp/interfaces/transport、go test -race -count=3 ./app/mcp/interfaces/transport -run 'Test(ScheduleSignedPreflight|Preflight|SixBatchItemsQueue|WarmupGroups)' 和 go vet ./app/mcp/interfaces/transport 均通过，覆盖 4/16/6 限制、五项重复规则、子集轮询、断流及单项等待。

### 3.3 AC-1.1 · 同批同池（D1、D3，G1，依赖 2.3、3.2）同一视图共享并逐项发布

F 中 go test -count=1 -v -run TestPreparedGroupPublication .，使用显式改价和计数视图断言，旧 Capture 发布还读源，报 raw day reads = 127, want 64。拆分 Build 与 Publish，后续事务锁定及校验既有块，缺块时只可使用组内已验证暂存字节。首项回滚、容量不足、已有内容损坏与异用户不匹配均检查。五个不同依赖摘要共用 3 个块，仅 3 次压缩，5 份独立清单和 5 条引用，运行通过。最早尝试删除日历视图产生的缺表错误未作为行为失败证据。 回归见 3.3 行情与仓储命令。

服务端 `QL_TEST_PG=… go test ./app/backtest/internal/server -count=1 -run TestSharedBatchData` 原为 Unavailable，接通签名流与源准备后实际 72 行（预热 60 天和 12 个交易日，修正夹具的块数预期），共享 1 次源扫描、3 块压缩、5 个独立引用和证明。复测含 PreflightBatch、OriginalVersionRetry、Comparison 通过。

行情与仓储回归命令如下。


    go test -count=1 -p 1 ./app/backtest/infrastructure/frozen ./app/market/infrastructure/postgres
    go vet ./app/backtest/infrastructure/frozen ./app/market/infrastructure/postgres
    go test -race -p 1 -count=1 -run '^Test(Coverage(Source|Compatibility|CodeSets)|DaySpoolChecksAndCleanup|Prepared.*|FrozenMarket|LimitOverlay|DatedPool|PackedLimit|PackPriority)$' ./app/backtest/infrastructure/frozen ./app/market/infrastructure/postgres


### 4.2 AC-1.2 · 终态释放（D5，G1，依赖 3.3、4.1）保护领取并释放未领引用

`QL_TEST_PG=… go test ./app/backtest/internal/server -count=1 -run TestPreviewAcknowledgementAndLoss` 原未领取的过期正文仍可用，Ack 尚未实现。增加身份及密封摘要确认、到期清理、拒绝回执与实际命令匹配。复测含重复确认、未领、已确认超期仍保护和幂等释放均通过。

MCP_TEST_DSN=<bt_rpc 隔离库> go test -tags=integration -count=1 ./app/mcp/interfaces/transport -run TestPreviewActivation 先因 new credential returned without acknowledgement 失败。加入受限登记、签名确认和校验身份、摘要、期限、状态的条件激活，同命令通过。覆盖确认前拒绝提交、确认丢失、拒绝、过期、重复提交及到期清理，已受理项不释放。

### 4.4 AC-1.2 · 终态释放（D5，G1，依赖 4.2、4.3）回收终态冗余数据

`QL_TEST_PG=… go test ./app/backtest/internal/server -count=1 -run TestCompactRelease` 初始仍保留 5 份明细，预期 3。按新协议、来源摘要、终态和 TTL 锁行清理，补无引用项兜底。复测 Compact、SharedBatch、OriginalVersionRetry、Preview、`go test -count=1 ./app/backtest/infrastructure/frozen -run TestFrozenMarket` 均通过，覆盖并存旧配置、未设与非法 TTL、正 TTL 回收及重复执行。

### 5.1 AC-2.1 · 相同均线（D7，G2，依赖 1.2）按编译计划只求当日末值

- Red。先接入 1.2 的计数器记录原转换量及实际 MA 输出，再运行 `go test -count=1 ./app/backtest/tests -run '^TestDailyCloseSinglePoint$'`。7 只含空窗、6 只有行情，MA5 与 MA60 的比较实际转换 366 行、产生 732 个均线点，超过每只 2 点的上限。Go 缓存权限错误已排除，以上为重跑后的行为断言。
- Green。增加借用窗口、可选内置 MA 末值计算及单比较 AST 判定，保持原数据依赖、归约、空值与浮点顺序。上述测试通过。
- Refactor。共用比较原语和由旧到新均值运算。`go test -count=1 ./app/backtest/tests ./app/formula/infrastructure/{indicators,evaluator} ./app/backtest/infrastructure/strategy -run 'Test(DailyCloseSinglePoint|Rolling|Evaluator_|FormulaExecutor_|RecomputationTrace)'` 通过。覆盖 C 别名、反向比较、7 种运算符、NaN、Inf 和相邻浮点数。

### 5.2 AC-2.1 · 相同均线（D7、D8，G2，依赖 5.1）同日跨规则复用均线

- Red。`go test -count=1 ./app/backtest/tests -run '^TestDailyCloseSharing$'` 第二条表达式应复用两列，实际重算 14 点且无命中。
- Green。按日、任务与分片复用有序均线列，列就绪标记区分 NaN 与未计算，不保留超过 8 种窗口与周期组合。
- Refactor。`go test -count=1 ./app/backtest/tests ./app/backtest/infrastructure/strategy -run 'Test(DailyClose|FormulaExecutor_|RecomputationTrace)'` 通过。重复操作数只算一次，超过容量继续计算，原先列仍能命中。

### 5.3 AC-2.1 · 跨窗与缺口（D7，G2，依赖 5.1）统一可见窗口截取

- Red。`go test -count=1 ./app/backtest/tests -run '^TestDailyClose(ActualWindows|Visibility)$'` 在可见历史只有 6 根时，推断 lookback 不同但两式实际窗口相同，期望 7 次命中，实际重算 7 点。
- Green。两条路径提取同一二分截断和尾窗，按最大可见行数归一化实际窗口。第 7 根开始窗口不同，断言不得共用。
- Refactor。`go test -count=1 ./app/backtest/tests ./app/backtest/infrastructure/strategy ./app/backtest/application/backtest -run 'Test(DailyClose|FormulaExecutor_|RecomputationTrace|.*Replay.*|FrozenReuse)'` 通过。普通和带 ReplayData 的执行覆盖空窗、首日、59/60/61 根、停牌、缺失及未来改价。

### 5.4 AC-2.2 · 上下文隔离（D8，G2，依赖 5.2、5.3）验证回退与并发边界

- Red。`go test -count=1 ./app/backtest/application/backtest ./app/backtest/tests -run 'TestDaily(MeanShardOwnership|CloseContextIsolation|CloseFallback)'` 在 4096 和 4097 只时均报 lost mean cache for 000000，4095 只正常。
- Green。只转交各自分片的末值表，通用运行时仍每次独立。禁用 Screen、捕获序列、外层跨周期、持仓或复杂公式、非内置库的末值路径。重放窗口所有权改变时重新计算。
- Refactor。`go test -race -count=1 ./app/backtest/application/backtest ./app/backtest/tests ./app/backtest/infrastructure/strategy ./app/formula/infrastructure/evaluator -run 'Test(DailyMeanShardOwnership|DailyClose|FrozenReuse|PureMarketSplit|ServiceWindowed|FormulaExecutor_|Evaluator_)'` 通过。确认取消不发布半列、快照与告警保留、非回测调用及旧信号缓存行为一致。

### 5.5 AC-2.2 · 交易等价（D8，G2，依赖 1.1、5.4）以实际决策链验证全池语义

- Red。`go test -count=1 -v ./app/backtest/tests -run '^TestDailyCloseV2'` 持仓裁剪导致 87 笔成交变为 300，比较器只返回 evaluation count 163 vs 172，无法定位首个错误信号。
- Green。先对齐公共前缀而后报告长度差。使用仅暴露原指标库接口的全序列对照与优化路径运行相同真实 V2 决策链，卖出和风险计算继续覆盖全体候选。`go test -count=1 -v ./app/backtest/tests -run '^Test(DailyCloseV2|RecomputationTrace)'` 通过，覆盖空仓、满仓和轮换。
- Refactor。`QUANTLAB_MA_FULL=1 go test -count=1 -v ./app/backtest/tests -run '^TestDailyCloseV2Trading$'` 通过。3,000 只 × 120 日，同二进制单轮开发诊断 1.814776709 s → 0.247595875 s，历史转换 16,728,000 → 0，MA 点 32,934,000 → 714,000，累计分配 5,571,629,424 → 377,551,040 字节。真实交易 87 笔，有序信号、订单、成交、快照、解释、来源与报告零差异。持仓裁剪负例的首差为 2024-02-29，代码 000011。此开发诊断不替代正式配对验收。

### 3.4 AC-1.1 · 修订和边界（D1、D3，G1，依赖 3.3、4.2）隔离新修订与原回执

go test -count=1 ./app/mcp/interfaces/transport -run TestPreflightReceiptRevision 原先失败 new preview retrieved previous revision for B。分离在途参数索引和按 UUID 持有的领取回执，同命令及 go test -race -count=5 ./app/mcp/interfaces/transport -run 'Test(ScheduleSignedPreflight|Preflight|SixBatchItemsQueue|WarmupGroups)' 通过，覆盖新请求、旧原回执独立领取与旧定时器竞态。

后端 `TestSharedBatchRevision` 以相同价格标签改价，原回执仍保留原输入，新回执得到不同摘要。两种模式实测两次扫描。研究请求夹具补齐必需的 Version=1 后复测，`REPLAY_TEST_DSN=… go test -count=1 ./app/backtest/internal/svc -run TestVerifiedHistorySQL` 验证指数可见性窗口。

### 3.5 AC-1.1 · 缺失与异常（D4，G1，依赖 3.4）隔离局部和公共故障

`QL_TEST_PG=… go test ./app/backtest/internal/server -count=1 -run 'Test(SharedBatch|SlotDeadline)'` 首轮在源故障达到时限时得到 Unavailable 而非 DeadlineExceeded。修正预检流错误优先级，重跑上述及 PreflightBatch、Preview、Compact 通过。混合未授权、指数不可验证、引用查询 SQL 错误，用事务保存点保护其余两项，实测只扫描 1 次。伪造摘要不删除合法凭证，损坏密封正文拒绝和回执重放不会重复释放。两份全新隔离数据库分别设 MCP_RESEARCH_PROBE=1 或 QL_WARMUP=1 运行 `MCP_TEST_DSN=… go test -timeout=165s -tags=integration -count=1 -v ./app/backtest/tests -run '^TestResearchRun$'` 通过，耗时分别 74.38 秒和 67.88 秒。

### 4.5 AC-1.2 · 失败重试（D6，G1，依赖 4.4）只对有效原输入重签

- Red　执行 `QL_TEST_PG=… go test -timeout=35s -count=1 -v -run '^Test(OriginalVersionRetry|RetryIntegrity|RetryExpiry|RetryConcurrentCollection)$' ./app/backtest/internal/server`。旧路径在清单损坏、块损坏、块缺失和块脱离清单时都签发了新凭证并留下 1 条引用，持锁测试也错误地签发成功。
- Green　在原事务及共享锁下复用 Store.Verify 的清单、证明与块摘要核验。损坏报 INPUT_SNAPSHOT_UNAVAILABLE，临时锁失败报 Unavailable，均无新引用。上述四项复测通过。
- Refactor　新旧协议并发回收测试、TTL 边界及单连接池通过。独立库执行 `go test -count=1 -tags=integration -run '^TestResearchRun$' ./app/backtest/tests`，QL_FREEZE_FAULT 分别为 pre-corrupt、post-timeout 通过。QL_REPLAY_CASE=retry 首轮 120 秒超时，发现 compactJobs 等待 replay_ref 共享锁。4.4 改为对引用行 SKIP LOCKED，换库重跑通过。同命令 revisions 通过。覆盖同一操作双提交单次额度、订单成交持仓和报告、过期拒绝，新任务读取修订，原任务不漂移。
- 回归　`go test -p 1 -race -count=1 -timeout 120s -run '^Test(OriginalVersionRetry|Retry.*|CompactRelease|CompactComparison|PreviewDeliveryUpgrade|Prepared.*|DaySpoolChecksAndCleanup|FrozenMarket)$' ./app/backtest/internal/server ./app/backtest/infrastructure/frozen`、两包常规测试及 vet 通过。

### 6.1 AC-3.1 · 配对压测（D9，G3，依赖 1.2、3.5、4.5、5.5）完成四组同机对照

- Red　`python3 -B -m unittest discover -s scripts -p test_replay_bench.py` 最初对错误配对、缺轮、复用操作、少策略、错输入和漏阶段等无效样本有 10 项未拦截。V2 对照首轮只调用 20 次，预期含预热 22 次。服务探针只建单即查报告得到 40021 backtest report not found。
- Green　增加逐轮协议与两种真实执行器。服务端使用隔离空库，在计时内跑通预检、提交、出队、RunQueued 和报告读取。核对实际任务 ID、计费、存储、回收及有序摘要。复用非空测试库在迁移前被拒绝。两侧热态均额外预热一次，完整保留。见 [原始服务记录](benchmarks/services.jsonl) 与 [V2 记录](benchmarks/v2-final.jsonl)。
- Refactor　`python3 -B scripts/replay_service_pairs.py --empty-databases <36 个独立空库的 DSN 文件> --output <新服务日志>` 和 `python3 -B scripts/replay_ma_pairs.py --output <新均线日志>` 生成 60+20 轮及嵌套的 8 次预热。四组命令唯一、输入和结果摘要各自一致，完成冷、热各五对。Python 单测、TestReplayMADigest、TestRecomputation 通过。开发工具和夹具可用，服务侧为短样本，同一制品切换路径，正式五年数据和独立原版未测。

### 6.2 AC-3.1 · 配对压测（D9，G3，依赖 6.1）独立判定各项验收门槛

- Red　`python3 -B -m unittest discover -s scripts -p 'test_replay*.py'` 的 Budget 首轮 18 个断言失败，覆盖门槛越界、单轮峰值、无证、重复计费、任务失败、超时和诊断被当成通过。补验资源、构建清单、首差、结果与报告读取计时，原逻辑另有 10 个断言失败。
- Green　对每版本的中位数、组内 RSS 最大值独立计算。用交叉乘法检查 70% 和 105% 边界，任一项超限即失败。记录预热、各阶段、计数和异常。正式输入必须包含独立制品与可核验的执行及资源记录，诊断模式始终不授予验收结论。相同命令 7 个测试通过。
- Refactor　V2 与总表共用汇总函数。执行 `python3 -B scripts/replay_bench.py --diagnostic <V2 日志> <服务日志>` 得 [8 组统计](benchmarks/diagnostic.json)，普通热态耗时和批量冷态准备均超出相应诊断门槛，工具正确标记 passed=false。去掉 --diagnostic 拒绝诊断数据。任务交付为工具与开发诊断，AC-3.1 正式结论仍缺独立原版和全量固定输入。

## 最后复核及修正

- 3.1、4.1　`python3 -B deploy/production/mcp/test_release.py` 初测 5 例有 2 例失败，初装包漏掉迁移 0006，长超时代理清单也未更新。同步打包顺序、演练列检查、部署说明和准确路由后 5 例通过。两份脚本分别运行 bash -n 通过。仅验证仓库内容，未执行生产脚本。
- 3.4　`go test -count=1 -run '^TestPreviewDailyFrontier$' -v ./app/backtest/internal/svc` 在普通 CLOSE 对异源 8、缺失 10 和非法 bad 报出错误接受。把源检查提前到同事务，7 和 9 均可见时仍保持已解析的 7，空值与 0 不新增绑定。复测和带 REPLAY_TEST_DSN 的 VerifiedHistorySQL、SharedBatch 等五例 race 通过。
- 3.5　`go test -count=1 -run '^TestSharedSourceTimeout$' ./app/backtest/internal/server` 注入首项公共读取超时，第二项又扫描并发证，错误地留下两份引用。按完整请求与视图记录读取或构块失败，保留超时分类。复测仅独立日期范围的第三项完成。QL_TEST_PG 下同包 `-race -run 'Test(Shared|Slot|Preview|Compact|Retry|Original)'` 通过。
- 4.4　增加只针对成功创建任务回执的 (job_id, owner_id) 索引，重试锁冲突及回收回归见 4.5。
- 5.1、6.1　完整序列回退的 250 根 MA60 微基准，初版通用助手 15,379 ns/op，旧函数约 7,550 ns/op。分别读取窗口与连续序列并保持累加顺序后，`go test -count=1 -run '^Test(LastMA|Rolling)' -bench '^BenchmarkRollingMean$' -benchtime=500ms ./app/formula/infrastructure/indicators` 为 7,909 ns/op、2 次分配，仅作诊断。

## 开发阶段核对

2026-12-26，以下测试与静态检查均通过。常规 Go 测试有 36 个包执行了测试。需要额外环境的集成用例按上文各自的实际运行记录统计。

```sh
go test -count=1 -p 5 ./app/backtest/... ./app/mcp/... ./app/formula/... ./app/market/infrastructure/postgres ./pkg/replaymetrics
go vet ./app/backtest/... ./app/mcp/... ./app/formula/... ./app/market/infrastructure/postgres ./pkg/replaymetrics
go vet -tags=integration,replaybench ./app/backtest/tests
go test -count=1 -tags=replaybench ./app/backtest/tests -run TestReplayMADigest
python3 -B deploy/production/mcp/test_release.py
python3 -B -m unittest discover -s scripts -p 'test_replay*.py'
git diff --check
```

[配对实测摘要](benchmarks/README.md)记录两项超标、数据规模和对照限制。未取得正式性能结论。无前端变更、用户数据清理、发布或归档。

## Coding v2 · 实现版本与范围

2026-12-26，QuantLab generation 1，`codex/reduce-backtest-recomputation-1`。本轮从 `e090262` 开始，相对基线 `62e4835` 累计两次提交。仅实施 D10–D15 的 P0、P1 和配套验证。没有增加 P2、公共接口、数据库结构、依赖、生产开关或复核用快照。原运行一致性、有效失败重试、回收和公式语义保留。

新增代码在专属树。冻结读写位于 `app/backtest/infrastructure/frozen`，下文简称 frozen。下列日志均相对[本轮开发实测目录](benchmarks/window-v2-20261226/README.md)。[runner 差分](benchmarks/window-v2-20261226/runner.md)、[行情仓储](benchmarks/window-v2-20261226/market.md)、[判定器](benchmarks/window-v2-20261226/bench.md)分别给出命令、反例、修复与完整回归。过程性编译错误 `green8.log`、`extrafault.log` 和 `concurrent.log` 已修正，未用作 Red。下文中首次行为失败与后续再验证分别计数。

## Coding v2 · 任务、AC、测试路径与 Red / Green / Refactor 证据

### 7.1 AC-1.1、AC-3.1 · 区分读回和实际工作

`go test -count=1 ./app/backtest/infrastructure/frozen -run '^TestWindowAccounting$'` 初次报 7 次成功读只有总数，无法还原正文、摘要、解码和未命中，见 `red71.log`。普通适配器首轮 129 股的 2 批、4 行及 runner 索引计量也为空。按尝试在 `pkg/replaymetrics` 注入计数器，拆开发布、前验、命中、加载、后验和重试。高水位取最大值，解码时间扣除内部解压，未观察时不逐股读时钟。重跑 frozen 和指标包通过，见 `green71.log`。完整回归覆盖普通分批、无观察器和不同任务隔离。

### 7.2 AC-3.1 · 锁定最大峰值与缺样判定

`python3 -B -m unittest discover -s scripts -p 'test_replay*.py'` 首次 10 项中 5 处失败，服务峰值缺失，采样不全和漏最后一对误通过，见 `red72.log`。在 `scripts/replay_bench.py` 分组核对最大同时段总 RSS 和每服务高水位。106.21% 反例、105% 边界和多一个字节分开验证，拒绝零基线、OOM、漏样与混组。重跑 10 项及扩展后 21 项通过，早期诊断不能转为正式通过。

### 8.1 AC-1.1 · 发布核验

`go test -count=1 ./app/backtest/infrastructure/frozen -run 'TestPublishChecksActualDigest|TestVerifyDigestAndFallback'` 中发布两次查实已存块，初次收到 8,194 B，期望 64 B，见 `red8.log`。在 `store.go` 和 `digest.go` 按事务探测库内摘要能力，保留 KEY SHARE、未命中加载、冲突后实核和按插入正文字节计费。改用具名字段初始化预算后包回归通过，见 `green8b.log`。`window_fault_test.go` 在两事务的查无行和插入之间明确交错提交、回滚、损坏，验证胜者回滚后重插、键冲突时不信主键、锁未释放时回收互斥。两轮竞态通过。

### 8.2 AC-1.1、AC-1.2 · 校验、正文和重试分离

同组另一断言收到 841 B，期望 96 B。非锁定核验取实算摘要，普通加载仍取正文在本地核对。能力缺失走兼容路径，查询报错直接返回。重试仍在原事务中读取正文并锁住关联和正文行。包回归核对缺失、错误长度、最早差异日、多个坏块及能力关闭。真实 PostgreSQL 服务用例 `TestResearchRun` 分别注入 pre-corrupt、post-corrupt、post-missing、post-timeout 与 retry，五组通过。NOWAIT 验证重试事务结束前两表行均受保护，提交后均能取得锁。

### 8.3 AC-2.1、AC-2.2 · 当窗索引

`go test ./app/backtest/tests -count=1 -run '^TestReplayWindow'` 首次索引 2,160 行，期望 1,440 行。补测迟返报价时又发现漏退回完整索引。runner 按各股历史长度换算新行偏移，公式保留完整历史，旧归档及越界来源沿用全量路径。复测首窗、59/60/61、非正 lookback、部分日历、同日重复和停牌通过。负对照检出 2024-03-01 的 000012 成交价变化，见 `runner.red.log`。

### 9.1 AC-1.2、AC-3.1 · 预算与所有权

`go test -count=1 ./app/backtest/infrastructure/frozen -run 'TestReaderWindowOwnership|TestWindowReusesOnlyAdjacentSuffix|TestRecheckCachedWindowFaults'` 初次缺少退出边界，runner 正常与取消均未调用释放，见 `red9.log` 和 runner 记录。引入可选启停和窗口结束钩子，原子预扣进程 12 MiB、后缀每 reader 8 MiB、额外输出每窗 2 MiB。每页 256 条并计入池副本、字符串和对齐，未获额度整段放弃。复测含 10 个并发申请者争最后额度、溢出、零预算、重复退出与单 reader 忙时绕开，见 `green9.log` 和 `extrafault2.log`。

### 9.2 AC-1.1、AC-2.1 · 仅复用连续且重新核验过的后缀

上述第二例实际解码 4 次，期望 3 次。按清单、版本、块、端点和有序池限制复用，只有完整读取关闭成功才保留。消费前查数据库实值，按区间复制，先还旧页再保存新段。最初打开后修改原池仍暂存 57,488 B，见 `redpool.log`。改为打开时绑定顺序与长度均明确的固定大小池摘要，尾块仍持独立、已计费的池副本逐项核对。相同测试及完整包通过，见 `greenpool.log`。回归覆盖返回值被改写、跳窗、倒序、重复、变池和版本不符。

### 9.3 AC-1.1、AC-1.2 · 错误和取消

上述第三例在损坏与删除后未走命中核验路径。统一清理失败请求的额度和暂存，保留原错误分类。复测通过。追加 `go test -race -count=2 -v ./app/backtest/infrastructure/frozen -run '^Test(PublishChecksConflictingWriter|WindowInvalidDigestAndInterruptedRead|WindowBoundToVerifiedUniverse|WindowCancelBeforeEOF)$'`，覆盖请求中断、重验时事务关闭、匹配摘要但压缩流损坏、已经留页且尚未 EOF 时取消和后续读，全部通过，见 `extrafault2.log`。数据库引用另按原服务重试与回收回归。

### 10.1 AC-2.1、AC-2.2 · 单股缓冲

`go test -count=1 ./app/backtest/infrastructure/frozen -run 'TestBoundedGobScratch|TestCacheBudgetConcurrent|TestWindowFallsBack'` 首次两路分配均为 387，见 `red101.log`。仅复用容量至多 64 的单股切片，每次清空整个可复用区再解码。连续同股分段复制，混组或乱序逐行，实际有命中才分配输出。长短组、空组、零值、超长股、输出独立和分配下降通过，见 `green101.log`。服务差分和均线摘要另行复验。

### 10.2 AC-1.1、AC-2.1 · 日线快路条件

`go test -count=1 -run '^TestDailyWindowQuery$' ./app/market/infrastructure/postgres` 首次等于与低于上限均缺直读，初版计划仍启动一次 WindowAgg。仅在显式日线、版本、日期界限和有效唯一性证明俱全时跳过排名。通过同语句互斥分支和排名子树外的一次性限制避免无效扫描。真实 PostgreSQL 16 验证 20 组等价查询，快路一次扫描且排名节点零次，回退一次扫描并排名 60 行。视图、继承、部分索引、时间、缺版本和错误覆盖见 `market-green-103.log` 等。

### 10.3 AC-2.2 · 限定普通回测

`go test -v -count=1 -run 'TestDailyWindow(Plan|Bounds|OptIn)$' ./app/market/infrastructure/postgres ./app/backtest/infrastructure/marketdata` 首次 127 只仍调用通用入口。适配器按可选接口选择，保留 128 只分批、每股 10,000 条上限和复权校验。公式仍调 RangeBatch。另在服务差分发现关闭快路时 3 个批次均未记录排名，见 `reddaily.log`，已对诊断场景补计，`greendaily.log` 通过。127/128/129、取消、非日线、无可选能力和查询错误回归通过。

### 11.1 AC-2.1、AC-2.2 · 完整执行结果

`go test -tags=integration -count=1 ./app/backtest/tests -run '^TestReplayWindowDifferential$' -v` 的错偏移变体检出 16.10 和 16.19 的首笔差异。原比较器同时遇到数量和前缀差异时只报数量，现先检查公共前缀。普通和研究组逐项启用、组合启用与全关闭按输入证明、有序信号、解释、订单、交易关联、现金持仓、净值和报告比较。改动未来数据和零值的差异日期被检出。差分、竞态以及 V2 持仓和横截面规则回归通过。

### 11.2 AC-1.1、AC-1.2、AC-3.1 · 增量诊断

`red112.log` 中伪造命中、次数和额度未被拒绝。`go test -count=1 ./app/backtest/infrastructure/frozen -run 'TestSpareIncluded|TestWindowDenies'` 发现稀疏大池在判定前暂占 1,081,488 B，额外容量也未完整计到窗末，见 `redlimits.log`。补齐准入估计、开始和保存时的拒绝原因、活跃额度与高水位，实扣仍逐页执行。包回归和判定器反例通过。五年 5,000 股的逐项关闭及组合实测、各轮峰值、输入摘要和限制见[配对实测](benchmarks/window-v2-20261226/README.md)。每批 40 次命中、375 次解码、970 次摘要，终态归零。

`go test -count=2 -race -v ./app/backtest/infrastructure/frozen -run '^TestWindowConcurrentReadersAndLongWarmup AC-3.1 · 验收工具

`red113.log`、`red113b.log`、`redbench_final.log` 记录清单、初始状态、观测及预热缺项误通过。拆开原始基线、增量起点和候选，正式入口要求独立清单、原始输入、完整信号及有序轨迹、观测成本和冷热对数。两项 70% 及每组 105% 门槛保持不变。21 项统计测试通过，旧诊断、缺真实样本和不足轮数仍不能放行。这里只完成工具和开发验证，正式 AC-3.1 继续 blocked。
` 验证 6 个独立 reader 在 24 块、504 日、479 日首窗及每 83 日一次的稀疏行情下争用压缩后的测试额度。持有后缀的一项被取消，其余五项完整回退，后续行情和终态额度均符合预期，见 `concurrent2.log`。该用例只对读路径施压。

### 11.3 AC-3.1 · 验收工具

`red113.log`、`red113b.log`、`redbench_final.log` 记录清单、初始状态、观测及预热缺项误通过。拆开原始基线、增量起点和候选，正式入口要求独立清单、原始输入、完整信号及有序轨迹、观测成本和冷热对数。两项 70% 及每组 105% 门槛保持不变。21 项统计测试通过，旧诊断、缺真实样本和不足轮数仍不能放行。这里只完成工具和开发验证，正式 AC-3.1 继续 blocked。

## Coding v2 · 合并回归与交接

本地提交 `0e16491f55694ee0b64c53e0c6fc9b7fefcc60b9`，树 `721efbb08b36432f41eb97340b1cf1c0e82d068e`。提交前逐文件核对 21 项源码摘要、gofmt 和 `git diff --cached --check`。专属树提交后无脏文件。开发压测仅替换测试入口以接入隔离行情，未替换生产实现，见[复算记录](benchmarks/window-v2-20261226/README.md)。

末轮命令见 [reg2.sh](benchmarks/window-v2-20261226/reg2.sh)，从专属树运行。Go 1.25.0 darwin/arm64，PostgreSQL 16.16。所有数据库均为隔离临时库。下列计数按各条命令独立列出，不跨命令相加。

| 复核项 | 实际结果 |
|---|---|
| `go test -p 5 -count=1 ./app/backtest/... ./app/mcp/... ./app/formula/... ./app/market/infrastructure/postgres ./pkg/replaymetrics` | [36 个包执行测试并通过](benchmarks/window-v2-20261226/last/regress.log)，无测试文件的包不计 |
| 同范围 `go vet` 与 `go vet -tags=integration,replaybench ./app/backtest/tests` | 两项均退出 0 |
| Python 判定器 | [21 项通过](benchmarks/window-v2-20261226/last/python.log) |
| 包级竞态及真实数据库差分 | [34 个顶层用例](benchmarks/window-v2-20261226/last/race.log)和[5 个服务级用例](benchmarks/window-v2-20261226/last/comparison.log)分别通过，指定集无跳过 |
| `-tags=replaybench` 公式及重算 | [11 个顶层用例通过](benchmarks/window-v2-20261226/last/recompute.log) |
| `go test -c -tags=integration -o "$D/last/fault.test" ./app/backtest/tests` 后运行 `TestResearchRun` | 独立分库的 5 个故障及重试进程均通过。日志为 last/bound*.log |

前序行情包运行中额外的 10 个环境依赖测试未启用，名单见 [market-regression.log](benchmarks/window-v2-20261226/market-regression.log)，不计入通过。未在 Timescale 超表上取性能数据。上述结果属于开发验证，不沿用旧候选 AC 结论，也不更新原交付凭证。未获得正式历史输入、完整未舍入信号链或四场景冷热各五对证据，AC-3.1 保持阻塞。没有生产操作。

## 全市场预检与普通行情读取 · Coding v3

2026-12-27 · QuantLab，专属工作树 generation 1，分支 `codex/reduce-backtest-recomputation-1`，增量起点 `0e16491`。任务按[设计 D16–D23](design.md)和[开发任务 12–16](tasks.md)执行。所有写库验证均使用本轮一次性 PostgreSQL 16，本地连接变量分别指向隔离分库。未连接开发库、生产库或上轮历史补充包。下文负对照只用临时 Go overlay 改动被测分支，生产源码不保留故障开关。环境错误不作为预期失败证据。

### 12.1 AC-3.1 · 配对压测

`go test -count=1 ./pkg/replaymetrics -run TestReadPartition` 对空实现首次 5 个断言失败，只有空计数，无法辨认重读首批与漏末批。接入按观察上下文隔离的 ReadEvidence，记录请求与实际范围、切片边界、顺序摘要、时间、行数、字节和异常。按长度前缀计算证券摘要，失败批不完成遍历。原计数保留，非诊断路径不分配跟踪明细。`go test -count=1 ./pkg/replaymetrics` 和 `go test -race -count=1 ./pkg/replaymetrics` 通过。

### 12.2 AC-3.1 · 配对压测

`python3 -B -m unittest discover -s scripts -p test_replay_profile.py` 初次 9 个断言失败，包括同点 anon + shmem 期望 60、重置与交换误放行。实现独立容器、各表空间、进程及匿名文件采样，4 项通过。专用 probe 分库单会话 64 KiB 工作内存对 50 万行排序，实际产生 2 个临时文件，累计写出 13,053,888 B，采样峰值 6,905,856 B。76,543 B 已解除文件名的应用文件可见，关闭后归零。后续 cal1 第三次采样因 cgroup 空行中断，未纳入对照。修复整份读取及缺项处理，空行注入连续 500 次无回退，cal2 重测完成。

`go test -count=1 ./app/backtest/infrastructure/frozen -run '^TestStagedFileLifetime$'` 初次预期 4,732 B 实存却只见累计 spool_bytes。增加逻辑暂存并存量、峰值与累计写入，Close 只释放一次。重测 Prepare 双组重叠、Build 输出与源文件并存及重复关闭，通过。两个包的竞态回归通过。

### 12.3 AC-3.1 · 配对压测

`python3 -B -m unittest discover -s scripts -p test_replay_read_bench.py` 旧诊断只核对配对，17 个断言失败，包括错误基线、少一对、缺边界及零基线新增写出。独立 read-v3 入口按输入、布局、冷热、同点资源与未经舍入的阈值判定，复测 4 项通过。额外 7 个篡改样本起初可蒙混过关，现独立重算每段证券摘要、每股 1,364 行、完整信号轨迹、并发 PID 与 880 次直读。全体 `python3 -B -m unittest discover -s scripts -p 'test_replay*.py'` 32 项通过。不将原始列启用标记或仅有总行数当作读取证明。

### 13.1 AC-1.1 · 单次准备

`go test -count=1 ./app/market/infrastructure/postgres -run '^TestCoverageOneReducer$'` 初次按 128 切段后 BeginDays 发生 3 次，暂存 3/723 行、指纹不同。抽出一次初始化、逐股消费、最终收尾的 coverageFold。重测切点、完整摘要、停牌、缺失样例、闭市与历史证据通过。[失败](benchmarks/read-v3-20261227/tdd/13.1-red.log)与[回归](benchmarks/read-v3-20261227/tdd/13.1-green.log)。

### 13.2 AC-1.1 · 同批同池、修订和边界

`go test -count=1 ./app/market/infrastructure/postgres -run '^TestCoveragePackedSlices$'` 旧查询只报一次扫描，无法满足 5,166 股短区间 41 条互斥 SQL。改成只读可重复读事务内证明列型、唯一键和索引，按数据库顺序只取一次窄元数据，受文本量与行数限制分段。重测批间更正、日历及表型拒绝通过。[失败](benchmarks/read-v3-20261227/tdd/13.2-red.log)与[回归](benchmarks/read-v3-20261227/tdd/13.2-green.log)。

### 13.3 AC-1.1 · 缺失与异常

`go test -count=1 ./app/market/infrastructure/postgres -run '^TestCoverage(Partial|Cursor)Failure$'` 第 385 行取消后曾继续送到 429，写入、Next、Close 错误也缺少失败批计数。补入及时取消及批失败终止，完整路径不再重查。重新验证四类故障及分段回归通过。[失败](benchmarks/read-v3-20261227/tdd/13.3-red.log)与[回归](benchmarks/read-v3-20261227/tdd/13.3-green.log)。

### 13.4 AC-1.2 · 终态释放、失败重试

`go test -count=1 ./app/backtest/internal/server -run '^TestBatchedPreviewLifecycle$'`。先修正夹具切换测试凭据的问题。用 `-overlay` 将收集器有效期变成零，首轮回收只剩 1 个引用，预期 2 个，负对照生效。接入真实分批准备和原引用协议，恢复原有效期。1,000 股、五策略只准备一次，8 条行情查询、72,000 行、3 次压缩。新服务实例面对修订后源库，重试仍用旧输入，重复命令共 6 项作业。任一取消、完成、过期、重复回收后剩余引用和明细检查通过。原重试和回收规则未改动。

### 14.1 AC-1.1、AC-1.2 · 单次准备、终态释放

`go test -count=1 ./app/market/infrastructure/postgres -run '^TestCoverageRawReservation$'` 中止用例最初未计入工作区。按不可增长的每股日偏移和管理开销预扣，单组 8 MiB、进程 12 MiB，无法容纳时读行情前选 P0。并发、刚好一股、极端跨度、中止和退路均通过。[失败](benchmarks/read-v3-20261227/tdd/14.1-red.log)与[回归](benchmarks/read-v3-20261227/tdd/14.1-green.log)。

### 14.2 AC-1.1 · 修订和边界、缺失与异常

`go test -count=1 ./app/market/infrastructure/postgres -run '^TestCoverageRaw(Equivalent|Cancel)$'` 首次预扣后仍在走聚合。新增显式本地试验 raw，SQL 共用原 CASE，逐条复制原始数字文本到固定槽，按股压紧并交同一归并器。精度、异常、顺序、越界、取消及完整覆盖复测通过。[失败](benchmarks/read-v3-20261227/tdd/14.2-red.log)、[回归](benchmarks/read-v3-20261227/tdd/14.2-green.log)与[竞态验证](benchmarks/read-v3-20261227/tdd/race-v3.log)。

### 14.3 AC-1.1、AC-2.2 · 修订和边界、缺失与异常、交易等价

`go test -count=1 ./app/backtest/infrastructure/frozen -run '^TestClippedOpeningEvidence$'` 首次六个区间均发送所有桶，三桶、65 个日记录未裁剪。加可选 OpeningPricesBetween，按闭区间略过整桶、过滤交叉页，旧接收器只在需裁剪时复制数组，按实际日极值收窄日修订范围。`go test -count=1 ./app/backtest/infrastructure/frozen ./app/market/infrastructure/postgres -run '^Test(ClippedOpeningEvidence|ClipOpeningPreservesTupleOrder|PreparedOpening|PreparedSupplementAndCancellation)$'` 通过，含重复证据、未来发布、撤回、乱序、纯预热、跨桶和空交集。

### 15.1 AC-1.1、AC-2.2 · 修订和边界、上下文隔离

`go test -count=1 ./app/backtest/infrastructure/marketdata -run '^TestRawDailyProjection$'` 旧分支只记录 1 次直读 4 行，缺少八列投影及流式证明。新增可选 StreamRawDaily，单语句核实列读权、类型和唯一性。只在明确拒绝且尚无业务行时回原路径。独立 PostgreSQL 计划验证拒绝时行情扫描为 0 次。复测 8/11 列、权限、溢出、回调和空结果通过。

### 15.2 AC-2.1 · 跨窗与缺口

`go test -count=1 ./app/backtest/infrastructure/marketdata -run '^TestRawDaily(Order|DuplicateDate)$'` 首次 59 条混排未在补全前有序，接受重复日。移除合格路径的整批 SQL 排序，按证券检查、反转或原地排序后复核日序。与 15.1 合并 `go test -count=1 ./app/market/infrastructure/postgres ./app/backtest/infrastructure/marketdata -run 'Test(RawDaily|DailyWindow|BasicDataset|LoadBarsBatch|ObservedReplay)'` 通过。

### 15.3 AC-2.1 · 跨窗与缺口

`go test -count=1 ./app/backtest/infrastructure/marketdata -run '^TestRawDaily(FillCapacity|FillMapping|NoRetryAfterRows)$'` 首次只见两批合计 129 行，缺少直填和容量证据。使用受自然日上界约束的按需增长切片，检查错误及跨批覆盖。`TestRawDailySparseWindow` 在 5,166 股 × 33/65 条时分别闲置 160,146/325,458 个 Bar。新增当窗闲置超过 32,768 个 Bar 时逐股收紧当前批的策略。回归后分别闲置 31,744/32,256，60 条时无需额外复制。涉及两包的上述合并命令再加 `-race` 通过。实际驱动 `-bench '^BenchmarkRawDailyPostgres$' -benchmem -benchtime=10x` 一组分配 4,535,638 → 4,237,289 B/op，另一组耗时方向相反，不能单独判定提速。

### 15.4 AC-2.1、AC-2.2 · 相同均线、上下文隔离、交易等价

`go test -count=1 -tags=integration ./app/backtest/tests -run '^Test(ReadPathTradingTrace|RecomputationTrace|ReplayWindowDifferential)$'`。对普通入口的日序恢复函数用临时 overlay 提前返回，2024-01-01 的 000001 首条 BUY 信号缺失。恢复正常实现后通过。1,000 股、120 日、V2 最多持仓 10 只，普通旧读、暂存转换、最终直填和研究原路径、分批聚合、原始列均执行真实 SQL。按入口比较 MA5、MA60 的求值点数、逐日信号、解释、订单、成交关联、组合、报告与研究清单，配合原有交易负对照。未更改决策逻辑。

### 16.1 AC-1.2、AC-3.1 · 终态释放、配对压测

`go test -race -count=1 ./app/backtest/infrastructure/frozen -run '^TestOverlappingMarketReads$'`。先对进程额度注入 16 MiB 的临时 overlay，两组都获准，合计 16,515,072 B，超过原 12 MiB 限额。正式实现中以首行屏障重叠两个真实数据库视图、一个 reader 的 8 MiB 额度和未复权普通窗口。验证第二组只走保守分批，取消首组不影响同伴，文件及两类额度均归零。竞态重测通过。

### 16.2 AC-3.1 · 配对压测

**任务交付为测量、识别不合格路径与产出判定。D22 增量对照结果为 failed。** [总报告](benchmarks/read-v3-20261227/README.md)保留主对照、全部失败轮次、扩样和原始计数，未宣告数值验收通过。

- Red　最初的物理证据负例有 7 个断言未能拒绝，包含丢失轨迹、虚构并发和批次内容不一致。首版实际 SQL 还在日期布局增加 PG 核秒，`python3 -B sql/compare_cpu.py sql/trial1/report.json` 报 `packed CPU regression on date`，35.91 → 39.45 核秒。仅替换受限数值输出以及拆出公用 CASE 后仍有回退。首次 `go test ./app/market/infrastructure/postgres -run '^TestCoveragePackedSettings$' -count=1` 观察到 suspended=0 restored=0。
- Green　用连续片段摘要和各段行数核实证券范围，核对实际进程、时序和暂存。对受限分批 SQL 保持原数值精度、NULL 及标志，去除每行复合记录转换。仅对分批范围内原先开启的 JIT 使用事务局部设置，读完立即恢复。主动取消会使 lib/pq 直接废弃部分连接，追加可用事务内的恢复断言及下一连接的设置核验。成功、写入错误、游标故障和取消的 `-run '^TestCoverage(Packed|Cursor|Raw|Partial)' -count=3` 均通过。13.3 补测真实源事务提交失败，忽略 Commit 错误的 overlay 使五槽全部误发布，实际实现五槽返回不可用且无残留。
- 回归　在证据目录以候选 scripts 为 PYTHONPATH，`python3 -B reject.py "$PYTHONPATH/.."` 确认禁用投影、挪到应用的临时写入和重复全表扫描均被拒绝。`python3 -B sql/compare_cpu.py sql/trial4/report.json` 两布局四轮均降核秒，预检匿名峰值降至 40.23、47.63 MiB，PG 临时写出为 0。补证首次回滚后两个临时文件由仅造数复现，调整建索引顺序后重新测 6 对，补证 CPU 降 4.3%。普通直接填充比同等投影与日序再少分配约 209 MiB。原始列实测耗时超过聚合 105%，仅留内部试验。
- 集成与反证　`bash final.sh plan3.json dfd0736c8b951bc12d64c3b12dbbd3a5c8c8153b2a2f8c3f3570bdba3a182cd1 groups1`、`python3 -B extend.py`、`python3 -B dual.py dual3` 和 `python3 -B audit.py groups1 dual3`。每版主测 66 次、154 份报告，时序与完整业务摘要无差。12 组中仅日期布局研究冷态应用 RSS 超线。判定器按预期返回非零，独立重算完全相同。10 对新增研究样本仅增 2.96%，合并 15 对的组内最高值仍为 328.61 → 349.44 MiB，增 6.34%，不得抹去。另扩 5 对五项，保留两组 CPU 波动。该 RSS 峰值在预检结束后约 6.7 秒，详细 GC 与暂存观察见报告。当前不扩大使用范围，后续需对研究执行期窗口交接做分配定位。

### 16.3 AC-3.1 · 配对压测

`python3 -B -m unittest discover -s scripts -p 'test_replay_history.py'` 首次有 19 个断言失败，包括混用导出、删除协议标记或删除物理分批证据。原协议限定在旧候选，新增 `read-history-v3`，绑定版本和两次独立导出、真实输入、信号、日期、稀疏证券和分批明细。先通过 6 项，再补充失败与未测边界。全套 `test_replay*.py` 39 项通过，纯合成计数在旧正式、新正式与新历史增量命令行分别覆盖 8、8、6 组。保留两项 70% 与各组 105% 阈值，缺证不通过。另将上版封存的指标 `hist01/pairs.jsonl`、`v2/pairs.jsonl` 与旧计划交给 `scripts/replay_bench.py --manifest`，8 组输出与历史 verdict.json 完全相同。未读取上轮真实文件和一次性补充包。实际独立导出与输入授权由正式 Test 核实，见专属树 scripts/replay_history.md。

## Coding v3 · 回归与交接

- 2026-12-27，QuantLab generation 1，增量起点 `0e16491f55694ee0b64c53e0c6fc9b7fefcc60b9`，专属树提交 `0fc5aa01d210d270466836cd9bd6fdb26d9ed660`，树 `0ade5072402d924a57c7f3f8c51b5e8f62a74ec1`。未合并、推送或发布。无新增依赖、DDL、公开接口、策略数据版本绑定或复核快照。开发压测两版均在隔离树或其基线导出中运行，Go 生产源码与依赖清单摘要和提交一致。
- [回归脚本](benchmarks/read-v3-20261227/regress.sh)以独占合成库执行 reg2。Go 常规回归 36 个含测试包成功，`go vet` 常规及 integration,replaybench 通过。独立 PostgreSQL 的 `-race` 筛选 77 项，交易集成竞态 7 项，策略与摘要回归 11 项，真实研究服务损坏、丢块、超时和原版本重试 5 项全部通过。以上筛选均无跳过。另有常规无 DSN 的包级测试，不将其有条件跳过的集成用例计作已通过。详见 [reg2](benchmarks/read-v3-20261227/tdd/reg2/)。
- 上述绿色记录只对应代码与验证工具，技术对照保留 RSS 超线且两组 CPU 波动。独立真实历史测试、新候选产品验收和生产均未执行。专属临时 PG 和本次合成卷已移除。

## 研究回测跨窗内存与 GC 峰值 · Coding v4

2026-12-27。按 D24–D31、17.1–21.3 实现，AC 与场景对应 [tasks.md](tasks.md) 的同号任务。QuantLab generation 1，`0fc5aa0` → `0630438680f2b79cf29eb7f9d5bbac037af48dd6`，树 `204ceffacfae56a2da4e7da9a25a7b4d4fc37d3c`。全部改动在已绑定的后端专属树。未改公开接口、策略绑定、格式、依赖或数据库结构，未增加数据复核快照。

### 逐项行为失败、实现与重构回归

下表的链接含每项所用的实际命令、测试方法、失败断言与通过记录。窗口观测由 `pkg/replaymetrics` 在本次尝试的上下文中传递。执行器入口在 `app/backtest/application/backtest`，分段输入在 `app/backtest/infrastructure/frozen`，服务集成在 `app/backtest/tests`，资源及正式判定在 `scripts/`。测试覆盖层仅用于可识别的错误注入或隔离观测。

|任务与 AC|行为失败|最小实现与回归证据|
|---|---|---|
|17.1 · 3.1|事件为空、逐窗解码与后缀计数为零，三下标切片能藏住长数组|同步标量、阶段顺序、别名实测及行数对账，[接线](benchmarks/window-v4-20261227/tdd/integration.md)、[执行器](benchmarks/window-v4-20261227/tdd/runner.md)、[解码器](benchmarks/window-v4-20261227/tdd/decode.md)含错误、取消与末窗|
|17.2 · 3.1|旧统计把启动堆 400 MiB 当执行堆 120 MiB，未拦截缺、重及强制周期|按完成编号分执行期与进程，分列两段暂停、P99 和各 CPU 分量。[格式和边界回归](benchmarks/window-v4-20261227/tdd/gc.md)|
|17.3 · 2.1、2.2|注入删除来源项、覆盖数组、缺失零位置键、错误偏移均命中|独立基准验证 80 组、两种历史模式、缺口及观察者生命周期。[差分](benchmarks/window-v4-20261227/tdd/runner.md)|
|18.1 · 1.2、2.1、2.2|三窗缺少两次私有交接|验证 reader 和窗口边界后，私有表逐股替换为独立短尾，不改外部表。5,000 股留 305,000 槽。[容量与别名](benchmarks/window-v4-20261227/tdd/runner.md)|
|18.2 · 2.1、2.2|原扩容不能满足精确长度|历史不足时按最终长度分配，检查溢出与原顺序。对照首末窗、足量和不足容量。[拼接](benchmarks/window-v4-20261227/tdd/runner.md)|
|18.3 · 2.1、2.2|同日历无共享|仅完全同日期、同绝对偏移共享本窗只读表。缺口、零位置、重复及乱序走独立索引。[查价隔离](benchmarks/window-v4-20261227/tdd/runner.md)|
|18.4 · 2.1、2.2|改动一股收盘价后 2024-03-01 的 MA5/60 卖出信号出现首差|恢复无注入的两入口，复核全池、分片和逐笔轨迹。[服务差分](benchmarks/window-v4-20261227/tdd/runner.md)|
|19.1 · 1.1、1.2、3.1|合格三至四块未分配槽位|按清单核验池和预算，计入原单窗与进程额度，不合格直接回退。[限制与并发](benchmarks/window-v4-20261227/tdd/decode.md)|
|19.2 · 1.1、2.1|四块夹具搬运 96 行|首组直接进输出，最多持有两段独立中间数据，末组或 EOF 合并。重搬降到 54 行。[稀疏与暂存](benchmarks/window-v4-20261227/tdd/decode.md)|
|19.3 · 1.1、2.1|跨页输出重搬 556 行，混排回退额外容量 15,840,000 字节未计费|跨页同股合并，部分消费时从下一未消费行恢复，受控逐行追加精确扩容。[跨页](benchmarks/window-v4-20261227/tdd/decode.md)与[低预算](benchmarks/window-v4-20261227/tdd/integration.md)|
|19.4 · 1.1、1.2|排空时取消仍交付部分结果|排空与发布前检查上下文，原失败通道清理并归还额度。[损坏、取消、缺块、关闭和重试](benchmarks/window-v4-20261227/tdd/decode.md)|
|20.1 · 1.1、1.2、2.2|关闭私有交接后真实三窗计数从 2 变为 0|同池五项一次准备、五份凭证，取消一项，四份报告只收费四次。[服务与修订](benchmarks/window-v4-20261227/tdd/integration.md)|
|20.2 · 1.2、3.1|注入清理遗漏后残留 132,608 字节，抢占时放行第二读者也被捕获|屏障并行两个读者与额外预检，按尝试核对终态。[竞态](benchmarks/window-v4-20261227/tdd/integration.md)、[预算](benchmarks/window-v4-20261227/tdd/decode.md)、[同步采样](benchmarks/window-v4-20261227/dual1/rounds.csv)|
|20.3 · 3.1|仅看累计分配的旧判定放行峰值升高、假命中等反例|逐项 5 对轮换，P1 另测低扰动和自然 GC 各 5 对。选择 P0 全部与 P1。保留受限回退。[判定](benchmarks/window-v4-20261227/tdd/gc.md)与[选择](benchmarks/window-v4-20261227/segments/report.json)|
|21.1 · 3.1|不能辨别专项边界、删轮、错版、缺周期和混入重探针|绑定 0fc5aa0，执行首轮及独立扩样，各 5 对低扰动和 5 对自然 GC。[反例](benchmarks/window-v4-20261227/tdd/gc.md)与[完整记录](benchmarks/window-v4-20261227/README.md)|
|21.2 · 3.1|10 处版本、开关及热预跑路径变异被错误接受|在声明 v4 的 D22 计划上核对 worker 和真实计数，保留原资源门槛。0e16491 对照 12 组共 60 对及扩样 10 对。[反例](benchmarks/window-v4-20261227/tdd/integration.md)与[逐组结果](benchmarks/window-v4-20261227/groups1/verdict.json)|
|21.3 · 3.1|旧入口可把历史通过结果当成本轮证据|独立复核提交与导出、历史清单摘要、每轮含预跑和低扰动采样，保留旧协议解释及 70% 和 105% 门槛。[入口隔离](benchmarks/window-v4-20261227/tdd/history.md)|

### 合流与开发压测

- 在固定源码上运行 `bash last.sh`，由 [回归脚本](benchmarks/window-v4-20261227/regress.sh) 执行 Go 常规 36 个含测试包、常规及带标签 vet、63 项 Python，竞态筛选 89 项、服务交易竞态 12 项、策略 11 项、批量与并发取消各 1 项以及 6 项 PG 故障、修订与重试。另按 [last.sh](benchmarks/window-v4-20261227/last.sh) 用独立空库跑冻结完整包竞态 41 项、认领 1 项、窗口专项竞态 10 项。上述筛选无跳过，范围有重叠，不累计计数。无 DSN 常规包中条件跳过的测试不计作通过。见[日志](benchmarks/window-v4-20261227/reg2.log)和[明细](benchmarks/window-v4-20261227/tdd/reg2/)。
- [测量与复核命令](benchmarks/window-v4-20261227/README.md)固定 5,000 股五年合成行情、同机应用冷启、热进程和数据库自然缓存。首轮 D30 最大 RSS 344.97 → 308.52 MiB，GC 存活、目标、标记结束 158 → 128、317 → 256、274 → 227 MiB。累计暂停中位数 4.090 → 4.158 ms，扩样 4.261 → 4.357 ms，数值合规。最长请求首轮增加 5.38%，扩样没有重现。最大单段暂停在第 15 窗加载与扩样第 3 窗日内执行分别达到 0.42、3.6 ms，不能认定尾部改善。
- D22 主测 132 次请求、308 份报告，日期研究冷态 339.28 → 299.25 MiB。候选 12 组 PG 临时写出零，资源数值均在限额内，日期布局同池五项冷热两组 CPU 仍有波动。保留主判定退出 1 与首轮不确定状态，扩样不覆盖。并发、独立 SQL、开盘及回滚计量见同一报告。
- 绿灯只对应代码和判定工具的行为测试。旧 v3 超线及本次 D30、D22 的不确定指标留档。新候选未执行正式 D9、D15 或实际历史 D22，原一次性补充包授权未沿用。未进行产品验收、合并、推送、部署或归档。
