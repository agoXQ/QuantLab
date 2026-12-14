---
name: devflow-coding
description: 依据已批准的技术设计用 TDD 实现任务或修复缺陷。
---

# 以失败测试驱动实现

先按 AGENTS.md 核对当前仓库的有效计划。仅在本文件被选中时执行以下步骤。先通过 coding 检查，确认工作区改动与基线，保留用户未提交的工作。
读取变更的 review.md 及对应的 OpenSpec instructions，检查已有交付物。

恢复已有需求先用 inspect --change <id> --json 核对 effective 与 sources，跨仓传 --change-root。按返回的 guide 和 schema 读取该需求的原版指引与模板。若版本缺失或绑定不明则停止并报告，禁止自行执行 migrate。

## 执行

并行开发前按 FLOW.md 核对 isolation.json 和 workspace status。首次从已确认基线创建专属工作区，重新 inspect 后在绑定目录 check，指定规格主仓 --change-root。主仓只维护交接证据。实现提交后核对 candidate inspect 的完整差异，记录来源复核再交接。

1. 从 tasks 选最小未完成行为，记录 AC、测试入口和预期断言。
2. Red 先运行新增测试。区分行为不满足与依赖、权限、夹具错误。后者先修复环境再重跑。
3. Green 只实现满足断言的行为。对文件、网络和时钟使用边界适配，规则用真实值对象。
4. 重构重复逻辑后运行受影响回归和静态检查，检查新增依赖方向。禁止削弱断言或跳过失败测试。
5. 把命令、实际结果和证据写入 coding.md 与 gates.json，然后勾选任务。

## 退出与交接

按 [案例与检查表](references/guide.md) 逐条复核。任务全部完成后运行 test 准入检查。契约变化退回 TD，环境阻塞记录复现命令。
更新 review.md 的当前阶段、证据位置、阻塞及下一步。文件存在不代表审批通过。
