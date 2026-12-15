# 变更交接
- 当前阶段 Deploy 生产验证通过
- 阻塞与下一步：无生产阻塞。封存后按 release.md 同步两仓 dev 并释放本变更绑定。

|决策|状态|日期、范围、版本、用户决定依据|
|---|---|---|
|需求|已确认|2026-12-15 PRD v1 AC-1.1 至 AC-1.4，用户回复「可以，做一个原型图先」，确认 PRD v1，先看原型|
|技术设计|已确认|2026-12-15 用户回复「可以」确认 TD v1、任务 1.1–1.5 与前端基线 d3555ec|
|旧版本验收|历史记录|2026-12-15 QuantLab-FE 53226cb，用户回复「可以，验收通过，把 53226cb 发布到生产环境吧」|
|旧版本生产授权|已暂停|同上，仅限 QuantLab-FE 53226cb 生产环境，执行前核验制品范围|
|新版本验收与生产授权|已确认|2026-12-15 QuantLab-FE 用户回复「是的」确认验收通过，并授权将 55b5bed 发布到生产环境|

## 变更与回退历史
- 2026-12-15 用户提出「我们的个股看板左边加一个股票列表的功能吧，目前不是很好查看多个股票」。列表范围与交互为待审建议。

## 证据索引
- QuantLab 与 QuantLab-FE 均为 v1.0.0 默认 devflow-prd。走查前端 src/pages/StockBoard.tsx 的目录与详情分支。proposal.md、prd.md、specs/stock-sidebar/spec.md 已通过 OpenSpec 严格校验。
- 在同目录建立 gates.json，按 FLOW.md 记录任务、审批依据及逐仓目标。
- 记录各仓库 inspect 选择结果、验收提交与执行环境。更新前重读工作区，冲突时暂停。

## 并行变更（适用时）
- 规格主仓、目标仓、isolation.json 绑定代次、基线、工作区与分支
- 来源复核与换代决定（按 FLOW.md 记录实际依据）
- 测试与构建运行编号、提交、制品摘要、实际目标版本、发布尝试和回执

## 原型预览
- 2026-12-15 desktop-v1.png 展示自选展开与全局导航收起状态，行情仅供示意。前端 td 准入检查已通过，尚未实施。

## 技术评审
- 2026-12-15 用户在桌面原型后回复「可以」，确认原型。技术方案与任务另待确认。
- 两仓 v1.0.0 默认 devflow-td，td 检查通过。design.md、tasks.md 1.1–1.5 已通过严格校验。
- 目标 QuantLab-FE，拟用已发布 d3555ec5f42ee85bd53f4b5adb5207adc88c4a53，依据为 improve-mobile-training-subpane 归档 release.md。现有目录含其他修改，未创建或修改绑定。

## Coding 交接
2026-12-15 QuantLab-FE 第 1 代 codex/add-stock-sidebar-1，工作树 /Users/agoxq/.codex/worktrees/stock-sidebar-1215/QuantLab-FE。两仓默认 devflow-coding，基线 d3555ec。五项证据见 coding.md。
reviewed QuantLab-FE 1 53226cbc853f4df2170da368e00dfd0cc478e071 65e8f417ce151af0c788fae731b6a0be78071867d2d55d955a9b4a472293b7ab 核对候选完整二进制差异与基线至 HEAD 一致，单提交仅看板、样式、股票工具及两份测试，无外来提交和依赖改动。

## Test 交接
2026-12-15 默认 devflow-test，测试运行 1 和构建运行 2 同树通过。见 test-report.md、gates.json 及两张 53226cb 截图。未进行生产操作。

## 暂停生产并返回 Coding
2026-12-15 用户决定「暂停发布，先修复 lint 并重新验收新提交」。53226cb 的验收仅限原范围，生产授权停止，未上传、未切换。新候选需单独验收与授权。修复不改变需求、接口或设计。
reviewed QuantLab-FE 1 55b5bedc8dd2b896109725eaca726e46672a4227 080614eb2454a0d32a4e1d9379885670ed7faa3895f1e4abe005effa5b16fe53 完整差异与 d3555ec 至 HEAD 一致，两笔提交，首笔为已审五个文件，第二笔仅 scripts/chart.browser.mjs 第 144 行移除未使用参数 i，未改规则、断言或运行时代码。

## 新候选复验
2026-12-15 55b5bed 测试 4、构建 5 通过，使用生产市场宽度开关，静态文件与同配置构建 3 一致。见 test-report.md。未发布。

## 发布交接
2026-12-15 生产运行 55b5bed，验证通过，详见 release.md 的生产回执。旧版本 53226cb 未单独发布。
