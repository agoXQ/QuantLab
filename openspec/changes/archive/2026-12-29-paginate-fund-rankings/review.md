# 变更交接
- 当前阶段 Deploy，生产交付与验证成功，无发布阻塞。待逐仓封存、快进同步 dev，规格主仓归档并验证远端后释放本变更占用。

|决策|状态|日期、范围、版本、用户决定依据|
|---|---|---|
|需求|已确认|2026-12-29，PRD v1，AC-1.1 至 AC-1.3。用户原文“确认，四个分类的净流入榜和净流出榜都按这个方案改，继续。”|
|技术设计|已确认|2026-12-29，TD v1，任务 1.1、1.2、2.1、2.2，后端 bfb589d 和前端 ba9bc15。用户原文“确认方案、任务及前后端开发基线，继续编码和测试。”|
|前端基线变更|已确认|2026-12-29，用户原文“确认改用 7e7b1b1 作为前端基线，迁入资金榜并复测”。保留后端、四项任务、范围和契约。本次不发布。|
|产品验收（旧版）|已确认|2026-12-29，用户原文“确认验收后端 a9c7ec0 和前端 8dbd7db，继续准备发布。” 仅限 a9c7ec0 和 8dbd7db 的原测试报告及原构建。|
|基线与构建更新|已确认|2026-12-29，用户原文“确认更新后端基线，保留已上线功能并复测两仓”。以远端 6fc66de 加已交付的四项监控改动为后端起点，前端保留 7e7b1b1 并按线上配置启用市场宽度。|
|产品验收（当前）|已确认|2026-12-29，用户原文“确认验收 d7f5592 和 887c01c，完成发布准备”。仅后端 d7f5592 测试 3、构建 4 与前端 887c01c 测试 7、构建 8。此项仅为验收。|
|生产授权|已确认|2026-12-29，用户原文“确认授权后端 d7f5592 和前端 887c01c 发布到生产环境，复核基线和回切备份后按方案上线，出现异常按方案回滚。” 目标 production 的 quantlab.wang，使用已验收的运行 4、8 原包，含异常回切。|

## 生产交接

- 2026-12-29 20:06:23（北京时间），批次 `fund-ranks-d7f5592-887c01c-01` 成功交付至 quantlab.wang。后端 d7f5592、前端 887c01c 与批准的原包相符。旧站预检日期断言和临时诊断脚本已在切换前纠正。线上 8 榜、旧接口、两种宽度的浏览器与旧标签页均通过，无回切。[回执、备份与清理记录](release.md#执行结果与冒烟验证)可复核。原有 6 个离线任务失败和市场宽度日期滞后保留原状。
- 封存时两仓交付结果已写入 gates.json 和 isolation.json。下一步按[同步计划](release.md#清理和交接)验证远端，保留工作树与分支。归档不修改已验收文档及原始日志。历史文档的相对路径保留当时位置，归档后可查[资金接口说明](../../../../deploy/MARKET_BACKFILL.md#资金流向和热力图)。历史引用的其他在途变更以各自的交付记录为准。

## 变更与回退历史

- 2026-12-29 19:40 两仓同步并核验发布基线。后端检查退出 3，验收提交缺少新归档 6fc66de。前端检查退出 0，但原运行 4 默认构建未开启已上线的市场宽度。停止原包发布，保留审批证据。用户明确确认更新后端基线和两仓复测，原验收不适用于新版本。

- 2026-12-29 测试期间[市场全景日期已交付](../2026-12-29-show-market-overview-date/release.md)。前端从 ba9bc15 前进至 `7e7b1b113ba36906cdb9e75a4e802af7a99b6e4a`，差异仅 MarketCenter.tsx 和 market-overview-date.browser.mjs，未碰资金榜四个文件。用户确认迁移，在新的前端工作树复测，原前端测试结果只对应旧版本，未作产品验收。初代候选两仓运行 1 测试、2 构建均通过。[前端回归](evidence/fe-test.txt)含 11 项资金榜及 7 项市场宽度，[联调](evidence/chain.txt)通过，[原包](evidence/fe-build.txt)摘要 d5913c7384c96d9f4165a81b0ff886b2c43f6ba8176c4bedc83a2d54a4feaa24，仅保留历史。
- 2026-12-29 用户在 `/markets/funds` 标注概念净流入榜的“前 12”，原文“为什么一定要前12，我们可以搞成列表展示吗，下面那个也是”。下方为同分类净流出榜。已核实四类共用同一榜单展示和查询限制。
- 2026-12-29 用户确认 PRD v1 所列四类、双榜独立翻页、每页 10 条及原排序与详情入口。已解决 PRD 待确认事项，原文与范围摘要保留。
- 2026-12-29 需求确认后两仓 TD 检查均通过。建议保留汇总接口并新增单榜查询，初次打开增加两次并行请求，翻页只取一榜。两仓编码检查均返回 3，尚未绑定专属工作树。

## 证据索引
- 2026-12-29 [当前验收报告](test-report.md)，SHA-256 `d93ee23fc784e5fa3c050380b45256b87693b90e1976da67de3abfd326e9bc6c`。[准备记录](release.md)及[最新基线复核](evidence/accepted-preflight.txt)。验收仅绑定当前范围，不含生产授权。
- 2026-12-29 前端运行 5 的 MA20 断言在异步控件加载前失败，已回 Coding 修复一行测试。运行 5、6 保留作排查，重新导出两目录。

reviewed QuantLab-FE 2 887c01c172367b43256f29e4f1cdbd106b032ba6 c95a578410ae52420321f315458b11157d62f8de9d2446ca1a54eae13710c30c 核对 7e7b1b1 之后两个提交的全部差异。原资金榜四文件与 8dbd7db 一致，仅追加一行等待 MA20 控件出现，未改应用代码、依赖或原断言。

- 2026-12-29 两仓当前 Coding 范围 `f5b589abc72182c184cea25cb825be82e979b2090ae2de720a8da6e03a611b70`。前端仍为第 2 代 8dbd7db，复核确认提交、树和完整补丁不变，后续使用新运行和线上配置。

reviewed QuantLab 2 d7f55928af4c3ed70d684aaea8fdfe00de1f5730 e398fdbc4d82e79996b7091c2019888c96093f312bc4d6ec77145236968c666f 已核对从 9b496c3 起只有本次一个提交。九个文件的全部差异与初代逐字节相同，range-diff 只新增来源信息，和 a9c7ec0 除 OpenSpec 归档外无差异。

- 2026-12-29 原版[验收报告](test-report-accepted-1.md)、[原门禁](evidence/gates-accepted-1.json)、[原设计](evidence/design-accepted-1.md)保留。本次仅更新部署基线和恢复现有生产开关。后端第二代绑定 `/Users/agoxq/.codex/worktrees/ql-funds-prod-1229/QuantLab`，基线 `9b496c389adbfc652bd3bed47db53b5ca7a160d4`，基线辅助检出 `/Users/agoxq/.codex/worktrees/ql-funds-prod-base-1229/QuantLab`。四项监控补丁与已交付版一致，后端第一代及前端两代均保留。
- 2026-12-29 [原验收测试报告](test-report-accepted-1.md)，SHA-256 `db26703270e65e01d9b76ca1b8f12c092017ebde3f66cc73d782df930e2fea82`。后端测试与构建运行 1、2，前端运行 3、4。两仓记录对应的提交、依赖和制品摘要，未填生产实测基线、环境或发布结果。
- 前端独立运行 38 项浏览器测试及 4 项构建后检查，联调、全景日期和解包复验均通过。预览为模拟数据。[流入](evidence/candidate-656.png) · [流出](evidence/candidate-outflow.png) · [桌面](evidence/candidate-1280.png)。
- 2026-12-29 前端第 2 代工作树 `/Users/agoxq/.codex/worktrees/ql-funds-date-1229/QuantLab-FE`，分支 `codex/paginate-fund-rankings-2`，已关联本会话。仅在设计中追加获准的基线更新，原审批与初代测试仅作历史。两仓新编码范围 `42072afedc3c99fe8f2b4526ecc08962b999f4cd17490c20e7b769162601d864`，Coding 检查通过，retained-v1 v1.0.0 aec43e9。无架构、任务或契约变动。

reviewed QuantLab-FE 2 8dbd7db79e39ff2c4f3a21f9bd9d73b55c4e9cd9 b4494c19a6f5c5ddb425e867311ac822b66de334b286d8fd65132963a246589d 已比对全部差异与原已复核的四文件补丁逐字节相同，唯一提交基于已交付的 7e7b1b1。对比 cc7a123 仅增加已交付的市场全景日期及其测试，依赖和其他文件不变。

- 2026-12-29 [实现及测试驱动开发证据](coding.md)。两仓独立工作树均干净，各一个本地提交，未引入未交付分支。

reviewed QuantLab 1 a9c7ec0f783a5c6ac0acb7210a06bff1e0fda05e e398fdbc4d82e79996b7091c2019888c96093f312bc4d6ec77145236968c666f 已逐文件核对 bfb589d 后唯一提交的完整差异，限行情分页、网关、协议生成及测试，核对旧方法保留与临时库联调。
reviewed QuantLab-FE 1 cc7a123bb5c0f3e9d5462618d149182d012ce25b b4494c19a6f5c5ddb425e867311ac822b66de334b286d8fd65132963a246589d 已逐文件核对 ba9bc15 后唯一提交的完整差异，仅资金接口类型、双榜组件、局部样式及浏览器用例，依赖锁未变。

- [变更说明](proposal.md)、[需求](prd.md)、[验收规格](specs/fund-ranking-pagination/spec.md)、[审批记录](gates.json)。
- QuantLab 和 QuantLab-FE 的 inspect 均选择 retained-v1 `84e82c2120f2ff780565cee6c68ed9d0c5e96bc2`，使用默认 devflow-prd、FLOW.md 和 devflow schema。
- `openspec validate paginate-fund-rankings --strict` 通过。两仓 `check --action td` 均返回 3，仅缺需求确认，待审范围 `19fa76a4ef6779e59bd2093cac5861b1617fcb3c36871fb35e75942eb3439cb8`。
- 两仓 TD 使用默认 devflow-td，需求确认与上行原范围相符。[设计](design.md)与[任务](tasks.md)已通过 OpenSpec 严格校验，10 个场景与 4 项任务双向对应。两文档用零字节分隔后 SHA-256 为 `45cc9e4020edd584b9fd3ecbd6f3002cc03dbf96a8cf1bc78bec2545d2d2a5b7`，只标识待审文件。正式编码范围由绑定后检查给出。
- 本机 Homebrew protoc 33.2 缺少 abseil 动态库。已确认独立环境 `/private/tmp/ql-del-proto/bin/python -m grpc_tools.protoc --version` 可返回 libprotoc 31.1，Go 插件为 v1.36.11 和 v1.6.2。编码时从绑定树生成并核查差异，保留原 ChartContext。未修改系统工具。

## 并行变更
- 2026-12-29 两仓已按下列基线创建第 1 代工作树，位于 `/Users/agoxq/.codex/worktrees/ql-funds-1229/{QuantLab,QuantLab-FE}`，分支均为 `codex/paginate-fund-rankings-1`，已关联本会话。绑定树 inspect 均为 retained-v1 v1.0.0 aec43e9，AGENTS.md、FLOW.md 和默认编码指引与主目录一致。审批范围 `430816df9ba3d355e643ef86939c72a5eecc94b0ab492d21bec9f563c165e9a0`，文档复核摘要保持不变。
- 规格主仓 QuantLab。两仓都有并行任务和其他未提交修改，本变更无 isolation.json，两仓 workspace status 均报告无绑定。保留其他工作树与分支。
- 参考既有基线记录（add-admin-sql-console），本地核对 QuantLab `bfb589ddb37e7ed9ae2f6795723a691185ea3dfc` 为 498467d 加四个已交付监控提交，QuantLab-FE `ba9bc15c476dbfdb407444ce79a18b2550cd921e` 为 0db737b 加已交付监控提交。两者只作为建议开发起点，不视为现时生产实测。未纳入在途市场全景日期或控制台候选。
