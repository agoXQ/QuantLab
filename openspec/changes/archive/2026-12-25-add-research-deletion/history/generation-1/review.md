# 变更交接
- 当前阶段 Test
- 阻塞与下一步　两仓独立测试和构建通过，等待用户验收 QuantLab c7249f5 及 QuantLab-FE b1ed809。未授权生产。

|决策|状态|日期、范围、版本、用户决定依据|
|---|---|---|
|需求|已确认|2026-12-25 用户回复“可以”，确认首版单条删除 PRD v1 AC-1 至 AC-4，scope 见 gates.json|
|技术设计|已确认|2026-12-25 用户回复“可以，按这个方案开始开发吧”，确认 TD v1、七项任务及两仓 origin/dev 基线|
|产品验收|待确认||
|生产授权|待确认||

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
