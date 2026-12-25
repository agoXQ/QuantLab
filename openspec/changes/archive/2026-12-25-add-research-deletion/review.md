# 变更交接
- 当前阶段 Deploy
- 阻塞与下一步　生产已验证，封存后核验两仓 dev 并归档。

|决策|状态|日期、范围、版本、用户决定依据|
|---|---|---|
|需求|已确认|2026-12-25 用户回复“可以”，确认首版单条删除 PRD v1 AC-1 至 AC-4，scope 见 gates.json|
|技术设计|已确认|2026-12-25 用户回复“可以，按这个方案开始开发吧”，确认 TD v1、七项任务及两仓 origin/dev 基线|
|产品验收|两代已确认|2026-12-25 分代原话及范围见下文和 gates.json|
|生产授权|两代已授权|2026-12-25 第一代因基线变化停止，第二代复验后已执行|

## 变更与回退历史

2026-12-25 用户反馈“我的策略、回测目前没有删除入口，感觉可以优化一下”。已整理单条删除方案，具体规则待确认。

## 证据索引
- proposal.md、prd.md、specs/research-list-deletion/spec.md、gates.json
- QuantLab（规格主仓）和 QuantLab-FE 均为 retained-v1，PRD 使用默认 devflow-prd，流程提交 84e82c2。
- 2026-12-25 两仓 TD 准入通过，均采用默认 devflow-td。技术评审材料见 design.md、tasks.md。
- 两仓 workspace status 均无绑定，Coding 未准入。建议以本地 origin/dev 后端 1112ebf、前端 5df1e93 为候选基线，待确认，未创建工作树。
reviewed QuantLab 1 c7249f5830aebcaf8bc6220f72a527a9b0f297a0 d64446c5e45711f9005c8ada9fb775b839177a0f41bfdfe41adb7d81026b044a 复核 1112ebf 起单提交 59 文件，限三服务、网关、引用协调、协议及测试，生成文件对应本次 proto
reviewed QuantLab-FE 1 b1ed809cf941906310424ef525bfd62efd2c6153 4d7382a43d5a79722d3d6a21aeb761611ad6fcdb27767611375c7058bc0877f1 复核 5df1e93 起单提交 5 文件，限两页、菜单、API 及浏览器测试

2026-12-25 两仓第一代隔离绑定及候选已复核。编码与测试均使用绑定仓 v1.0.0 默认指引。见 coding.md、test-report.md、gates.json、isolation.json。无合并、推送或发布。

## 2026-12-25 联合发布准备
用户原话“可以，验收通过，前后端一起合并上线吧”。验收和合并上线授权指向第一代 c7249f5、b1ed809，原始报告和门禁已保存在 history/generation-1。两仓 dev 前进，prepare-release 拒绝旧基线，原始决定保留，不绑定新提交。
保留已上线的模拟盘发布保障，按最新 dev 分别换代并仅移植已验收的删除功能。后端 a081fc0、前端 6342eac，保留第一代工作树。重新核对候选、测试、构建、验收和生产授权。
reviewed QuantLab 2 03f25c85ffd33a7066a6a3c0218e480adb412116 d64446c5e45711f9005c8ada9fb775b839177a0f41bfdfe41adb7d81026b044a range-diff 仅增加来源行，59 文件全量补丁与已审第一代逐字节相同。
reviewed QuantLab-FE 2 688a6b4da061f02cd81ba9c343ac28a6b2d6c032 4d7382a43d5a79722d3d6a21aeb761611ad6fcdb27767611375c7058bc0877f1 range-diff 仅增加来源行，5 文件全量补丁相同，保留 6342eac。
2026-12-25 用户对第二代 03f25c8、688a6b4 回复“同意，复验通过后直接联合上线并合入 dev”。仅限本次联合发布、增量迁移、备份、重启四服务、网页切换及异常回退。以两仓复验通过为条件。

第二代产品验收及生产授权条件已满足，详见 test-report.md。第一代决定保留。

2026-12-25 23:46:12 CST 两仓第二代已部署且冒烟通过。见 release.md、isolation.json 和 gates.json。归档前按计划逐仓发布至 dev，保留工作区。
