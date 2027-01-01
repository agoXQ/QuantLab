# 变更交接

- 当前阶段 Deploy，2027-01-01 生产上线及验证成功，进入归档。已确认 Test v2 及相应合入、生产和安全回切。当前范围只含 manage-forward-tracking-list，双仓 dev，manual。AC-10 至 AC-19 共 42 场景通过。[验收报告](test-report.md) SHA-256 `d388454dcc5722fa9f691f62b7332386e7d6d627813871be57062578bf9573c1`。
- 无发布阻塞。生产后端 715083be、前端 5861ea01，用户 1 已授权，两期已开放报名，未回切。下一步按双仓封存、主仓归档、远端核验、释放本项绑定顺序交接。见[发布记录](release.md)。首个交易日需跟进结算。

|决策|状态|日期、范围、版本、用户决定依据|
|---|---|---|
|需求|已确认 v4|2027-01-01 用户原话「就用列表的形式吧，其他的保持不变，确认 PRD，进入 TD 阶段，完善一下技术方案和任务拆分。」覆盖 v4 列表及其余沿用的 AC-10 至 AC-19。初始依据如下。2027-01-01 浏览器标注 /forward「切换模拟盘」，要求新增类似策略列表的收益列表、进入原详情、限制数量、删除及区分已停止和正在跟踪。用户对名额和删除范围分别选择「10 个」「允许从个人列表移除所有已结束记录，含退赛和完赛」。|
|技术设计|已确认 v1|2027-01-01 用户原话「确认 TD 技术方案和任务拆分，进入 Coding 阶段，开始开发吧。」覆盖下列 TD v1 和任务清单原摘要。两仓 coding 范围 98669c11c0c9dc7b07385c6006b400a046daada7bb57ae0eadad0d500aa55a19。|
|产品验收|v2 已确认，v1 仅原范围|2027-01-01 用户原话「验收通过，进入 Deploy 阶段，开始部署上线吧。」中「验收通过」覆盖下列两仓 Test v1 的完整 R、H、group 和 scope。|
|生产授权|已确认 Test v2 对应生产计划|2027-01-01 用户原话「新版验收通过，授权后端 715083be、前端 5861ea01 合入并部署上线，按发布方案执行，必要时安全回切。」覆盖 Test v2 的两仓验收、条件快进、发布记录第二轮计划与其中的安全回切。|

仅限下述两个候选，按 [Test v2](test-report.md) 和 [发布记录](release.md) 交付。预检 [后端](evidence/deploy-02/b-before.json) 和 [前端](evidence/deploy-02/f-before.json) 完整范围与原交接一致。

## Test v2 复验范围

### QuantLab · prod/quantlab.wang/backend

- R `d4342ee4e7b3a502b3a30a75e29709b8b8e853774fe874c437379477d8aa126c`，H `715083bed3a89bfcd1b4749dfe269f10043966bf`。
- [验收预检](evidence/test-03/b-review.out) 仅缺本项用户验收。group `b88190dfd4240d21c1d7a41888b5296280844cc19111f4b11f328897f9e538db`，scope `969825fa7c464fe8c6ecbf6826f18cd55e674ee703f01a98bccaa0499f35a66c`。

### QuantLab-FE · prod/quantlab.wang/web

- R `c9283eb2e43114d67487d95575b071c947d0cf3568d548d3052ea3df17090e91`，H `5861ea01db05fdfa9d4bd283f2c9fda5e1c8b608`。
- [验收预检](evidence/test-03/f-review.out) 仅缺本项用户验收。group `a20e9e5e50b23ad80633fa05bf92a107874138b7aa4bc7fd01644f53895f2fec`，scope `968150ea51de57d4226363905ee533421e130ee7ca366b48349d2540f899f89d`。

### 生产授权范围

- [prod/quantlab.wang/backend](evidence/deploy-02/b-prod.json) 尝试 tracking-715083be-0101-02，[检查](evidence/deploy-02/b-prod-scope.json) group `dd26d8c27a5767f2a0f8ba482a577af8e11c265a1341a7de2396f6d8e9d9c4f0`，scope `4b62f9290b2a5e3446035293867fd2e68e7f87f62f3a9d2c54cef8dfee6fb179`。
- [prod/quantlab.wang/web](evidence/deploy-02/f-prod.json) 尝试 web-tracking-5861ea01-0101-02，[检查](evidence/deploy-02/f-prod-scope.json) group `8eea58ee66189b922cd8dfbc38735e7465aa5512bc39ba85bc1621fdae7d3b7d`，scope `087ef29f3bbb51550f110daa65572e7fe5dc9ab3842b8b816ef8b30971792ca6`。

## Test v1 已确认范围

- [原验收报告](evidence/deploy-01/accepted-report.md) SHA-256 `25aea0c03abdb2f662f1a6393ce605ad8b2fcaa5554595241f11d6282fe3f06d`。AC-10 至 AC-19 共 42 场景。仅 manage-forward-tracking-list，dev 分支，manual。原先共同试合的社区功能已独立上线和归档，第一轮清单失效。两仓开发提交仍与评审一致，前端工作树仅有忽略的 node_modules 和 dist 未纳入进度保护，本次均使用独立导出。原阶段记录见下。

2027-01-01，原 Test 交接仅缺本项验收。已核对 [后端](evidence/deploy-01/b-before.json) 与 [前端](evidence/deploy-01/f-before.json) 预检返回范围均与原报告相同。用户另明确要求开始上线，覆盖该验收版本在 quantlab.wang 的联合交付。

### QuantLab · prod/quantlab.wang/backend

- R `a5a253a21bcfb54d2731d4324ae841adef66b38b248993b1b5895aff2694e1d2`，H `e22d0059df461601c1ad4e6ca3a92c6cfda3fb15`。
- [验收预检](evidence/test-02/b-review.out) 仅缺本项用户验收。group `d7c3ca6b5544e8de8fe712a320359c783d431bcacc06de72c3ea000a0b0b8bc1`，scope `5972388c11e303604bd21e773246473cef24678a4b38087cfd30a942f2237c38`。

### QuantLab-FE · prod/quantlab.wang/web

- R `cfe3589195ada3e27c2f31d424a42e2d3f475ae527c6a0b091b241cbbf380318`，H `e5bc4e63e62432dfa48f2a7c9a0fc3b24fe6bceb`。
- [验收预检](evidence/test-02/f-review.out) 仅缺本项用户验收。group `149c5a8e4cd47af6675153926792c16536ababe0fa27057248ee2504dea444d2`，scope `405bb18868090c4641500b2b66e0ef3f5cdb19d9e16bc2f24f2b2b4640c9afb3`。

## 变更与回退历史

2027-01-01 用户对生产手动建赛权限答复「我提供要授权的用户 ID」，进一步指定「1」。仅在新版本获准上线后为该有效账号开通独立赛事管理员权限。[预核对](evidence/test-03/check-admin.log)通过。此决定不构成对新版本的验收或上线批准。

2027-01-01 原 Coding 交接。Coding v1 已完成，两仓 Test 准入通过，无开发阻塞。按 retained-v2 转入独立试合，未视为验收或授权发布。

2027-01-01 建立独立变更。初稿仅拟删除已停止私密记录，按用户选择补充退赛和完赛的个人移除场景，保留公开赛绩。未对初稿登记审批，无下游审批。移除后关闭个人直链和明细的提议随 v1 评审。

2027-01-01 用户补充「按照不同宽度，适配一下这个排列方式吧。还有就是现在的策略大赛实际上是没办法开始的，因为没有赛季。需要优化一下」。用户选择「按月自动开赛，始终提前开放下一期报名，然后管理员后台可以手动创建大赛。」「立即开放报名，留至少 48 小时后于首个交易日开赛，月底或周末收官」「100 万元」。按月赛取月底。保留 [v1 原稿](history-v1/prd.md) 和 [原交接](history-v1/review.md)。没有下游审批，不将边界选择视为完整 PRD 批准。

2027-01-01 用户要求「手机端最好也能展示出两列吧，其他的暂时就这样」。本次仅调整个人跟踪卡片的手机布局，沿用其余范围。[v2 原稿](history-v2/prd.md) 与 [原交接](history-v2/review.md) 已保留，无下游审批。

2027-01-01 用户先提出「做成列表的形式看看呢」，查看 forward-rows 原型后确认「就用列表的形式吧，其他的保持不变，确认 PRD，进入 TD 阶段，完善一下技术方案和任务拆分。」以列表替代 v3 双列卡片，原型中的视图比较按钮不属于正式产品。原型文件 SHA-256 为 ca9a87ca6074ee1d625b2fe5d5c3ce4f462db2c4ac77d4231a65d760c71a2a17。原有名额、删除和大赛范围不变。此前没有下游审批。

## Coding v1 交接 · 2027-01-01

- OpenSpec 严格校验与两个绑定目录的 test 检查均通过。工作树 HEAD 与 reviewed 一致，暂存、未暂存和未跟踪均为零。后端 clean，前端未覆盖项只有忽略的 node_modules/ 和 dist/，可重新生成，未做 protect。无未知源码修改。临时数据库与开发服务器已停止。运行前提、选择性跳过的 79 项及尚未进行的长时负载对照见 coding.md。

- [实施及测试证据](coding.md) 与 [任务](tasks.md)。20 项实施任务均已记录失败断言和回归。与 TD 核对时两个仓库的 dev 均已向前推进，使用远端确认的新基线，保留新增的密码重置后台功能。
- 独立启动器核实两仓实际版本 retained-v2 6aff86d29d63b9fce0ba5d10b5f851d7bd053126。业务基线自带旧版脚本，实际准入、工作树和来源检查使用支持版本保留的启动器及各主仓有效 coding 指引。
- 两仓工作区均为第 1 代，代码已全部提交，主目录的变更文档由规格主仓保管。其他主目录工作不属于本次交付。没有生产授权或已部署版本。

reviewed QuantLab 1 3a38943ed5d4612360c683fb9d0d4b5c5a3c5851 8008e13f8a66207df4a2e37eb21b62bc7cbec16f0ca261dd6295bc0b4e14087e 核对从 d31ecca24af1397c0425de6a2261efa48165fc79 起的唯一提交和 23 个文件，完整差异与独立工作树 git diff --full-index --binary 一致，变更限定模拟盘、排期、接口生成和测试。

reviewed QuantLab-FE 1 35279d8552c447a24ee7ea234f5dcdbbe405e79d 2c3755de46eab577d36d97ec2b07f546cddcbb935f74a4e43f4adfc145d9c2a3 核对从 7259c8c1469c9649bce7efe3b765df0f7748489b 起的唯一提交和 11 个文件，完整差异与独立工作树 git diff --full-index --binary 一致，变更限定模拟盘、赛事管理入口和浏览器用例。

## TD v1 交接 · 2027-01-01

- [技术设计](design.md) SHA-256 `b6519549ca29bedd5f65e17406c5a3f1edc84e3bfa293da66ed4c1aa41c40440`。[实施任务](tasks.md) SHA-256 `6f782c36d3b419c566c5eb835b0875d96a360d39358275c276e53a9adeff4e4b`。以上为本次评审文档摘要，非准入范围标识。
- 主仓严格校验通过。核对 PRD 与两份规格的 10 组 42 个同名场景，设计矩阵与 5 组 20 项任务双向对应 120 条，编号唯一、前置依赖均指向先行任务，没有漏项或无依据的任务。用例均为计划，尚无功能测试结果。
- 走查本地 origin/dev 快照 QuantLab 61fd2330、QuantLab-FE a7b5752c。两仓 effective 为 retained-v2，框架 6aff86d29d63b9fce0ba5d10b5f851d7bd053126，td 来源均为 .agents/skills/devflow-td/SKILL.md，td 准入均通过。未核实目标环境的未来日历覆盖、定时任务开关、管理员授权和性能基线，按设计在后续阶段取证。
- 两仓 workspace status 为 unbound，进度 unknown，无本项绑定的基线、提交或开发检查点。coding 预检均因 no binding 退出 3，未取得 coding scope。主目录其他改动未计入本项。当前仅更新主仓规格和评审资料，未修改应用、开赛或部署。

## v4 证据索引

- [提案](proposal.md)、[PRD v4](prd.md)、[列表规格](specs/strategy-forward-tracking/spec.md)、[大赛规格](specs/strategy-forward-contest/spec.md)。严格校验通过，10 组 42 个场景对应一致。两仓 td 范围 `67285ec33719142c6187344d09c8aa2ff01dab9afab27b227fc7ad850e700835`。仅登记本次需求确认。
- 保留 [v3 交接](history-v3/review.md) 及当时各产物。下列旧版不作为当前实施范围。

## v3 证据索引（历史）

- [提案](history-v3/proposal.md)、[PRD v3](history-v3/prd.md)、[列表规格](history-v3/tracking.md)、[大赛规格](history-v3/contest.md)。AC-16 更新双列边界。10 组 42 个场景核对一致，OpenSpec 严格校验通过，比赛规格与 v2 相同。
- 原型用示例数据。浏览器核对列表内容宽度 264、320 和 360 像素的双列效果，360 像素检查已停止组、删除确认、取消及打开详情。随后微调赛名和日期换行，静态校验通过。未运行应用测试。
- 两仓 retained-v2，沿用原 PRD 指引，均无开发工作树绑定，td 检查均仅缺整体批准。v3 待评审范围 8ef4df70b594948afc8e43970c8d48c24edac1ffca8e50851cff0204d8f5290d。未进入 TD，未修改业务代码或生产数据。

## v2 证据索引（历史）

- [提案](history-v2/proposal.md)、[PRD v2](history-v2/prd.md)、[列表规格](history-v2/tracking.md)、[大赛规格](history-v2/contest.md)。严格校验通过，AC-10 至 AC-19 共 42 个场景编号及名称逐项一致。待确认项见 PRD 评审边界。
- 两仓重新 inspect 均为下述 retained-v2 默认版本，开发工作树未绑定，td 预检均仅缺 v2 需求批准，当前范围为 2b93caf24df39aedbd177fcbe0344ac9b323f67782ce01f793b5bb9fa98033ba。无业务修改、真实测试、生产写入或实际建赛。
- 会话原型使用示例月份及交易日，未对接真实日历、权限和调度。静态检查通过，浏览器预览 360、618、960、1320 像素分别显示 1 至 4 列。手动发布示例赛事后与两期月赛同时可报，选中人工赛确认报名，跟踪名额从 4/10 变为 5/10，个人卡片显示该场次。

## v1 证据索引（历史）

- [提案](history-v1/proposal.md)、[PRD v1](history-v1/prd.md)、[验收规格](history-v1/tracking.md)、[审批索引](history-v1/gates.json)。OpenSpec 严格校验通过，AC-10 至 AC-15 共 22 个场景逐一核对编号、名称和顺序一致。
- 规格主仓 QuantLab 与目标仓 QuantLab-FE 均使用 retained-v2，框架 6aff86d29d63b9fce0ba5d10b5f851d7bd053126，各仓 prd 来源为 .agents/skills/devflow-prd/SKILL.md。两仓 td 预检仅缺需求确认，范围均为 3e74d370ab56eb9dc45b120019cdadab3eb352bac5002b533b32485ca5889fd9。
- 会话原型仅用示例数据，开启与详情为简化演示。静态检查、模拟事件走查含满额拦截通过。浏览器检查卡片和详情，修正确认框被状态回传关闭的问题后，验证停止从 4/10 变为 3/10，移除已退赛记录后仍为 3/10。未接入应用或测试真实接口。
- 两仓 workspace status 均未绑定，本次没有代码提交、开发工作区、测试候选或发布操作。现有未提交内容不属于本项。后续 Coding 前按 FLOW.md 独立核实两仓基线与工作区。
