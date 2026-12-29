# 变更交接
- 当前阶段 Deploy 准备，需在新基线重放并复验
- 已确认方案、任务和基线。候选后端 8c7ac1a 和前端 0a6b344 通过独立测试与构建。原候选已验收，后端发现生产基线差异。未授权上线。

|决策|状态|日期、范围、版本、用户决定依据|
|---|---|---|
|需求|已确认|2026-12-29 用户“那就把整个行情中心所有看板的日期都统一改了吧，默认显示各自最新的交易日”。PRD v1，AC-2.1 至 AC-2.3|
|技术设计|已确认|2026-12-29 TD v1、任务 1.1、2.1、后端 6fc66de 与前端 7e7b1b1。用户“确认方案、两项任务及基线，继续编码与测试”|
|原产品验收|已确认|2026-12-29 用户“这 8 个看板的日期修改验收通过，继续准备上线吧。”限 8c7ac1a 与 0a6b344 原验收报告。|
|部署基线更新|已确认|2026-12-29 用户“确认更新后端基线并复测，继续准备上线”。后端 9b496c3，仅迁入日期提交，补测共用逻辑并生成 Linux amd64 包。前端保留 0a6b344，不上线。|
|生产授权|待确认||

## 变更与回退历史

2026-12-29 在已归档的 show-market-overview-date 之外新增全看板变更。上次批准与发布仅覆盖市场全景。

2026-12-29 用户“确认这 8 个看板和日期规则，继续技术设计”。已严格校验，需求范围 ae40dbe29e8dafcb1e3927aa3c30136ba40d4b2b1296b84c78f799cb378a9a58，场景 6 项一致。

## 证据索引

需求见 proposal.md、prd.md 及 specs/market-dashboard-dates/spec.md。两仓 inspect 选用 84e82c2 retained-v1，prd 使用默认指引。审批与测试记录见 gates.json。

设计与任务见 design.md、tasks.md。两仓 TD 使用 devflow-td，6 个场景均有对应验证。两仓已绑定第一代工作树。

## 并行变更

规格主仓 QuantLab。远程 dev 核对为 QuantLab 6fc66de、QuantLab-FE 7e7b1b1。注意资金分页、个股改版与社区变更并行，工作区 /Users/agoxq/.codex/worktrees/ql-dates-1229/{QuantLab,QuantLab-FE}，均为 codex/unify-market-dashboard-dates-1。

两仓绑定工作树 inspect 返回 v1.0.0 aec43e9，默认 devflow-coding。原主工作树 84e82c2。需求与设计审批摘要在绑定目录复核相同。[开发与测试驱动证据](coding.md)。

reviewed QuantLab 1 8c7ac1aeb763eba97e35b36744eeabbd32b5de4b 29b56642c341b83f6df293438de7b6b54f42bcf96f99bf9f204c6b587cc68726 已核对 6fc66de 后唯一提交的全部差异，仅修改三个默认选日 SQL 与新增数据库测试，显式值优先。

reviewed QuantLab-FE 1 0a6b3445eca86abdda095b40e28c0bb430159b60 6215d442a561a834bb85b60a86369661207131d3e2249f64ff2a5ba402cb19f6 已核对 7e7b1b1 后唯一提交，限定在两份看板源码与日期脚本。使用当前结果渲染，无新日期状态、额外请求或依赖。

2026-12-29 两个工作树的 test 准入均通过，使用默认 devflow-test，第一代运行 1 测试和运行 2 构建。验证 6 个需求场景、数据库数据交叉核对及三档视口。见 [测试报告](test-report.md)、evidence 与 gates.json。仅本地测试，无生产尝试。

2026-12-29 发布准备。原后端 prepare-release 对实测合成基线返回 unknown or changed baseline，前端检查给出原验收摘要。首代审批据原门禁 digest、version 和报告计算留档，未用错误基线开启门禁。原候选、任务和验证材料保存在 accepted-v1/。批次更新后须复核验收范围。
