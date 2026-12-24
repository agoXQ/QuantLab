## 环境与版本

2026-12-24，QuantLab generation 1。已核对 test-1 与 build-2 运行目录的来源（isolation.json），均为 5c42fd0564b7e448e2fd23e8f2b9deaba674ab3b，树 6b1cbbdaa7c6e310e268541a93522737fa26df53，基线 117d1fc。Go 1.25.0 darwin/arm64、Docker PostgreSQL 16.16 aarch64。go.sum SHA-256 为 a4a05f77d4f65d917b8f7bc4c426392f9c6b74a3048982dce7ddd875add72c44。

在 build-2 以 GOOS=linux、GOARCH=amd64、CGO_ENABLED=0 和 go build -trimpath 编译两个命令，market-breadth 加 -tags breadthfeed。out/breadth-release.tgz 包含两个静态 ELF、受限查询、核验脚本、操作说明和宽度服务及定时器。SHA-256 为 bd5ca109c9bce6750684671b208c991dacb42aad511899ad81fc48db3cab02b5。未安装，生产原 drop-in 需单独核对和切换。

## AC、场景、命令、预期、实测、结论与证据

test-1 执行 go test -json -p 1 -count=1 ./app/market/infrastructure/postgres/breadth ./cmd/market-backfill ./cmd/market-breadth ./app/market/domain/breadth。默认轮 92 个测试及子测试通过，9 个需单独配置。另以 -tags breadthfeed 运行 TestRestrictedRows。双构建 go vet 通过。

|验收|预期与操作|实测|
|---|---|---|
|AC-1.9 完整输入日算|每轮恢复基线 11 日 60 日窗口，用受限角色运行 -daily -to 2026-12-24，每次须完成投影且小于 45 分钟|三次全部通过。测试规模 82306704 行背景明细、5573 只股票、309 日回看。按主键对六张结果表逐行生成摘要后对比普通构建原程序，三轮一致。见 evidence/br-ref.hash 和 br-export 文件。|
|AC-1.10 连续补齐|逐日核对 14–18、21–24 日的四周期、成分、个股和基准，重跑检查版本|verify-nine.sql 三轮通过。50157 条新增特征、36 条总计和 36 个基准点。自动重跑返回 skip published，人工相同来源重跑由 TestDaily 验证。|
|AC-1.10 输入缺失|整批迟到、单只缺失、旧值冲突和重复代码均不得产生错误数据|TestMissingCode、TestFactorRecheck、TestRepairScope 与 TestPendingUntilCutoff 通过。test_lookup.sql 的权限、撤回与编号碰撞，以及 test_overlap.sql 的历史一致性检查通过。|
|AC-1.11 迟到恢复|验证调度参数、跨午夜、修订变化后重查及末轮失败|TestIndependentTimer、TestReadyArguments、TestPendingUntilCutoff、TestAfterClose 通过。三段时区规则由 systemd-analyze calendar 校验。|
|AC-1.11 发布中断|写入授权被撤销、锁冲突及来源变化时保留旧指针和结果|TestDaily、TestBusyPublication、TestSourceMovedDuringPublication 通过。每次隔离复算前恢复旧行与指针。|

|轮次|审计秒|主档及成分秒|投影秒|总秒|
|---|---:|---:|---:|---:|
|1|5.88|3.82|24.27|34.63|
|2|4.79|3.39|22.49|31.26|
|3|4.35|3.13|22.35|30.84|

连续运行，未清理宿主缓存。生产同等级行数的合成数据，非生产副本。背景表约 17 GB。PG 统计在造数、建索引及多轮验证后累计 253 个临时文件、9370787697 字节，不能解释为单轮开销。原键扫描的 EXPLAIN ANALYZE 见 coding.md。

单独配置的九项均复验通过。BREADTH_CAPACITY=1 与 BREADTH_HISTORY_CAPACITY=1 使用第二个全新 PG16 容器，TestCandidateCapacity、TestRetainedVersions、TestHistoricalCapacity 验证三个指数池、309 日 618 页、5500 只股票的 240 项汇总和重跑版本不变。BREADTH_LOAD=5s 与 BREADTH_BASELINE=1 验证 TestBreadthLoad、TestOverviewBaseline，概览 P95 由 3.25 ms 到 2.94 ms。BREADTH_SAVED_CASES 使用归档 samples-v6/anomalies.json，退市、发行和数据库三项通过。MARKET_DRILL_TEST_DSN 指向空白 tdx_drill_ingest，TestPostgres_BackfillCheckpointRestart 通过。汇总为 101 项默认构建测试及子测试，另有 1 项 breadthfeed 专项。见 evidence/。

## 遗留风险及复验

本次结论仅覆盖隔离环境。模拟日历采用工作日、单行业、递增价格和固定因子，历史冲突在专门夹具验证。未在生产安装、启动新定时器、向供应商重取或写入。21:25 线上原任务运行中，仍截至 12 月 11 日。12 月 18 日 920097.BJ 缺首日因子，24 日尚无因子批次。实际补算前应重新确认缺口、供应商更正、运行版本、角色、备份及目标日期。若仍缺则保留旧结果。生产补数与上线结果不计入本报告。

## 生产反馈 2026-12-24

5c42fd0 的隔离验证只核对结果表和相同构建的读取，没有覆盖生产 market 与 breadthfeed 跨构建版本判断。生产九日数据已核对，但接口返回 stale。详见 release.md。原验收只绑定已执行版本，不能用于修订版。

## D6 修订验收 · 2026-12-24

候选 be171ba3eafb18ca41e286c3f95856adde8fb18d，树 c6a5f7e29850d48f52edef8c9b06a14e3588568b。isolation.json 独立导出 3 测试、4 构建，go.sum SHA256 a4a05f77d4f65d917b8f7bc4c426392f9c6b74a3048982dce7ddd875add72c44。

预期旧 69 日版本重新计算，六表不变，普通读取九日 ready，来源真实变化保留过期提示，已发布同版本跳过。实测通过。
- AC-1.9 同规模合成 PG16，恢复旧 69 日后，受限角色执行 go build -tags breadthfeed 生成的 market-breadth -daily -to 2026-12-24。三轮审计、名单、计算、总耗时分别为 4.46/3.20/21.64/29.87、6.91/3.93/30.35/44.11、9.99/5.07/37.26/53.64 秒。后两轮与其他测试共享资源。每轮六表行摘要排序后与 br-ref.hash 一致。见 evidence/d6-export-*。
- AC-1.10 逐轮 verify-nine.sql 与普通构建 TestMixedReader，九日每日期望 5573 条，四周期及 MA20 明细总数通过。模拟环境不替代生产对账。末轮 -daily -when-ready 输出 skip published 2026-12-24。
- AC-1.11 两种构建对照。25 股票专库上 go test -tags breadthfeed -count=1 -run 'TestMixed|TestRestrictedRows' 通过五项，含并发撤回、真实修订、六指数缺失和时区权限。临时目录模拟替换和恢复旧服务及 OnSuccess 文件，两项 SHA256 与生产一致，未在生产演练切换。
- go test -p 1 -json -count=1 ./app/market/infrastructure/postgres/breadth ./cmd/market-breadth ./cmd/market-backfill ./app/market/domain/breadth，设置 BREADTH_TEST_DSN、D6_DSN、BREADTH_SAVED_CASES。97 项含子测试通过。默认跳过的六项均按前述环境变量另跑通过，三项容量及两项负载见 evidence/d6-cap.log、d6-perf.log，概览 P95 4.84/4.97 ms。独立空库 TestPostgres_BackfillCheckpointRestart 通过。两种构建 go vet 均通过。
- 构建 GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -tags breadthfeed -o out/market-breadth ./cmd/market-breadth。静态 ELF SHA256 711a9932b0dd48353d626f1279a3188038e548bf3c73fd461ae558f3194cba9f。与 reader-frontier.sql、verify-nine.sql、recovery.md、服务、timer 和 90-breadth-ready.conf 打包 out/breadth-release.tgz，SHA256 62198a79949d18382b5ee19461c3a8ca93831747c61e734bcf27f3dbb58ee0a1。

线上仍运行旧版，九日 stale，22:13 旧任务执行期间沪深 300 和中证 500 网关查询约两秒返回 504。待任务退出后复核。新版本生产冒烟未执行。

## 生产基线整合 · 5fca4fd · 2026-12-24

6e6054f5f5e24cfa022d2e1fade2762e8ecc7518 上独立重放，经候选复核后导出测试 5 与构建 6，提交 5fca4fd926741448a7963e62061cbddc25f01cfb，树 d0801630af28f05a724c0d762dda96b8fbf3b8b2。go.sum 摘要与运行 4 相同。宽度程序依赖 market_ingest，需使用新包。

- AC-1.9、1.10 两个全新隔离 PG16，沿用 D6 命令与 82306704 行合成背景表，每轮恢复旧 69 日。总耗时 50.59、47.03、29.08 秒，阶段日志与六表摘要见 evidence/br2-run-*，均与原始 br-ref.hash 完全匹配。逐轮 verify-nine.sql 与普通 TestMixedReader 通过，九日 ready、四周期及 MA20 明细总数相符。首次两轮同时有其他测试负载。
- AC-1.11 末次 -daily -when-ready 返回 skip published 2026-12-24。小库受限构建 TestMixed 与 TestRestrictedRows 共 5 项通过。两种构建 go vet 通过。
- 运行 5 按 D6 方式 go test -p 1 -json -count=1 增加 ./app/market/infrastructure/postgres/market_ingest。另用四个独立空库按 CHART_COVERAGE_TEST_DSN、MARKET_INGEST_TEST_DSN、CHART_WINDOW_TEST_DSN、CHART_MONTH_TEST_DSN 执行采集与图表回归，合计 123 项唯一测试及子测试通过。三项容量另跑通过，合计 126 项，见 evidence/br2-tests.txt 与 br2-cap.log。生产 504 仍须单独实测。
- 运行 6 与运行 4 的交叉构建命令、打包清单相同，打包的六个部署文件逐个 cmp 一致。Linux amd64 程序 SHA256 d464b3cccb6d3540c80cfe2529aea5cb5d7343d83c14799fd26b3d400d11f53f，out/breadth-release.tgz SHA256 055c9096e9c71864b8c9595ec3d1bd9ab429c2c31709f77f856ff8a28deebaa4。
