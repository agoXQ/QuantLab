# 变更交接
- 当前阶段 Deploy，两仓均已上线并验证。见 [测试报告](test-report.md) 和 [开发记录](coding.md)。
- 无生产阻塞。下一步仅归档、核对远端并释放本项占用，禁止重复部署。

|决策|状态|日期、范围、版本、用户决定依据|
|---|---|---|
|需求 v1|未确认，由 v2 取代|2027-01-01，社区列表、详情和评论统一公开署名，全部及五个主题板块、按帖讨论和发布归类。AC-1.1 至 AC-1.4。|
|需求 v2|未确认，由 v3 取代|2027-01-01，保留 v1，新增卡片标签、预测文案去重、投票后看比例、公式选股及 K 线训练。AC-1.1 至 AC-1.7。|
|需求 v3|未确认，由 v4 取代|2027-01-01，保留 v2，新增我的发布、本人单帖删除与紧凑卡片。AC-1.1 至 AC-1.10。|
|需求 v4|未确认，由 v5 取代|2027-01-01，投前看统计，卡片与 K 线弹窗均可投，投后同步隐藏按钮，上下留白各 6px。AC-1.1 至 AC-1.11。|
|需求 v5|已确认|2027-01-01，用户在 PRD v5 和每日投票预览后明确回复“确认这版需求，继续技术设计吧”。覆盖 PRD v5 全部 AC-1.1 至 AC-1.12、57 个场景。两仓同范围 52a988590240494c58d127ac893381c12d32e26bf1ba597a0d2ef0a7ba9e6be6。|
|技术设计 v1|已确认|2027-01-01，design.md 的 D1 至 D8、tasks.md 的 1.1 至 1.8、2.1 至 2.6 和 3.1，以及下列两仓基线。用户回复“确认技术方案、任务和开发基线，继续编码和测试吧”。两仓 coding 范围 bff5ac4ca809b0f2de3c0b1eb904f18ace42658d8d26b0973d3600e4b296932e。|
|产品验收|已通过|2027-01-01，c4e49443 和 7d624ab0，用户原文见末尾。|
|生产授权|已指示上线|限同版本 quantlab.wang，尝试见交接记录。|

## 变更与回退历史

2027-01-01 两条社区页批注为“我们这里展示实际的用户名称吧”和“我们这里把不同的内容做成不同的板块吧，例如个股预测、公式讨论等，然后用户可以自己选择感兴趣的板块，进行讨论之类的”。昵称优先、板块划分及讨论范围为待确认建议。另一个变更 count-community-contributors 负责人数统计，与本次分别评审。

2027-01-01 追加批注“这里可以让用户在这个卡片进行投票吧，增加一点交互性，用户点击后就可以看到当前看涨看跌的比例，然后内容需要优化一下，目前标题和内容是重复的”“这里做一些可交互的功能吧，例如公式选股等、k线训练等。而且可以加上不同的标签”。更新为 v2，投票截止、公式适用范围及标签选项为建议。没有已确认的下游审批。

2027-01-01 用户追加“用户需要能有一个地方查看他发布的内容然后支持删除内容。然后每一个卡片的信息密度有点低，我们可以做紧凑一点吗”。更新为 v3。管理入口、删除边界与首屏目标为建议。无已批准的下游范围。

2027-01-01 用户追加“我们的个股预测这里的交互可以优化一下，用户在没投票之前就可以看到投票的情况。然后用户可以在这个卡片上点击后弹出一个k线弹窗，然后弹窗里面包含了投票的详情和按钮，这个卡片上的投票按钮保留，如果用户投票之后再隐藏按钮”。预览留白选择为 6px。v4 取代投前隐藏统计的旧提议，调整 AC-1.6、AC-1.7、AC-1.10，新增 AC-1.11。访客可读汇总、日线默认口径和历史帖展示为建议。无已批准的下游范围。

2027-01-01 用户补充“不展示具体的票数吧，之间显示比例就行了。这个投票需要限制发布当天投票吧，还有就是我们需要维护一下投票的数据，不同用户在同一天对同一个股票的投票实际上是共享的池子。用户第二天的投票重新计算”。v5 取代 v4 展示票数的提议，更新 AC-1.6、AC-1.9 并新增 AC-1.12。沿用北京时间自然日，建议独立行情页同步隐藏票数。无已批准的下游范围。

2027-01-01 用户确认 PRD v5 并要求继续技术设计。初次审批引用包含额外说明，检查无法逐字匹配，已改为 review 原文，日期和范围未变。两仓 td 检查均通过，完成 TD v1。未改 PRD、规格或业务代码。

## 证据索引

### TD v1
- 两仓 inspect --change 选择 retained-v2 6aff86d29d63b9fce0ba5d10b5f851d7bd053126，td 继承 .agents/skills/devflow-td/SKILL.md，使用 FLOW.md 与 openspec/schemas/devflow。openspec validate add-community-boards --strict 通过，两个 check --action td 均返回 0，范围与需求 v5 相同。仅 gates.json 的 td 有批准记录。
- 逐项检查了 12 条要求、57 个同名场景的输入和输出、设计追踪表与 15 项未勾选任务的双向引用、任务编号和依赖顺序。文档 SHA-256 为 design.md f9fadb4eed916040a52fbb00d3d1ca1fa771fe8abfeda3dbb72c8ea41fe71b0b，tasks.md ca449b54ae6edf643b454943a3cefec1f46e0b629f9c0089bd511eed26bb4be8。文件摘要用于评审版本识别，不替代 coding 范围。
- git ls-remote origin refs/heads/dev 与两仓本地 origin/dev 一致。拟用 QuantLab 6cb652c93dddaa8dc10d6587426e2d5a6fa9976a、QuantLab-FE a7b5752cbf8bdbe68dd1aa161491dacf356ace7f。前端相对 PRD 参考提交的变化限策略展示。两仓主目录均有无关编辑，不直接用作基线。
- 规格主仓无本变更 isolation.json。两个 workspace status 均为 unbound、generation=null、next=start，无本项已有开发提交、保护点或运行记录。两仓 check --action coding 均返回 3，提示 no binding，尚未产生 coding 范围。无需恢复或迁移。测试、构建和部署均未执行。

### v5
- 两仓有效版本和参考快照同 v1。核对行情服务、投票表唯一键和行情页展示逻辑。57 个场景的编号、名称、条件与结果一致，openspec validate add-community-boards --strict 通过。两仓 check --action td 均返回 3，仅缺 td 决定。待审范围 52a988590240494c58d127ac893381c12d32e26bf1ba597a0d2ef0a7ba9e6be6。未变更审批、业务代码或线上数据。

### v4
- 两仓有效版本和参考快照同 v1。52 个场景的编号、名称、条件与结果一致，openspec validate add-community-boards --strict 通过。两仓 check --action td 均返回 3，仅缺 td 决定。待审范围 02377662cb0b1f5cdf6b5718bcb07d4c887b59a54c535f66667155ecda24f0e2。未变更审批、业务代码或线上数据。

### v3
- 规格主仓与前端沿用 v1 所列有效版本和参考快照。45 个场景编号、名称、前置条件与结果一致，openspec validate add-community-boards --strict 通过。两仓 check --action td 均返回 3，仅缺 td 决定。待审范围 50523c7307dff0c50a763025d11347106e741ef13e7873fdbfcfa6154a976a91。未改审批，未进入技术设计或开发，未操作实际帖子。

### v2
- 33 个场景的编号、名称、前置条件与预期逐项一致，openspec validate add-community-boards --strict 通过。两仓沿用相同有效版本，check --action td 均返回 3，仅缺 td 决定。待审范围 8514f3ed2020c7ec1b49e3e604f031e2a0f9a7d1101dba23e6c54fc61d23c3d1。未改审批、业务代码或线上数据。

### v1
- proposal.md、prd.md 与 specs/community-boards/spec.md 已齐，18 个场景名称与编号逐项一致。openspec validate add-community-boards --strict 通过。
- 规格主仓 QuantLab 和目标仓 QuantLab-FE 均命中 retained-v2，版本 6aff86d29d63b9fce0ba5d10b5f851d7bd053126，prd 继承 .agents/skills/devflow-prd/SKILL.md。两仓均未绑定工作树。只读参考本地 origin/dev 快照 6cb652c9、1977399，未选定开发基线。
- 两仓 check --action td 均返回 3，仅缺 td 决定。待审范围 26745e2d4649c7adf56bde82a5aef6562c8214764eaddd470309fa116dba232d。gates.json 无审批。未进入设计、开发、测试或发布。

开发起点 6cb652c93dddaa8dc10d6587426e2d5a6fa9976a，完整差异与 Git 原始字节 SHA-256 一致。

reviewed QuantLab 1 9f602f235bb48d5be9b2e8e34afd2d13eeed544e bbcefdb0b0d52f2701202987f76670cec2baad0de88acd46f44d82b63fa5b9a6 59 个文件，单提交。复核五份协议和生成文件、存储迁移、事务、网关投影、公式和训练链路及隔离测试。

开发起点 a7b5752cbf8bdbe68dd1aa161491dacf356ace7f，完整差异与 Git 原始字节 SHA-256 一致。

reviewed QuantLab-FE 1 178c0c317c79cafdfa5b06817a8a6d713d0ff7dd f2775250959825274accd808e2aef32e3cc53668eab8ed7312715f372306d3b7 21 个文件，单提交。复核社区、行情、选股和训练路径、样式、请求契约与浏览器测试。

reviewed QuantLab-FE 1 959bd13fd177749569f600c682b39343dff82ccb 3dbc742612f3476ac9b0533a61377028364314972826bdd217fae98b0ca50206 22 个文件。复核首轮 21 文件及增量的主题渲染、换行、选满提示和独立浏览器回归。

## 2027-01-01 编码和测试交接

15 项任务完成。首轮 AC-1.5 详情遗漏公式主题，退回 Coding 修复 2.2。前端首轮 73695d43 仅留作失败证据。按原范围重新试合及构建，最终组合严格校验及两仓 Test 准入通过。两棵第 1 代开发树已提交并复核，无暂存、未暂存或未跟踪源码。前端进度检查提示 ignored，仅 dist/ 与 node_modules/ 可再生文件未保护。没有额外进度快照。测试服务及临时数据库已停止，保留开发树、独立导出及证据。

以下为待验收范围，未登记用户决定。两个目标均只含 add-community-boards。两仓的部署与合入另行核实。

- prod/quantlab.wang/backend，H c4e49443290cf80222bcc446f8daaf26d8737269，R 9c060cd28840b9aad15cd1ded306d7f49a5e9a450ec9cfd90045ede63886c73c。
  - group 96ff554923b9a5f303cd1774f5aa5eca7cc78857c617ef59d65f3ad5be4ad797
  - scope 6a69fe1a21b57ab0a4d211ba829b26e89970748a6f1ec45be76c38653240f0b0

- prod/quantlab.wang/web，H 7d624ab0169e95398eae6de1acb94d8124d05836，R ac087458172b1d8ea821b19de003bfc91a4d9b31fab699ac7692ea0d33ae19e6。
  - group 8b73cff7ba89a803f8524c93390818b5e9cb13a93580f6e207d0d189ded06625
  - scope 71861b3b625ebf9f4ca199956d82725ccec776951f412bc795583a3e6c653c3c

## 2027-01-01 prepare-release

用户原文“验收通过，继续部署上线吧”。承接上方两份已验收整版与测试报告，仅 add-community-boards。分别登记验收与生产决定，不含其他候选。
用户回复“验收通过，继续部署上线吧”，对应报告中的 c4e49443 与 7d624ab0 和本次联合发布，见 review.md 和 release.md。

## 2027-01-01 production

用户原文“验收通过，继续部署上线吧”。承接上方两份已验收整版与测试报告，仅 add-community-boards。分别登记验收与生产决定，不含其他候选。

- prod/quantlab.wang/backend，尝试 boards-c4e49443-0101-01，制品 c00c318ec34c1810ab31be22783cee1d0f9895bb7a4bf96c271eade1cb452874，前置修订 reset-d31ecca2-0101-01+reset-enable-d31ecca2-0101-02。group 3eeb1964ebb6e07a41cb3ddb3aab3f5fc5a40a55726150d6215cb8ad0d78d6b8，scope e1958bd4c87d55c51173e500cd507cb107db7e6d266b0c891599986e379b28e2。

- prod/quantlab.wang/web，尝试 web-boards-7d624ab0-0101-01，制品 4840d231e466251b32a3a8772bfa136dd43b3b2be73e91d08fafe6aa0b29f13b，前置修订 web-reset-7259c8c1-0101-01。group 0bd62a9dd5db73c3b4935fa5a5ff2dd9b114df18da315dc19ff5052aab0e4b8f，scope b3d27cd9e3815f331e934df537b96f310390aea606f236891e6946a59d636ed8。

## 2027-01-01 production

用户原文“授权重试同一版本”。承接上方两份已验收整版与测试报告，仅 add-community-boards。本次仅登记第二次生产尝试，保留首次执行和回切记录，使用原验收。

- prod/quantlab.wang/backend，尝试 boards-c4e49443-0101-02，制品 c00c318ec34c1810ab31be22783cee1d0f9895bb7a4bf96c271eade1cb452874，前置修订 boards-c4e49443-0101-01-rollback-ab4eca46。group bb3f2d44e2a265e9b22f13fd64fb5bc498a6e7db3292d54adc78f26232d4c7cf，scope 368ac3695837016759bab69d4f7086bb9c54999611b7c3111093a58016a5302c。

- prod/quantlab.wang/web，尝试 web-boards-7d624ab0-0101-02，制品 4840d231e466251b32a3a8772bfa136dd43b3b2be73e91d08fafe6aa0b29f13b，前置修订 web-boards-7d624ab0-0101-01-rollback-674300。group 78c042084fd68884bc083b2e93d738c1b126d5459210402df30bb4b14f5beec9，scope 91fda319bf87f4488c751508e0e620d52d91067b9077a7dcf7c25a2b563280f6。
用户回复“授权重试同一版本”。仅限以上新尝试。

## 2027-01-01 production

用户原文“授权按上述方案重试”。承接上方两份已验收整版与测试报告，仅 add-community-boards。用户回复“授权按上述方案重试”。本次仅登记第三次生产尝试，保留前两次执行和回切记录，使用原验收。

- prod/quantlab.wang/backend，尝试 boards-c4e49443-0101-03，制品 c00c318ec34c1810ab31be22783cee1d0f9895bb7a4bf96c271eade1cb452874，前置修订 boards-c4e49443-0101-02-rollback-fd4627bd。group abcea11b5d528d7944ae80c2c929d015c930065e11d74128a03ed9b2780ae383，scope d0105c940517f5d2d594f6d5140681c2eb92293512afbcbee5debb579190962d。

- prod/quantlab.wang/web，尝试 web-boards-7d624ab0-0101-03，制品 4840d231e466251b32a3a8772bfa136dd43b3b2be73e91d08fafe6aa0b29f13b，前置修订 web-boards-7d624ab0-0101-02-rollback-656005。group 46e1739865fa9b796c6b328313521873ab61239e3f68dc53523bedf46827bfb0，scope 437f44351ba5cb11210a20a71653916412d13f69285caf14e0c2e6497232d0b2。

## 2027-01-01 20:58 发布交接

前两次验证分别因刷新位置和验证进程退出问题回切，均已核对旧版及登记恢复。第三次经用户授权原版本重试，后端 c4e49443、前端 7d624ab0 已交付。成功回执 466a180914ee037f177273e6592b6f03221d053920ca669c5db2ee28e4800c23。实测与回退记录见 [发布报告](release.md)。未修改行情定时任务，市场宽度任务原有独立失败需另查。两仓 dev 落点已复核，只推送本次归档及对应规格。
