---
name: devflow-prd
description: 制定 PRD，澄清新需求、目标与验收标准，适用于需求探索和范围变更。
---

# 从需求到可验收行为

先按 AGENTS.md 核对当前仓库的有效计划。仅在本文件被选中时执行以下步骤。读取用户原话、已有规格与相关实现，区分已确认事实和待验证假设。
读取变更的 review.md 及对应的 OpenSpec instructions，检查已有交付物。

恢复已有需求先用 inspect --change <id> --json 核对 effective 与 sources，跨仓传 --change-root。按返回的 guide 和 schema 读取该需求的原版指引与模板。若版本缺失或绑定不明则停止并报告，禁止自行执行 migrate。

## 执行

1. 沿现有入口复现最接近的使用过程。列出已有能力、缺口和受影响角色。
2. 对有争议的边界，比较复用、扩展和新增方案的影响。只询问影响范围的未决事项。
3. 在 proposal 中列出能力名与影响范围。prd 用 AC 编号描述主流程、拒绝条件、异常恢复和可测指标。
4. 按能力写 specs/<capability>/spec.md。新增用 ADDED，修改用 MODIFIED 并保留完整要求，移除说明原因和迁移。每条要求使用 SHALL，附 WHEN 与 THEN。

## 退出与交接

按 [案例与检查表](references/guide.md) 逐条复核。严格校验变更并提交范围、非目标与 AC 供评审。未确认不进入 TD。
更新 review.md 的当前阶段、证据位置、阻塞及下一步。文件存在不代表审批通过。
