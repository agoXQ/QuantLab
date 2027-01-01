# MCP 全市场预检修复 · 开发证据

## 实现版本与范围

2027-01-01，QuantLab 第 1 代，基线 981c99bf189d4f48ce815e49e3636b642f35dac4。仅修改后端、行情核对工具与测试。项目目录和代码路径分别见 review.md、isolation.json。

用户最后选择「仅用模拟数据验证，暂不复制生产资料」。原始预检仅作为统计对照。隔离库通过脚本生成证券、交易日、独立停牌观测、上市日期、行情及上下限。策略使用测试身份及 CODELIKE、MA、REF、LLV 组合，未读取或复制实际用户规则。真实账户、生产行情、策略 123 版本 140 没有在此次复验中运行。

## 任务、AC、测试路径与 Red / Green / Refactor 证据

### 1.1 · AC-01

- Red 以 COVERAGE_SCAN_TEST_DSN 指向空库，执行 go test -count=1 ./app/market/infrastructure/postgres -run TestThreeVenueLimits。999 股、1000 股和部分修订各出现 checked=2 unknown=1，只有沪深触板。
- Green 在 narrow、staged、wide、overlay 的 SQL 统一三所后缀，遇北股放弃仅沪深可信的旧缓存，回源可见修订。三个分支均核实三股。
- 回归 TestVenueIdentityAndLimitsFailClosed 校验撤回整日三股、重复、日期错误和开盘越界。TestLimitOverlay、TestWarmSQLParity 通过。初次测试把撤回整日错误地预期为单股，已按整日三股纠正，未计作实现失败。

### 1.2 · AC-02

- Red 同包 TestVenueListing 报 missing=1 unlisted=0 PRICE_GAP。
- Green 最近日历可见的完整 stock_basic 仅作回溯上市边界，绑定修订并处理撤销、冲突和无证据。单股上市前 unlisted=1，上市日起缺行情继续拒绝。
- 回归 TestVenueListingWarmupExamples 对三只合成样本在 2023-10-09 得出 unlisted=3、missing=0、NO_TRADABLE_SAMPLE。异常身份、资料撤回和重复测试通过。

### 1.3 · AC-04

- Red test_reconcile.GapBreakdown 单源 S 仅得到 MISSING，无法区分 HALT_UNCONFIRMED。
- Green 复用现有独立验证，新增缺日线分类、年和市场统计及可选 --gap-details。保留单源、冲突、盘中、无观测与已验证全天停牌的区别，准入规则不放宽。BaoStock 现有股票采集器覆盖沪深，未加入未经核实的北股停牌来源。
- 回归 scripts/market-data 下 python -m unittest test_reconcile 共 9 项通过。模拟 3,061 个差额，其中 2,994 个仅有停牌事件，67 个无观测，无一升级为核实停牌。隔离 PostgreSQL 运行 reconcile_pg.py 通过，核对明细、参考修订、幂等、回滚、历史数据不变。TestSupplement 覆盖同日独立报价、停牌和冲突。真实证券日清单未复制和逐项核查。

### 2.1 · AC-03

- Red TestEffectiveLimits 在剔除股限价未知、保留股完整时得到 OPENING_EVIDENCE_MISSING。
- Green 宽池按证券折叠时累计排除量，窄池和暂存按代码核对缺口集合。保留请求池原统计，另绑定有效池计数。在预检、报告和提示中区分。
- 回归保留股 12 条限价完整、剔除股 12 条未知仍可提交。若保留股一条越界则拒绝。严格缺日线、空样本仍分别拒绝。共享分批、模式隔离测试通过。

### 2.2 · AC-03

- Red TestFrozenLegacyVenue 报 legacy frozen coverage invalidated。TestEffectiveEvidenceCompaction 报 report lost retained sample proof。
- Green 新证明标记版本，提交及重放按原冻结版本重建，旧版本不套用北股映射。保留报告精简后的有效统计及校验。
- 回归上述测试通过。TestEffectiveLimits 实测同版重建成功，单独更改限价修订号、改动剔除股日线均失效。旧预览和重试按现有规则核对。

### 2.3 · AC-05

- Red TestOpeningRejectionAudit 得到 rejected，预期 OPENING_EVIDENCE_MISSING。
- Green 预检补充有效池统计和纠正指引，审计仅追加明确原因码。回归未知文本保持 rejected，已有轮询和额度逻辑不变。TestPreflightPolling、TestOpeningRejectionAudit 通过。

### 3.1 · AC-06 模拟验证

- Red 在改动业务代码前运行 TestMarketPreflightReplica。旧逻辑严格模式 68,720 个缺口、未上市 99,507、停牌 2,308。研究模式剔除 770、保留 4,818、限价未核实 199,939，OPENING_EVIDENCE_MISSING，未签发预览。第一次编译时测试适配器类型错误已更正，未作失败证据。
- 初版模拟将 2,308 次停牌生成为零量日线，导致原池已核实条数多 2,308。后续夹具把这些改为单独的模拟停牌观测，不再产生该日行情。对照时区分该夹具差异。
- Green 第一轮修复后走通 MCP 调用、批量预检、签发、提交重验、隔离队列、执行、报告读取。模拟任务 1 为 COMPLETED，进度 1，1 笔成交、1 份报告。整体用时 287.37 秒含建库数据准备。仅验证流程，不解读模拟收益。

- [第二轮隔离复验](evidence/simulation.log)使用全新模拟库，区间 2024-01-01 至 2026-12-16，模拟预热首日 2023-10-09。5,588 只证券，716 个交易日加 60 日预热。严格预检耗时 18.02 秒，未上市 165,166 项、已核实停牌 2,308 项、缺口 3,061 项，按 PRICE_GAP 拒绝。研究预检耗时 78.32 秒，剔除 637 只，保留 4,951 只，原池与有效池分别核实 3,853,833 和 3,400,802 条限价，未核实均为 0，可提交。回测终态 COMPLETED，有 1 笔模拟成交、1 份可读报告。全程含准备共 234.80 秒。已停止并确认移除本次专用临时数据库容器。

## 复现和回归

使用 Go 1.25、PostgreSQL 16 独立测试库。每次全规模运行指向全新空库，启用 integration、replaybench 和 QL_SYNTHETIC_WIDE=1，执行 go test -tags='integration replaybench' -timeout 30m -count=1 -run '^TestMarketPreflightReplica$' -v ./app/backtest/tests。仅本机回环，测试账号，未调用生产服务。常规 PostgreSQL 测试使用 QL_TEST_PG、COVERAGE_SCAN_TEST_DSN，独立补充测试使用 REPLAY_TEST_DSN。

[数据库回归](evidence/pg.log)覆盖 Market PostgreSQL、Backtest server、MCP transport。[定向回归](evidence/focused.log)覆盖边界与提交。go vet 检查行情、回测 server、svc、backtestjob、MCP transport 及 replaydata 未报错。项目中其他依赖专项数据源的可选用例未据此计为通过。

[常规 Go 测试](evidence/packages.log)以 go test -p 3 -count=1 ./app/backtest/... ./app/mcp/... ./app/market/infrastructure/postgres/... ./pkg/replaydata/... 执行，31 个包返回 ok，另有无测试文件的包。2025 对照窗口按 2025-01-01 至 2026-12-16 假设，仅对第一轮修复后的同一模拟数据执行行情层 PreviewInView。预热从模拟日历 2024-10-02 开始，474 个主交易日，71,008 项未上市，2,601,044 条限价已核实，未知 0。合成缺口集中在 2024 年初，这个窗口没有日线缺口，不能据此推断真实 597 股剔除结果。

## 开发来源与冲突处理

本地提交 f32a7c152bb6fda88386679e1524e976ba359da0，父提交与批准基线一致。candidate inspect 的完整二进制差异与 git diff --binary --full-index 比对相同，25 个文件，702 行新增、36 行删除。仅限自有分支中行情、回测、MCP、replaydata、核对工具与测试，未夹带生产资料、主仓未提交修改或其他任务提交。未合入、未推送及未发布。

## 服务器只读诊断

2027-01-01 用户另行授权在服务器内检查原策略，不复制生产资料。修复版本 f32a7c15，临时 Linux 诊断程序 SHA-256 为 e718484d6d584b310b04b8b32fd6cd6c490274c675e42f6e4eb98480e809513e。通过 Go overlay 增加独立入口，不更改业务实现。在服务器内读取策略 123 版本 140 的公式、规则与交易计划，校验作者与版本创建人一致。按原区间 2024-01-01 至 2026-12-16、默认全市场、未复权行情 tushare-daily-raw-v1 检查。原失败请求的其他可选参数未保留，使用默认值。实际算得 60 日预热，起点 2023-10-09，主区间 716 个交易日。

使用只读可重复读事务，在同一个行情快照内调用 ResolveInputs、PrepareSnapshot、Coverage、PreviewWithRows 和 previewPlan.summarize。行情流用完即弃，不调用冻结、发布预览或提交。首次套接字路径失败，随后普通诊断用户无权读取历史限价包，均未算作通过。最终以低权限进程加服务原有读权限组完成，两次严格结果一致。下表为最终同快照数据。

|模式|请求池|缺口证券日|受影响证券|未上市|已核实停牌|剔除后保留|耗时|原因|
|---|---:|---:|---:|---:|---:|---:|---:|---|
|strict|5,588|3,061|630|165,166|2,308|不剔除|24.503 秒|PRICE_GAP|
|research|5,588|3,061|630|165,166|2,308|4,958|58.730 秒|OPENING_EVIDENCE_MISSING|

原池开盘限价核实 3,853,711 条、未核实 122 条。有效池核实 3,408,094 条、未核实 122 条。另以只读聚合交叉核对完整可见的 stock_basic、stk_limit、开市日历和原始日线。区间内 122 只北交所股票上市首日都有匹配的证券、日期、日线、数字型上下限，开盘价在区间内，全部下限为 0。wide_limits.go 的 priceKey 将 0 转为空，observe 将空下限记入 Unknown，能解释全部 122 项。本次未将其推定为无限价。真实 3,061 项缺口未按证据逐项定性。

完成后事务回滚，诊断连接和服务器临时目录均为 0，仅保留汇总信息。未写生产数据、未提交任务、未操作用户账户、未上线。原策略的实际数据预检与模拟通过结果不同，未签发预览或验证真实回测报告。

## 北交所首日限价复核

2027-01-01 按用户要求复核 AC-01、02、03、06，补正原先对首日限价的解释。依据[北交所交易制度解读](https://www.bse.cn/uploads/6/file/public/202111/20211119182131_imqohh30d0.pdf#page=8)、[交易规则 3.3.12](https://www.bse.cn/jygl_list/200028217.html)及[接口字段 28、29](https://www.bse.cn/uploads/6/file/public/202209/20220902201701_kas8vw9r25.pdf#page=12)，公开发行股票上市交易首日无价格涨跌幅限制，增发不适用。人民币上限 99999.99 和下限 0 分别代表无涨幅和无跌幅限制。[stk_limit 字段说明](https://tushare.pro/document/2?doc_id=183)仅定义上下限字段。服务器内另查首日 122 条，均为这组数值，完整修订、行情与证券日匹配。该结论不适用于所有零下限。

- Red 在 f32a7c15 上，TestBSEFirstDay 直读、严格暂存、宽池、预热及区间首日均得到 Checked=2、Unknown=1，部分修订报 invalid limit revision。
- Green 上市资料唯一匹配北交所股票、上市日期等于交易日且限价成对匹配时，记为已核实且不产生涨跌停命中。保留开盘有效性、停牌及其他撮合检查。上市修订与新版证据一起冻结，旧证据按原口径重建。仅修改已批准的三所证据判定内部实现，无新增接口或数据迁移。
- 回归覆盖撤回、重复、错码、非首日、沪市同值、无上市证据、非配对和无效开盘价，新快照重建、修订变化及旧版本。追加测试时一处变量引用编译错误已改正，未作为 Red。[定向用例](evidence/ipo-focused.log)、[隔离 PostgreSQL](evidence/pg-ipo.log) 和 [31 个 Go 包](evidence/broad-ipo.log) 均通过。go vet 检查行情、回测 svc 与 server 通过。已清理合成测试容器。

增量提交 d19536ce030809dbd0555eb6744e03b458219a95 仅含 8 个行情实现和测试文件。复核本代累计两个提交共 27 个文件，candidate inspect 与基线至 HEAD 的完整二进制差异相同。未合并或发布。

### 原策略只读复验

服务器内使用 d19536ce 的临时诊断程序，SHA-256 为 53a3def69d54551b69e57cafa3d9e92e52275ce6af63aa89f6092e47e9c70cac。沿用上次的只读事务、版本归属核验、数据范围及准入路径。策略 123、版本 140，2024-01-01 至 2026-12-16，原请求未留存的可选参数沿用默认值。全市场 5,588 只，预热 60 日从 2023-10-09 开始，主区间 716 个交易日。两种模式在同一份行情快照均检出 3,061 项日线缺口，涉及 630 只，未上市 165,166 项，已核实停牌 2,308 项。

|模式|数据准入|保留证券|原池限价核实 / 未核实|有效池限价核实 / 未核实|耗时|
|---|---|---:|---|---|---:|
|strict|PRICE_GAP|5,588|未执行|未执行|34.101 秒|
|research|READY|4,958|3,853,833 / 0|3,408,216 / 0|56.648 秒|

research 的 effective_pool_ready=true，data_status=ready。两池核实量各增加 122，剔除数量未变。未签发 MCP 预览、不生成可提交令牌、不创建任务或报告。未复制生产行情或规则，事务已回滚，临时目录、诊断连接复查均为 0。此结果仅证明数据预检通过。

### 1.3 后续只读核查

2027-01-01 已逐项核对原区间 2,994 条全天停牌候选及 67 项差额，见[核查报告与修复建议](evidence/strict-gap-audit.md)。3,061 项中的 1,268 项停牌有独立佐证，1,772 项停牌仅单源，16 项从摘牌日起不再需要行情，5 项存在冲突。未发现有成交证据的漏存日线。尚未实施这些修复，不能将预计减少量算作通过。

## 简化方案复验

2027-01-01 · 任务 1.3、1.2、2.2 及 3.1 只读部分。先按[差额核查](evidence/strict-gap-audit.md)复核原 2,994 项候选及 67 项差额，保留独立证据不足的缺口。

- Red · TestSessionEnd 摘牌日仍报 PRICE_GAP，missing=1。TestSessionArchive 两天连续停牌得到 suspended=0、missing=2。test_daily_conflict 把存在 daily 记录的停牌判为 HALT_MATCH。补充反例还复现了同证券同时存在 L 和 D 时误用摘牌记录。
- Green · 5828ab03 复用 Sessions、现有估值和双向拒单逻辑。v3 只纳入完整且未撤回的沪深摘牌边界。核对 archive 双源记录、交易所、日期、唯一全天 S、冲突行情、上一交易日实收或已核实停牌。冻结历史包摘要和修订，新旧证明与缓存区分，旧 v2 复验保持原语义。离线 reconcile.py 不再让未确认的前一日接续估值，也不允许同日成交冲突。未使用新来源、未回填行情。
- 性能回归 · 5828ab03 严格预检 148.535 秒得到 1,848 项，研究模式在 coverage 返回 errors.joinError，未得结果。虚构参数 EXPLAIN 显示嵌套循环反复扫描 latest。aa8689a2 通过限定证券日的 LATERAL 查询命中 observation_by_key，未修改超时、证据标准或索引。
- 测试 · 隔离 PostgreSQL 中 TestSessionEnd、TestSessionArchive 及[行情包](evidence/pg-indexed.log)、TestSupplement、TestFrozenLegacyVenue 通过。TestClosingAfterDelisting、TestFrozenHalt 和 TestHistoryWindows 验证摘牌、停牌估值和双向拒单。[31 个 Go 包](evidence/broad-indexed.log)通过，go vet 覆盖行情 postgres、回测 svc 与 server。Python 10 项及 reconcile_pg.py 通过，含断链与持续停牌。已移除模拟库容器。

### 原策略服务器结果

aa8689a2 只读诊断程序 SHA-256 为 47f40cd9799f8f1c37b1e9e0fb0ce30e8b80db3196524876c32d8f3df9b7571f。服务器内核对策略 123、版本 140 及作者归属，使用真实规则，未留存的可选参数沿用默认值。2024-01-01 至 2026-12-16，全市场 5,588 只，60 日预热始于 2023-10-09，主区间 716 日。未复权。按回测服务当前配置校验 retired-v4 摘要，在同一只读可重复读行情事务内执行生产预检代码，跳过写入及令牌签发。

|模式|结果|缺口|涉及证券|剔除后保留|限价核实 / 未核实|秒|
|---|---|---:|---:|---:|---|---:|
|strict|PRICE_GAP|1,848|427|不剔除|未执行|25.841|
|research|READY|1,848|427|5,161|原池 3,853,833 / 0，有效池 3,552,548 / 0|58.209|

与 d19536ce 相比，停牌从 2,308 增至 3,505，其中新增 1,197 项含预热 140 项。按代码和日期在服务器内独立回溯到最近实际成交，302 项直接与前收相符，878 项通过连续的历史包证据相连，17 项通过已有核实停牌接续。这 17 项解释了与原估算的差异。价格不符、途中缺证均为 0 项。3 只证券在摘牌日及以后共 16 项移出要求日线的范围，区间外合计数由 165,166 增至 165,182。3,061 − 1,197 − 16 = 1,848，涉及股票由 630 降至 427。未把剩余缺口判作真实成交数据缺失，严格模式仍禁止提交。研究模式 effective_pool_ready=true，data_status=ready。

服务器临时程序已删除，回滚完成。复查临时目录与诊断连接均为 0。未复制生产资料、写库、签发令牌、创建任务或生成报告。3.1 完整原策略隔离回测仍未测。未推送或部署。

## 沪深单源停牌定向补证

2027-01-02，北京时间。沿用 aa8689a2、任务 1.3 与 3.1 的只读部分。未更改业务仓、服务、定时采集或生产库。

1. 服务器只读重建差集，沪深 2,945 个单一全天 S 证券日中，历史包 dual 覆盖 1,251 项，另有 16 项已有 BaoStock 非交易观察。剩余 1,678 项均在 2026 年，涉及 400 只证券。按最近一次实际成交分成 452 段，向 BaoStock 仅查询公开证券代码和起止日期。
2. 临时使用候选版本 scripts/market-data/reconcile.py 的 fetch、parse、revisions、references 和 reconcile，脚本 SHA-256 为 ac1fe2e0fb3e513360aec56fca4f9908cfae65e692306c6f502a76ef2a4089c5。使用服务器 baostock 0.9.4，日线未复权，write=False。每段从之前的实际成交日查至目标段后第一个开市日。1 个额外对照日已进入摘牌区间，未返回报价，目标日全部有返回。
3. 1,678 项均为非交易观察。1,647 项在当前修订下满足 HALT_MATCH，9 项价格与最近实收不符，22 项涉及 4 只证券，前序日期含多个停复牌事件，故无法连续核实。后两类均未采纳。未调整价格、未合成交易。
4. 服务器上使用临时诊断程序，SHA-256 为 b41afa2e47ba40915e6476bfec502c70c39c2d678811da86f8edb9da5ebcf42e。仅在读取最新观测的 SQL 中增加只读参数输入，排除库内已有证券日，使用仅此次预检有效的临时编号。空输入严格模式与加入观察后的严格、研究模式在同一行情库可重复读快照运行，沿用现有前收、修订、停牌、缺口和准入判断。核对原策略 123、版本 140、归属及真实规则，未保存的可选参数取默认值。全市场 5,588 只，2024-01-01 至 2026-12-16，716 日及从 2023-10-09 开始的 60 日预热。

|预检|结果|缺口|涉及证券|已核实停牌|新证据命中|耗时（秒）|
|---|---|---:|---:|---:|---:|---:|
|原数据 strict|PRICE_GAP|1,848|427|3,505|0|48.039|
|补证 strict|PRICE_GAP|201|43|5,152|1,647|37.187|
|补证 research|READY|201|43|5,152|1,647|63.072|

研究模式保留 5,545 只，原池与有效池核实开盘限价分别为 3,853,833 和 3,823,957 条，未核实均为 0。effective_pool_ready 与 data_ready 均为真。按上次差集，201 项包含本批 31 项与本批以外的 170 项。严禁将剩余项一概认定为真实成交日线缺失。

仅保留新采集的外部公开行情、格式说明与校验文件，服务器临时目录 /var/tmp/ql-baostock-public.bqoR25HA，目录权限 0700，observations.jsonl.gz 的 SHA-256 为 9323dec421c86b76f800642b4cbffa2b696f310d66e63e5b78ca802562b4e1d4。包内含相邻日与待证观察，后续使用需按当时修订重验。未存放生产数据或策略。校验通过，已删除内存中间证据与诊断程序，事务已回滚，临时程序目录和诊断连接均为 0。没有向本地复制生产资料、创建任务、签发令牌或生成报告。此为隔离预检结果，未入生产库、未发布，3.1 完整隔离回测仍未测。

### 补证后剩余缺口核查

2027-01-02 在服务器上只读复现 201 个证券日、43 只股票。见[互斥分类、逐日回溯与修复建议](evidence/remaining-201.md)。首批 30 项具备接续依据，余量 171 是估算，未实施。未新增业务提交，3.1 完整隔离回测状态不变。

## 连续停牌接续与冲突日核查

2027-01-02，任务 1.3 和 2.2，3.1 仅限服务器只读部分。专属分支本地提交 0e7656e6。

- Red · 新增 TestSessionChain 在 aa8689a2 上复现跨预热链 missing=2、halted=0，已核实停牌后的观察日 missing=1、halted=1。
- Green · v4 在既有核验后只检查预热起点横跨停牌的归档证券及没有前收的 HALT_OBSERVED。按证券和上一实际成交日合并时间段，按开市日核验价格、全天 S、独立观察、有效修订和每日因子。缺证、冲突、变化或撤回时停止。只有区间内的核实结果进入 Sessions。链条摘要绑定实际收盘、修订及观测，预热前的日期不进入行情或策略。旧冻结任务保留 v3 及以前的逻辑。无新增表或服务。
- Regression · TestSessionChain 和 TestSessionArchive 通过，包含旧版重建、跨区间修订变更、同日多事件、时段、成交冲突、量价、撤回及微小因子变化。[模拟数据库行情测试](evidence/pg-chain.log)、TestSupplement、TestFrozenLegacyVenue、TestFrozenHalt、TestHistoryWindows、TestClosingAfterDelisting、[31 个 Go 包](evidence/broad-chain.log)及行情、回测 svc/server 的 go vet 通过。临时模拟库已停止。

[6 个冲突日的发行人公告](evidence/conflict-notices.md)全部支持当天处在停牌期。未更改原始修订，6 个当日和 24 个受影响后续证券日仍在缺口中。

### 服务器同快照对照

诊断程序 SHA-256 为 6b18188d06677ddab84cf4f6e84eb1a8a71e7f126afaad8acf9c3cc5297917d6。在服务器隔离内存中重新核验上次的 452 段公开行情，1,678 项中 1,647 项通过，9 项价格差异及 22 项断链继续保留。三次预检使用同一可重复读行情事务、相同的只读补证输入，旧版由 WithFrozenVenues 选择 v3，新版使用默认 v4。核实策略 123 版本 140 归属及真实规则，未留存的可选参数用默认值。原区间 2024-01-01 至 2026-12-16，716 日加 60 日预热，起点 2023-10-09，未复权全市场 5,588 只。

|版本与模式|结果|缺口|涉及股票|核实停牌|有效池|耗时（秒）|
|---|---|---:|---:|---:|---:|---:|
|v3 strict|PRICE_GAP|201|43|5,152|不剔除|42.364|
|v4 strict|PRICE_GAP|171|35|5,182|不剔除|26.719|
|v4 research|READY|171|35|5,182|5,553|61.259|

新增 30 项涉及 8 只证券，跨预热 19 项、已有观察接续 11 项。两次 v4 均命中相同数量。研究模式原池开盘核实 3,853,833 条、有效池 3,829,478 条，两池未知均为 0。有效池和数据状态均就绪。按前次差集，余下北交所单源 94、价格差异 42、冲突及后续断链 30、轻微因子变化 5。若 6 个冲突日经公告更正并且 30 项全部重验通过，预计剩 141 项，尚非实测。

只读事务已回滚。服务器诊断程序、临时核验数据已清理，残留目录与诊断连接均为 0。保留原公开行情包，未复制生产资料、写入生产库、发布、签发令牌、提交任务或运行完整回测。

## 研究模式首批整理

2027-01-02，0e7656e6 → 0e588aa4。按用户要求先整理研究模式，保留完整兼容读取路径。见[首批交付清单](research-rollout.md)。

- 2.2 先增加 TestResearchRollout。仅有 .BJ 限价的混合批次在两种顺序下均出现严格请求意外放行，拒绝原因为空。将新任务的选择集中到 frozen.Prepare，严格分支用 WithFrozenVenues(ctx, nil) 固定原口径，研究模式沿用 v4。保留按冻结版本重验。补 Web 入口 TestDirectFrozenFilter 断言。
- 2.1 复用 openingCounts，只有筛样的研究模式用有效池准入。TestReportOpeningScope 在整理时识别到旧报告误造有效统计，增加真实样本和有效统计同时存在的检查。原池字段保持可读。回归覆盖仅被剔除股票缺证、保留股缺证、混合批次、摘要、重试和缓存。见[定向用例](evidence/research-cut-focused.log)。
- 3.1 本地空库，模拟策略和模拟数据。QL_SYNTHETIC_WIDE=1，指定隔离 MCP_TEST_DSN，执行 `go test -tags='integration replaybench' -timeout 30m -count=1 -run '^TestMarketPreflightReplica$' -v ./app/backtest/tests`。严格 68,720 缺口，99,507 未上市，2,308 已核实停牌，按预期拒绝。研究模式 3,061 缺口，165,166 未上市，剔除 637 只，保留 4,951 只。原池 3,853,833 和有效池 3,400,802 条限价均无未知。提交、执行、COMPLETED 和报告读取通过，用例 92.43 秒。见[模拟日志](evidence/research-cut-final.log)。未执行真实策略完整回测，3.1 保持未测。
- [PostgreSQL 集成](evidence/pg-research-cut.log)用 COVERAGE_SCAN_TEST_DSN 和 QL_TEST_PG 指向临时库，执行 `go test -count=1 ./app/market/infrastructure/postgres`。另执行 `go test -p 3 -count=1 ./app/backtest/... ./app/mcp/... ./app/market/infrastructure/postgres/... ./pkg/replaydata/...`，[31 个包通过](evidence/broad-research-cut.log)。frozen、market/postgres、backtest 的 svc 和 server 通过 go vet，backtest 和 mcp 通过 go build。已确认临时容器自动移除。
- 以上为 Coding 回归。未访问生产环境、导入外部补证或操作用户账号。正式 Test 受 TDD 3.1 阻塞。

## 3.1 原策略服务器完整隔离回测

2027-01-02 用户明确授权在服务器执行原策略研究模式回测，沿用不复制生产资料、不操作用户账号的边界。见[输入、执行版本、命令、隔离及报告核验](evidence/ac06-server.md)与[脱敏运行日志](evidence/ac06-server.log)。原始可选参数未留存，沿用默认值。仅在服务器内存中处理输入，未导入前次临时停牌补证。

- Red 对照 981c99bf 经 MCP 复现 strict 的 68,720 项 PRICE_GAP 和 research 的 199,939 项 OPENING_EVIDENCE_MISSING。两者均拒绝提交，与原始反馈一致。旧版测试断言复现该失败行为。
- Green 候选 0e588aa4 使用相同策略 123、版本 140 和原区间，严格模式按首批边界保留原结果。研究模式原池 5,588 只，剩余 1,824 个缺口，剔除 424 只，保留 5,164 只。有效池 3,554,541 条开盘限价全部核实。
- 回归 仅候选研究模式提交一次。独立队列执行至 COMPLETED，完整报告可读，716 个净值点逐日对齐，报告与预检有效池证据一致。研究流程耗时 570.645 秒。生产只读，隔离容器、临时目录及连接清理通过。3.1 完成，无新业务改动。

## 2.2 整版回归发现的模式对照问题

2027-01-02 首轮 f4d593b6 在启用 PostgreSQL 夹具后，[TestPreparedOpening](evidence/test-01/frozen-red.log) 的 1 股及 1,000 股用例均失败。直接查询默认用 v4，首批严格任务走 v0，原断言混用了两个版本。回 Coding 对两种模式独立增加版本断言，[复现](evidence/test-01/modes-red.log)严格 0 对 4，研究两种池均通过。仅调整测试对照端，在严格分支显式指定原映射，实际 Prepare 输入保持不变，继续比较全部 Coverage、命中数、未知数和原始读取次数。两种模式共四组和[整个冻结包](evidence/test-01/frozen-green.log)通过，go vet 通过。提交 5a7964b5 只涉及 prepared_test.go，无业务改动。

首轮另有 Python 解释器缺 psycopg、空库未装历史包两项环境问题，切换已有隔离环境并按仓库脚本布置后分别通过，对应 supplement.log、pack-retry.log。首轮停止验收，保留原现场，下一轮重新试合、测试、构建。
