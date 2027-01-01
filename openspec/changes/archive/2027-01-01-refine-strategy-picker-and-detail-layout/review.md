# 变更交接
- 当前阶段 Deploy v2 已上线并验证通过
- 阻塞与下一步　无生产阻塞。仅剩本项封存、规格归档和远端核实，随后释放前端绑定。最终状态见 archive-seals.json 与归档提交。

|决策|状态|日期、范围、版本、用户决定依据|
|---|---|---|
|需求|v1 已确认|2027-01-01 PRD v1，AC-02、AC-08、AC-09，用户原文「可以，就按这个方案来，PRD 确认，进入技术设计阶段吧。」|
|需求|v2 已确认|2027-01-01 PRD v2（G1～G4，含 AC-10 八个场景）及公式对比原型，用户原文「可以，就按这个原型来，PRD v2 确认，进入技术设计阶段吧。」|
|技术设计|仅 v1 已确认，扩展范围失效|2027-01-01 TD v1 D1～D4、8 项任务，用户原文「可以，技术方案和任务清单确认，进入 Coding 阶段吧。」|
|技术设计|v2 已确认|2027-01-01 TD v2 与任务清单 v2（D5～D8、4.1～4.7 及原功能回归），用户原文「可以，技术方案和任务清单 v2 确认，进入 Coding 阶段吧。」|
|产品验收|v2 已通过|2027-01-01 整版 a7b5752c，用户原文「可以，前端版本 a7b5752c 产品验收通过，进入 Deploy 阶段吧。」|
|生产授权|已授权|2027-01-01 web-picker-a7b5752c-0101-01，用户原文「可以，授权将本次前端版本 a7b5752c 发布到 quantlab.wang 生产环境，上线验证失败时回切至原版本 19773991。」|

## 变更与回退历史

- 2027-01-01 用户反馈「这个下拉框在点击后会消失」「这个没有和关联回测对齐，建议优化一下在各个尺寸下的展示情况」「整个页面内容有点少，在大尺寸页面下会有较多空白，我们能新增一些内容吗」。为已归档变更新建后续需求。具体新增内容与入口样式均为待评审建议，未沿用原审批。

## 证据索引

- 主仓 QuantLab 和目标 QuantLab-FE 均为 retained-v2，6aff86d，继承 devflow-prd。主仓 origin/dev 5a7f284e，前端 origin/dev 399d53e5。仅查看已交付导出和仓库内容，无新增开发工作树或生产操作。
- [需求](prd.md)、[变更说明](proposal.md)、[卡片](specs/strategy-card-actions/spec.md)、[详情](specs/strategy-detail-review/spec.md)。OpenSpec 严格校验通过，13 个场景名称已核对，含 4 个既有场景。
- 在前端 399d53e5 构建根目录以 node 运行本变更 [evidence/reproduce.mjs](evidence/reproduce.mjs)，参数 --concept。浏览器请求全部本地拦截。[示意](evidence/concept.mjs)只用于截图。非线上用户实际回测记录，不代替产品测试。
- [测量](evidence/measure.txt)每行依次记录模式、视口宽、内容宽高、左栏宽、右栏宽、顶部差、底部差、公式与首列左距、页面横向溢出，单位 CSS px。纵排时顶底差为自然排版距离。评审图在 375、618、1280、1440 视口留存，窄屏为滚至下方的实测视口。

- 2027-01-01 用户已确认上述 PRD v1。按有效 retained-v2 的 devflow-td 指引完成 [技术方案](design.md) 与 [任务清单](tasks.md)，仅涉及 QuantLab-FE，未修改产品、未建立开发绑定、未登记技术审批。
- 2027-01-01 两仓 td 检查均通过，范围 d9e24947a70e78b7e8eac18512a24c132d390b637deb8b42c2acc8a6700f6a0b。OpenSpec 严格校验通过。13 个场景按名称与 AC 核对 PRD、规格、设计和任务，8 项任务均有来源且无循环依赖。缺失和受限数据由 3.1 的 D3 数据检查与 3.4 的 D3、D4 浏览器检查共同覆盖。上述结果限文档，实施与测试待完成。
- TD v1 评审文件 SHA-256，design.md 为 51fd06bc00c293609e51b7c7e139baed585550cd7d283731b963c008d7c9212a，tasks.md 为 b7f45a5d34f45137a9fcd081561bcccb138d24bded25e008c8a3a88f1dae0887。

- 2027-01-01 核对远端 dev 与本地 origin/dev 一致，起点 399d53e5f10e828b2f790f39dfc79b05cc4b0dbd。第 1 代 /Users/agoxq/.devflow/worktrees/ql-picker-0101/QuantLab-FE，codex/refine-strategy-picker-and-detail-layout-1。未继承共享目录变更。独立启动器解析为 retained-v2。

## Coding 交接 · 2027-01-01

- [实现记录](coding.md) 与 [8 项任务](tasks.md) 覆盖 AC-02、AC-08、AC-09。审批范围未变化。已逐项记录 Red、Green 和重构回归，保留初次失败、定位和复验结果。[本地尺寸与请求](coding-evidence/measure.txt) 及 [补充验证](coding-evidence/extra.txt) 均用模拟接口。
- 第 1 代仅新增本地开发提交 b70022eb7274d7968614699e398bc20a835de2c5，未合并、未推送。提交前后完整差异一致。工作树为 persistent，暂存、未暂存、未跟踪均为 0，无单独保护点。忽略项仅有可重建的 dist 和 node_modules，无未知待移交编辑。保留原目录和分支。
- 仅本次开发自测。历史发布授权限于上一变更，不适用于本候选。

reviewed QuantLab-FE 1 b70022eb7274d7968614699e398bc20a835de2c5 e732489fcf450226b659b3d9f974a7333461b11371cbca6e1344c8582b3073b0 对照 399d53e5f10e828b2f790f39dfc79b05cc4b0dbd 复核唯一提交的 8 个产品文件和 3 个测试文件，逐项检查目录交互、布局、收益匹配、走势权限和回归断言，完整二进制差异与 coding-evidence/candidate.json 逐字节一致。

- 2027-01-01 最终独立回归 131/131、单元测试 133/133、构建包交互 17/17、模拟盘 5/5，lint、构建、OpenSpec 严格校验通过。还原清单勾选后 SHA-256 与 TD v1 原稿相同。[独立启动器](coding-evidence/test-gate.json)和[目标仓启动器](coding-evidence/test-gate-launcher.json)均允许进入 Test，未缺项。[工作树](coding-evidence/workspace.json)中的 reviewed 与 HEAD 一致，无保护点，未覆盖项仅为忽略内容。

## 范围变更 · 2027-01-01

- 用户原文「我们还可以做一个不同版本之间的diff，在详情页看看，可以让用户看一下不同版本之间有哪些差异，修改了什么公式」。按项目变更规则从 Coding 交接返回 PRD。新增 G4 / AC-10，修改 [提案](proposal.md)、[PRD](prd.md) 和 [详情规格](specs/strategy-detail-review/spec.md)。[原型](evidence/version-diff.html) 为独立示例，未接入产品。
- v1 对应的审批与任务证据仅作原范围历史，旧 TD 和 Coding 准入对扩展范围失效，原 Test 准入结果不适用于 v2。保留 gates.json、设计、8 项已完成任务、开发提交 b70022eb 和原工作树，无新授权。原提案、PRD 和详情增量规格保存在 evidence/v1，卡片规格未改。未进入新 TD、Coding、Test 或发布。
- 本地 Chromium 已核对原型 375、618、1280 宽度无整页横溢，初始显示 4 项变化，交换方向、改选、显示全部 8 项、收起重开通过。样例省略版表其他操作及回测模块，实际页面应保留。不代表产品权限、复杂公式或正式回归已通过。
- PRD v2 的 OpenSpec 严格校验通过，21 个同名场景逐项核对，包含 AC-10 的 8 个新场景。TD 准入预检仅缺本次需求确认，范围 959af0703bad6cd37d76f6d7589e020b2202dedc291c310baf76ee20874932aa。未沿用原审批。

## PRD v2 确认 · 2027-01-01

- PRD v2（G1～G4，含 AC-10 八个场景）及公式对比原型，用户原文「可以，就按这个原型来，PRD v2 确认，进入技术设计阶段吧。」 范围 959af0703bad6cd37d76f6d7589e020b2202dedc291c310baf76ee20874932aa。已确认的 [PRD v2](prd.md) 保留评审时原文，审批状态以此处与 gates.json 为准。[原型](evidence/version-diff.html) SHA-256 为 9a483de6cce4e8b86a26514f6cd2b664d400c9a43e3e96175a3852c9258ed4d1。

## TD v2 交接 · 2027-01-01

- 依 retained-v2 的 devflow-td 指引完成 [技术方案](design.md) 和 [任务清单](tasks.md)。[v1 设计](evidence/v1/design.md) 与 [v1 任务](evidence/v1/tasks.md) 按原样保留。只改技术文档和交接记录，未写入产品仓、未新建工作树、未启动正式测试或发布。
- 主仓与前端目标仓 TD 准入均通过。核对版本目录顺序、50 条上限、授权脱敏、历史口径与计划字段。OpenSpec 严格校验通过。PRD 与规格 21 个场景逐一对应设计断言，反查 15 项任务均有依据。依赖无环。8 项原任务原文及证据保留，7 项新增任务未勾选。新设计未实施，性能预算待开发实测。
- QuantLab 只维护规格，未绑定开发目录。唯一实施仓为 QuantLab-FE，原第 1 代工作树 HEAD 与 reviewed 均为 b70022eb7274d7968614699e398bc20a835de2c5。暂存、未暂存、未跟踪均为 0。无独立保护点，忽略项仅可重建的 node_modules 和 dist，未发现未知编辑。
- 评审文件 SHA-256，design.md 为 52976281a1007a00e10bea1dfd455b5399dd84540e64e68aabae4ab587331cf1，tasks.md 为 466a3a7d30c7b0c90b0d7482e7cc4c27ba87440cd8660d5dfdc5c2531d491b22。绑定前端工作树的 Coding 准入预检仅缺 coding 决定，范围 df85227e3efbbc1710004b1f4ff53452d56520602a41d4de866c0d71675a0cf2。旧决定未复用。

## Coding v2 交接 · 2027-01-01

- 技术设计和任务清单 v2 的用户决定见上表，范围 df85227e3efbbc1710004b1f4ff53452d56520602a41d4de866c0d71675a0cf2。原 [开发记录](coding.md) 保留，新增 4.1～4.7 的逐项证据，15 项全部完成。单测 139/139，开发服务浏览器回归 141/141，构建包交互 26/26，lint 与构建通过。仅使用本地模拟接口，未进行整版 Test、合入、推送或发布。
- QuantLab-FE 第 1 代 retained-v2 持久目录沿用原提交 b70022eb，新增本地提交 c10044d9aeeca266b3ebf71a53992cda880c4157。暂存、未暂存和未跟踪均为 0，无另存保护点。未覆盖项仅为可重建的 node_modules 和 dist，未发现未知编辑。规格仓无开发绑定。下阶段以复核的两个提交为开发来源，重新核实实际主干与生产基线。

reviewed QuantLab-FE 1 c10044d9aeeca266b3ebf71a53992cda880c4157 4f6a82d2561c4ba1b88a4f3223c9a106cc5b9655eab53c64d7f52352a5e8d3a3 已复核从 399d53e5 起的两个开发提交、15 个文件及本轮 9 个文件的增量。核对公式对齐、交易参数、可见性、界面及回归测试，完整差异与 coding-v2/candidate.json 逐字节一致。

- OpenSpec 严格校验通过，21 个场景与 15 项任务映射一致。复原本次 7 个勾选后任务文件与 TD v2 原稿的 SHA-256 一致。[工作树状态](coding-v2/workspace.json) 显示 HEAD 与 reviewed 一致。[独立启动器](coding-v2/test-gate.json) 和 [目标仓启动器](coding-v2/test-gate-launcher.json) 复核 Test 准入均通过，正式 Test 尚未开始。

## Test v2 · 2027-01-01

- 用户原文「可以，进入 Test 阶段吧。」仅进入测试。按有效 retained-v2 检查 Test 准入通过。[目标](releases/targets.json) 为前端 dev，手动发布。开发树未更改。
- [测试报告](test-report.md) SHA-256 4fa385c44c7eb5fcea89229d64f05838abfd35a7297e3cdad0660ebc0121e0a6。AC-02、08、09、10 共 21 项复验通过。单测 139/139，构建 5/5，构建包交互 26+4 项通过。并行回归 144/145，千股输入 P95 102 ms 超出 100 ms，原阈值独立复测 55.7 ms，完整研究页 33/33，P95 41.5 ms。首次 404 及独立脚本修正均保留记录。
- 原开发来源 c10044d9aeeca266b3ebf71a53992cda880c4157，工作树 HEAD 与 reviewed 一致，忽略项为可重建依赖和构建目录，无另存保护点或未知编辑。生产和远端 dev 三次读回均为 1977399120d4c0d9ac67a53a9546f9cdfd2c8c24。独立试合未冲突，保留全部线上变化。[冻结清单](evidence/test-v2/out-freeze.json) d030ec9cf42afab182202f96df83cb7dfb139ded31cedb1d434888cad6822c70 唯一成员 refine-strategy-picker-and-detail-layout，前端候选 a7b5752cbf8bdbe68dd1aa161491dacf356ace7f，目标 prod/quantlab.wang/web。
- [整版输入](evidence/test-v2/verify.json)和[验收范围检查](evidence/test-v2/prepare-check.json)。退出 3，仅缺产品验收。整版范围 25035afa7533c4db7cca84113dfb21d7b61c6c638ab436329545719cd80d70c6，本项范围 d025beb5427b78330811f71662f3b2d56a2af8a36acf417fbfd443d1c22b726c。未登记验收、未进入 Deploy、未合入或发布。

## Deploy v2 · 2027-01-01

- 用户原文「可以，前端版本 a7b5752c 产品验收通过，进入 Deploy 阶段吧。」验收 [报告](test-report.md) 对应的唯一成员 refine-strategy-picker-and-detail-layout。候选 a7b5752cbf8bdbe68dd1aa161491dacf356ace7f，清单 d030ec9cf42afab182202f96df83cb7dfb139ded31cedb1d434888cad6822c70，目标 prod/quantlab.wang/web。重新读取的[验收范围](evidence/deploy-v2/before-approval.json)和 Test 交接一致，group 25035afa7533c4db7cca84113dfb21d7b61c6c638ab436329545719cd80d70c6，scope d025beb5427b78330811f71662f3b2d56a2af8a36acf417fbfd443d1c22b726c。仅登记本版产品验收，未取得本版生产执行授权。
- 前端采用项目覆盖指引，手动触发。工作树仍为原第 1 代，HEAD 与 reviewed 均为 c10044d9，忽略项为依赖和构建输出，未发现未知源码改动。保留测试、构建、试合目录及并行活动，不直接修改共享工作区。

## 合入完成，待生产授权 · 2027-01-01

- 北京时间 19:20 按 [合入意图](evidence/deploy-v2/out-begin-merge.json) merge-picker-a7b5752c-0101-01，在两个仓库基线未变时将前端 dev 从 19773991 快进至 a7b5752cbf8bdbe68dd1aa161491dacf356ace7f。[推送结果](evidence/deploy-v2/merge.log)与[远端复读](evidence/deploy-v2/merge-recheck.log)一致。首次本地 record 写回失败，已核对公共索引和规格仓中原始意图相同，按同一操作号 recover [补记回执](evidence/deploy-v2/out-merge-receipt.json)。未重复推送。
- [合入后核查](evidence/deploy-v2/post-merge.log) 规格仓仍为 6cb652c9，前端主干为 a7b5752c，验收包回读一致。生产仍为 19773991，链接身份、修订、站点入口与健康均符合预期。[目标记录](evidence/deploy-v2/out-status-merged.json) 为 merged，仅本项待发布。
- [本次执行范围](evidence/deploy-v2/production.json) web-picker-a7b5752c-0101-01，[生产检查](evidence/deploy-v2/production-check.json)退出 3，仅缺本次 production 决定。整版范围 f9094a1e3bc6536dff4a951b535f8f1b8f89c86d404e818340af22443557fae3，本项范围 b231b1e7c2a87c6ede00ff622f753d32d29ecf7f5d3cbe26dac9f0abc5a10a71。未开始生产操作、未上传、未切换、未执行候选线上冒烟或封存。下一步核实本次授权并在锁内重新检查，不重复合入。

## 生产授权 · 2027-01-01

用户原文「可以，授权将本次前端版本 a7b5752c 发布到 quantlab.wang 生产环境，上线验证失败时回切至原版本 19773991。」对应 web-picker-a7b5752c-0101-01，仅限 prod/quantlab.wang/web，候选 a7b5752cbf8bdbe68dd1aa161491dacf356ace7f，回切目标 1977399120d4c0d9ac67a53a9546f9cdfd2c8c24。制品 SHA-256 bba19ec29e4c43e722659b9f389fb7dcd6de4029112ec31866f433dafb87d2ea。[授权前检查](evidence/deploy-v2/prior-authorization.json)与上一轮范围一致，group f9094a1e3bc6536dff4a951b535f8f1b8f89c86d404e818340af22443557fae3，scope b231b1e7c2a87c6ede00ff622f753d32d29ecf7f5d3cbe26dac9f0abc5a10a71。[重新同步与现场复核](evidence/deploy-v2/pre-execution.log)和[目标查询](evidence/deploy-v2/out-authorized-baseline.json)确认仅本项已合入待发布。

## 生产交接 · 2027-01-01

- [发布记录](release.md)与[回执](evidence/deploy-v2/out-record-deploy.json)确认 web-picker-a7b5752c-0101-01 已成功，线上与远端 dev 为 a7b5752cbf8bdbe68dd1aa161491dacf356ace7f。旧版保留，未回切。公开接口实测和线上资源配合模拟账号的交互均通过。前端开发提交 c10044d9、原工作树、验收导出与备份均保留，未合入其他活动变更。
