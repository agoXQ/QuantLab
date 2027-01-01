# 研究模式首批发布 · 整版验收报告

## 环境与版本

2027-01-02，QuantLab 后端，唯一成员 `fix-mcp-market-preflight`。验收候选 `8b3308a9941bbb140443e82dfcf1cf44cab67c4e`。仅显式 research 新任务使用 v4 证据。默认和显式 strict、Web 与自动严格任务延续原规则，已有预检和任务依签名版本重验。运行包仅包含 backtest、mcp 两个程序及校验文件。无 Web、数据库迁移、行情回填或严格模式切换。

## AC、场景、命令、预期、实测、结论与证据

[预期清单](evidence/test-02/expectations.md)和[执行说明](evidence/test-02/commands.md)对应以下用例。第二轮采用新测试目录和空库。

|场景|核验与实测|结论|
|---|---|---|
|AC-01 三所映射与异常限价|[市场集成](evidence/test-02/market.log)中 TestThreeVenueLimits、TestBSEFirstDay、TestVenueIdentityAndLimitsFailClosed 验证北交所首日合法零下限、错日、撤回、重复与越界。[冻结证据](evidence/test-02/supplement.log)验证历史包与直读一致、陈旧数据失效。|通过|
|AC-02 上市前与资料冲突|TestVenueListing、TestVenueListingWarmupExamples 和身份冲突用例核对预热首日前后，不用首根日线倒推上市日。|通过|
|AC-03 研究池、严格模式及重验|[TestEffectiveLimits](evidence/test-02/server.log)原池 12 条未知仅在剔除股，有效池 12 条已核实、0 未知可提交。保留股缺证、空样本均拒绝。修订或被剔除股改变后重验拒绝。TestResearchRollout 在两种批次顺序下仅研究模式放行北证样例。旧报告不虚构有效统计。[Web 入口和旧版本](evidence/test-02/svc.log)、[宽窄池冻结](evidence/test-02/supplement.log)与重试通过。|通过|
|AC-04 停牌和疑点|TestSessionArchive、TestSessionChain、TestSessionEnd 与 [15 项 Python 测试、数据库对账及 TestFrozenHalt](evidence/test-02/supplement.log)验证停牌延续、断链和冲突，核实停牌期间禁止买卖，未证实日期保留缺口。|通过|
|AC-05 MCP 反馈与审计|[TestOpeningRejectionAudit](evidence/test-02/transport.log)检查拒绝原因与审计白名单，轮询、授权、额度、重试和[研究调用链](evidence/test-02/research.log)通过。|通过|
|AC-06 双模式复验|[本轮 5,588 股模拟](evidence/test-02/wide.log)与[先前服务器原策略验证](evidence/ac06-server.md)分列如下。|通过|

### 两组数据的适用范围

- 本轮整版模拟测试采用原区间 2024-01-01 至 2026-12-16，716 日加 60 日预热，预热起点 2023-10-09。strict 缺口 68,720，保持 PRICE_GAP。research 剩余 3,061 个缺口，剔除 637 只，保留 4,951 只。有效池 3,400,802 条开盘限价全部核实，MCP 提交、执行至 COMPLETED、报告读取均通过。
- 原策略 123 版本 140 已在开发提交 `0e588aa4` 做一次服务器隔离回测，原可选参数未保存，采用默认值。未引入额外停牌补证。旧版复现 199,939 条限价未知，开发版研究模式剔除 424 只、保留 5,164 只，有效池 3,554,541 条已核实，未知 0。严格模式仍有 68,720 个缺口。研究报告逐日对齐 716 个交易日。**未在整版候选再次运行生产策略**。已核对从该提交至本版的预检修复运行代码没有改变，新增主干回归单独覆盖。两组样本不得互换。

## 遗留风险及复验

- 首轮 `f4d593b6` 的 TestPreparedOpening 混用 v0 与 v4，保留[版本差异](evidence/test-01/modes-red.log)与[修复验证](evidence/test-01/frozen-green.log)。回 Coding 后只修改 prepared_test.go，独立试合并重验。严格和研究分别测试 1、1,000 只证券，完整记录、限价和读取次数全部一致。首轮的 Python 缺包和历史包空库均改用专用环境、项目夹具重跑。第一轮不用于交付。
- 研究模式会按含预热的完整区间事后筛样，可能产生选择偏差。保留股有未核实开盘限价仍拒绝。未解决的单源停牌、公告更正和严格模式缺口继续单独处理。
- 正式切换前需另行核实主干、生产版本与在途任务，确认备份、回切和发布窗口。先保证执行端能读取 v4，异常时暂停新研究请求并保留兼容读取，排空在途任务并处理有效预检后再回切。未执行生产切换或线上写入冒烟。

## 整版清单与验证（retained-v2 生产交付）

- [清单](evidence/test-02/freeze.out) `cb8fdd79e326312b35d4a5b0dba8a6c2bed8d9de778c5153db0d3695c4cb6bcf`，树 `769167dd4cab0b49a96feb732823883e03107765`。目标 `prod/quantlab.wang/backend`，手动触发，Git 分支 `refs/heads/dev`。
- [实测版本](evidence/test-02/baseline.log) `715083bed3a89bfcd1b4749dfe269f10043966bf`，修订 `tracking-715083be-0101-02`。已对照归档的上次发布回执和进程摘要。至主干 `bb72bc373e5373f03914de6b0c1aff9e78650219` 仅有 OpenSpec 归档，排除 openspec 后应用树一致，流程按等价提交映射。[状态](evidence/test-02/status.out)无未决操作。
- 第 1 代开发起点 `981c99bf189d4f48ce815e49e3636b642f35dac4`，来源 `5a7964b547b2fb7a66062e161f19b4bd73c40a30`。相对生产的[应用差异](evidence/test-02/production-diff.paths)共 33 文件，完整摘要 `2134fecedb0a9fa4f171e1f79a5db8e90abea9f1f57b92a88596517f97851943`，与来源一致。没有附加修复、其他待交付成员、撤销项或同版依赖。
- [试合](evidence/test-02/stage-review.log)无冲突，保留主干基准走势、跟踪列表和月赛。[走势权限及接口](evidence/test-02/gateway.log)、[跟踪和月赛调度](evidence/test-02/forward.log)、5,577 股跟踪规模测试通过。
- testRun `b72af7c49a824cca9e32ffd1897120c3` 和 buildRun `4829c0c497fc4f23ac5c1c13497abbde` 分别位于 `/Users/agoxq/.devflow/validation/preflight-0102-0115-02/test` 和同级 `build`。提交、树及[依赖锁](evidence/test-02/test.lock)一致。Go 1.25.0，PostgreSQL 16.16，Python 使用 psycopg 3.2.13。
- [构建](evidence/test-02/build.log)为 Linux amd64，静态链接，[独立解包核验](evidence/test-02/package-verify.log)通过。制品 `build/research-preflight.tar.gz` SHA-256 `aa6da014317a63d932f8cdad689a3a883de97270072efabc310ac70916c59cfd`。与首轮逐程序比对字节一致，使用第二轮制品。

### 整版结论

必要项通过，待用户验收。共 51 个有测试的 Go 包通过，全包运行后对受影响模块执行 go vet，11 项竞态检查通过。分组集成测试中 13 个需要特殊环境的用例均已单独补跑通过，含 5,500 股 1,452 日扫描。见[逐项结果](evidence/test-02/skip-recheck.log)。[最终基线](evidence/test-02/final-baseline.log)和[未决操作复查](evidence/test-02/final-status.out)均无变化。[临时测试库已清理](evidence/test-02/cleanup.log)。未合入、未发布，用户验收与生产授权分开记录。
