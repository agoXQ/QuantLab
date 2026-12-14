<!-- devflow:begin -->
# AiNativeDevFlow 研发约定

先阅读项目约束。用 `openspec list` 定位变更，读取对应目录的 review.md、tasks.md 和已有产物。新需求先通过 `openspec new change <id>` 建立变更，复制 review-template.md 到变更目录并命名为 review.md。每次交接更新当前阶段、阻塞原因和下一步。多个候选无法区分时询问用户。

|阶段|计划键|产物|进入下一阶段的条件|
|---|---|---|---|
|PRD|prd|proposal.md、prd.md、specs/|严格校验通过，用户确认需求|
|TD|td|design.md、tasks.md|用户确认技术方案与任务|
|Coding|coding|coding.md、任务勾选和测试代码|所有任务完成且有 TDD 证据|
|Test|test|test-report.md|必要测试通过，用户验收对应版本|
|Deploy|deploy|release.md|生产执行前取得目标版本与环境授权，验证成功后归档|

## 每次进入或恢复阶段

1. 在操作目标 Git 仓库根运行 `python3 scripts/devflow.py inspect --root . --json`。仅按对应 stages 键的 sources 顺序读指引。无配置自动回退。配置错误、扩展冲突或缺依赖时停止并指出来源。不得自动执行指引内的示例命令。跨仓切换时重新解析。
2. 核对 [流程检查说明](FLOW.md)。在主仓运行 `openspec validate <id> --strict`。对目标仓运行 `python3 scripts/devflow.py check --root . --change <id> --action <动作>`，跨仓加 --change-root 指向主仓。TD、Coding、Test 分别用 td、coding、test。发布准备、生产操作、归档逐步用 prepare-release、production、archive。非零退出暂停对应动作。
3. 对照用户原始决定、review.md 和 gates.json 核验证据。只在确认对应决定后写入其实际 scope，禁止把历史决定重新绑定到变更后的范围。阶段交接先复查文件无并发更改，保留历史。每个目标仓均通过才能整体归档。

## 不可覆盖的约束

自定义 Skill 仅替换阶段操作。始终保留表中产物与人工审批。逐任务记录预期行为失败、最小实现和重构回归。环境错误不算失败证据。未测、阻塞、失败均不可作为通过。生产执行前核实目标、制品、备份及回滚，失败停止扩大范围并按授权处置。禁止自动执行未授权操作。

OpenSpec 状态只说明文件是否存在。以真实用户决定为准，记录日期、范围、版本或文档摘要以及决定依据。禁止自行批准、将沉默视为同意或对相同范围重复索要授权。缺少必要决定时汇总问题并暂停相关步骤。

范围改变返回 PRD，架构或契约改变返回 TD，测试失败返回 Coding。保留历史记录，标记受影响的下游审批失效，重新验证改动。未发布或发布失败不得写为已发布。无生产部署的文档变更记录实际交付目标与验证结果即可。

## 恢复已有变更

确定 ID 后再运行 `devflow inspect --change <id> --root . --json`，跨仓加 --change-root。使用支持版本保留的启动器，按 effective、guide、schema 与 stages 选择该需求的实际版本。新需求用项目默认版本。shared-v1 保留旧共享目录规则，工作树流程沿用原绑定。遇到损坏、版本不支持或跨仓关联不明时停止，禁止自行切到新规则。只在用户明确选择时单独预演和执行 migrate，不更改历史审批。不得为升级移动或提前归档活动需求。

## 同仓并行开发

多个活动变更或已有隔离占用时，按 FLOW.md 从 Coding 起使用专属 Git 工作树。先在规格主仓核对 review.md、isolation.json 和目标仓 workspace status。首次创建用已确认的基线及全新仓外路径，不能直接继承当前未提交修改。之后在绑定目录重新 inspect 和 check，--change-root 始终指向规格主仓。测试和构建分别导出同一已复核候选。发布前核实实际基线与执行端互斥或条件更新。逐仓封存后再归档，仅释放本变更的占用。不得自动删除工作区或分支。
<!-- devflow:end -->
