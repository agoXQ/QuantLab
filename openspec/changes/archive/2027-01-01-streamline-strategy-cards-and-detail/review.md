# 变更交接
- 当前阶段 Deploy，QuantLab-FE 第 1 代已于 2027-01-01 16:27 CST 发布成功。
- 阻塞与下一步　无生产阻塞。执行封存、归档，单独同步本次规格并核验远端后释放绑定。仅续办未完成的归档步骤，禁止重复发布。

|决策|状态|日期、范围、版本、用户决定依据|
|---|---|---|
|需求|已确认|2027-01-01 AC-01～07 PRD v1 用户原文「对，第一条就是移除训练统计和关联训练记录，保留训练入口。PRD 确认，进入技术设计阶段吧。做一个原型图先」范围见 gates.json 的 td 记录。|
|技术设计|已确认|2027-01-01 TD v1.1 用户原文「可以，就按这个原型来，技术方案和任务清单确认，进入 Coding 阶段吧。」 含新版原型、D1～D7、任务 1.1～3.4。|
|产品验收|已通过|2027-01-01 用户原文「可以，本次产品验收通过，进入 Deploy 阶段吧。」唯一成员 streamline-strategy-cards-and-detail，R 05fa49f3f81288b3cad0b2b28768f7c325e39ec4d96f028a6e2e1696be35cf15，H 399d53e5f10e828b2f790f39dfc79b05cc4b0dbd，见 test-report.md|
|生产授权|已授权|2027-01-01 用户原文「可以，授权将本次前端版本 399d53e5 发布到 quantlab.wang 生产环境，上线验证失败时回切至原版本。」本批 web-strategy-399d53e5-0101-01，H 399d53e5f10e828b2f790f39dfc79b05cc4b0dbd，制品 e21a6065ae2deae489b03c39c014d18daea6bd29b90eea2ba5823921ad557353，失败回切至 da55eb1bf177328e5d425777e4694ff3604eac66。|

## 变更与回退历史

- 2027-01-01 用户原文「可以，进入 Test 阶段吧。」仅确认进入 Test。产品验收、合入、生产授权均未登记。

- 2027-01-01 完成 10 项 Coding 任务。仅修改独立前端分支，保留共享工作区。历史版本回测创建页和详情共用版本核验。未改后端、数据、发布规则或生产环境。产品验收与生产授权保持待确认。

- 2027-01-01 在 QuantLab-FE 核实 origin/dev 与远端 dev 均为 da55eb1bf177328e5d425777e4694ff3604eac66。另案策略版本和回测列表未改动该基线的对应文件。工作树 /Users/agoxq/.devflow/worktrees/ql-strategy-cards-0101/QuantLab-FE，分支 codex/streamline-strategy-cards-and-detail-1，未继承共享目录修改。独立启动器按主工作树 retained-v2 执行。

- 2027-01-01 用户反馈「详情页的公式预览改成和编辑一样的风格吧」，版本对比的查看入口位置不便，页面过于分散。保留 TD v1 于 history/td-v1，v1.1 以编号标签切换单个预览面板，版本表前置并直接选行，回测计数并入记录标题。复用摘要指标的展示方案供评审。未改 PRD 和已确认范围，未登记技术审批。

- 2027-01-01 用户确认训练统计和关联训练记录从详情移除，保留训练入口，批准 PRD v1。两仓 td 复查均通过，沿用 retained-v2 和默认 devflow-td。先完成可点击原型及三张截图，随后完成 design.md、tasks.md。

- 2027-01-01 新建单策略卡片与详情变更。列表「详情」描边、快速切版和分享见 AC-01～04，分类预览见 AC-05，信号跟踪网页下线见 AC-06。「关联训练 0」的“这个也是”暂按移除详情训练统计和记录处理，见 AC-07。未沿用 improve-strategy-versioning 的审批，未修改业务代码。

## 证据索引
- 2027-01-01 [Test 报告](test-report.md) 与 [复验命令](evidence/test-v1/commands.md)。独立导出，脚本 130/130、浏览器 122/122、构建包策略复测 24/24、独立权限及跳转检查 6/6。静态检查、构建、模拟盘、SQL 控制台和跨宽度回归通过。业务接口采用模拟响应。生产目录和主干只读复测无漂移。
- 2027-01-01 OpenSpec 严格校验通过。独立启动器和目标仓有效版本脚本在绑定目录执行 check --action test，均返回 allowed=true、missing=[]。workspace status 中 reviewed 与 HEAD 均为 147a4f5。仅完成准入检查。
- 2027-01-01 见 coding.md、coding-evidence/ 与 gates.json.tasks。首次 10 个行为断言失败。最终 130 项单元测试、122 项浏览器用例、5 项构建产物模拟盘检查、Chrome 跨页面回归和静态检查通过。均采用开发工作树和模拟数据，后续整版交付需独立验证。
- TD v1.1 见 design.md D3、D5、D7，tasks.md 1.3、3.2、3.4，prototype/detail.html 和 rules.png、desktop.png、mobile.png、detail.png。离线 Chromium 在 320、375、551、618、760、1000、1280 像素宽度下核对版本选择、七类预览、缺失类别回退、记录筛选及分享切回。618×665 同一三版本示例，详情文档高度由 1682px 降至 864px，选股代码区底部约 598px。以上仅为原型实测。
- TD v1 共 10 项任务，7 项要求的 21 个命名场景在设计和任务中均可定位，OpenSpec 严格校验通过。两仓 coding 预检查均返回 no binding，未创建工作树、未登记编码审批。
- prototype/index.html、brand.jpg（来自 QuantLab-FE 的 public/QuantLab_logo.jpg）、overview.png、share.png、detail.png。离线 Playwright 在 375、618、1280 宽度下核对切版和指标、分享切回、私有确认、规则数量及页面宽度。仅验证原型，无真实写入，不代替产品测试。
- 2027-01-01 复核原始 PRD、规格和两仓 td 范围一致。AC-07 按原提案确认，保留原文及摘要，未重新绑定范围。
- proposal.md、prd.md、specs/strategy-card-actions/spec.md、specs/strategy-detail-review/spec.md。7 项要求、21 个场景与 PRD 名称核对一致。OpenSpec 严格校验通过。
- 规格主仓 QuantLab，目标 QuantLab-FE。两仓 inspect 均选 retained-v2、6aff86d、默认 devflow-prd、FLOW.md 和 openspec/schemas/devflow。均未绑定工作树。
- PRD 初次提交时两仓 check --action td 均仅缺 td，范围为 `9a212c02c9514e3cb6b7b516d072f35e0683bdde0611ade5b09a948ec04d21dd`。当时 gates.json 为空审批，无技术设计、测试、合入或发布操作。

## 并行变更（适用时）

reviewed QuantLab-FE 1 147a4f5fd56e66cc850c80089adde965b3b88dc5 672a77b8eb8c3f7b1b3d34a7e802f1678e5e5e9d912ae4c715585e55d825befa 2027-01-01 核对 da55eb1 至 147a4f5 的唯一提交、31 个文件及完整差异，git diff --full-index --binary 摘要与 candidate inspect 一致。仅含策略卡片与详情、入口联动、选股跟踪撤下、共用展示与对应测试。未混入其他需求或构建缓存。

- 开发源已提交于 codex/streamline-strategy-cards-and-detail-1。绑定目录为持久工作树，暂存、未暂存、未跟踪均为零。未启用额外进度保护。被忽略内容仅 node_modules 和 dist，可重新生成。此前的基线预查记录如下。

- 当前两仓有其他活动变更。本次仅查阅本地 origin/dev 快照和既有变更记录。进入开发前核实主干和历史版管理实际交付状态，按流程独立绑定，不继承共享目录修改。

## 整版交付（retained-v2 生产交付时按目标填写）
- 2027-01-01 Test 试合与验证完成。目标 QuantLab-FE，refs/heads/dev，prod/quantlab.wang/web，手动。唯一成员 streamline-strategy-cards-and-detail，无跨项依赖。P=M=da55eb1bf177328e5d425777e4694ff3604eac66。生产修订 sql-0b46dae-da55eb1-05。
- R 05fa49f3f81288b3cad0b2b28768f7c325e39ec4d96f028a6e2e1696be35cf15，H 399d53e5f10e828b2f790f39dfc79b05cc4b0dbd。源提交与工作树 reviewed 一致，无暂存、未暂存或未跟踪改动。保留试合、构建和测试目录。后两者含安装依赖、产物或引用，tsconfig.tsbuildinfo 经 tsc 更新，workspace status 未标为可清理。比较两份导出排除依赖和 dist 后一致。未清理、封存或释放。
- [验收检查](evidence/test-v1/acceptance-check.json) 使用 [验证输入](evidence/test-v1/verify.json)，仅缺本项产品验收。待确认的 group f21c15b593e19d70a6004fa7ff6d1f3ed193cffc4bb7a3107ca60dd0dc9ca040，scope d13200457d3b8a8025471caf92ccbdcd4745fb211f6e2942556aeab71b9b62cb。未登记验收或生产授权。

- 2027-01-01 已按上述整版 group、scope 登记本次产品验收。此前待验收记录为 Test 交接快照。仅针对该版，授权不含生产执行。

- 2027-01-01 Deploy [发布记录](release.md)。merge-strategy-399d53e5-0101-01 已登记 merged，远端为 399d53e5f10e828b2f790f39dfc79b05cc4b0dbd。web-strategy-399d53e5-0101-01 的[生产预检](evidence/deploy-v1/production-check.json)仅缺 production 决定。待授权 group b989035a295015288dc8792a7b03eb1d4ac71628f86593e3448f8140e174f255，scope b4c08108bd80beda070abb7b5a6d252901fb73d0f182dfab47074bb64d8cd69e。当前未执行生产 begin，未上传、切换或归档。

- 2027-01-01 已登记上述生产授权，仅适用于本批前端、prod/quantlab.wang/web 和指定原版本回切。

- 2027-01-01 [本次回执](evidence/deploy-v1/record-deploy-result.json)为 success。前端 dev 与生产版本均为 399d53e5f10e828b2f790f39dfc79b05cc4b0dbd。旧版保留，未触发回切。生产检查、脚本、清理核实与归档计划见 [release.md](release.md)。
