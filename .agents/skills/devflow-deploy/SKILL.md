---
name: devflow-deploy
description: 为已验收的版本准备发布、执行授权部署并验证归档。
---

# 受控发布与失败处置

先按 AGENTS.md 核对当前仓库的有效计划。仅在本文件被选中时执行以下步骤。核对 prepare-release、目标仓库和用户验收依据。只读取已选计划，禁止推测环境。
读取变更的 review.md 及对应的 OpenSpec instructions，检查已有交付物。

恢复已有需求先用 inspect --change <id> --json 核对 effective 与 sources，跨仓传 --change-root。按返回的 guide 和 schema 读取该需求的原版指引与模板。若版本缺失或绑定不明则停止并报告，禁止自行执行 migrate。

## 执行

并行发布按 FLOW.md 核对 isolation.json、制品实物和实际基线。准备及执行均传 --observed-base，执行端须保证互斥或条件更新。回执按尝试追加，失败先核实恢复结果。完成全部交接记录后逐仓 archive --seal，确认 allSealed 后在规格主仓归档，逐仓 workspace release。保留工作区和分支。

1. 核对提交、制品摘要、环境、依赖、配置来源与健康基线。缺命令或目标时仅列出缺口。
2. 写 release.md，列出备份、迁移顺序、停止条件、回滚步骤及验证办法。不可逆操作单独确认。
3. 生产执行前逐仓运行 production 检查，核实真实授权、制品及计划未变。只执行已授权的项目命令。
4. 检查健康、关键路径、日志与指标。失败停止扩大发布，在授权内回滚并复验，保留失败证据。
5. 记录实际结果。各目标 archive 检查通过后复核增量规格，执行 openspec archive <id> 并检查正式规格。

## 退出与交接

按 [案例与检查表](references/guide.md) 逐条复核。发布失败、缺授权或未验证时不归档。纯文档交付需记录实际交付位置、无需部署的原因及验证。
更新 review.md 的当前阶段、证据位置、阻塞及下一步。文件存在不代表审批通过。
