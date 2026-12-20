# 变更交接
- 当前阶段 Deploy 生产验证成功
- 阻塞与下一步　生产完成，按 FLOW 封存后同步两仓 dev，逐笔对账权限阻塞。

|决策|状态|日期、范围、版本、用户决定依据|
|---|---|---|
|需求|已确认|2026-12-20 验收该版本，建立单独的集成发布变更，保留双 Worker|
|技术设计|确认通过|2026-12-20 本次集成发布的技术方案和任务清单确认通过，保留双 Worker，继续执行构建、生产备份、数据库迁移、部署及上线验证。#54、#61 逐笔对账继续标记权限阻塞。|
|产品验收|原组合已验收|后端 7b60ec0e2ae953e4ab64b11446831445f4ad9817、前端 e876e07fe9d45f3c9a91fcc7c74ca3d823766962|
|生产授权|已确认并执行|部署全部七项回测变更及双 Worker，先整合并行改动并复测|

## 变更与回退历史

## 证据索引
- 在同目录建立 gates.json，按 FLOW.md 记录任务、审批依据及逐仓目标。
- 记录各仓库 inspect 选择结果、验收提交与执行环境。更新前重读工作区，冲突时暂停。

## 并行变更（适用时）
- 规格主仓、目标仓、isolation.json 绑定代次、基线、工作区与分支
- 来源复核与换代决定（按 FLOW.md 记录实际依据）
- 测试与构建运行编号、提交、制品摘要、实际目标版本、发布尝试和回执

2026-12-20 两仓 inspect 均选用 84e82c2、devflow。历史版本和分项验收不重绑。

用户决定与对应版本　验收该版本，建立单独的集成发布变更，保留双 Worker。后端 7b60ec0e2ae953e4ab64b11446831445f4ad9817、前端 e876e07fe9d45f3c9a91fcc7c74ca3d823766962

两仓 workspace 已建立第 1 代 codex/release-integrated-replay-1，基线 96c22e5 / 9b3528a。两仓 coding 检查均仅缺本次设计与任务确认，范围 395b74702826b4be1e2eb1f5f599acec3acc9d53cd7200c48f57896aa8ff03d8。

reviewed QuantLab 1 7b60ec0e2ae953e4ab64b11446831445f4ad9817 b09173bb59c9bc42c67e880bf22c895505d3eb1271d6c27bb9efb00271d9a06b RC6 approved original commit and tree; checked source diff and parallel forward settlement

reviewed QuantLab-FE 1 e876e07fe9d45f3c9a91fcc7c74ca3d823766962 5d3e84bbe5524d41d58823e8dc2426bed7f4a293e332b47c430e38b6be333a44 RC6 approved original commit and tree; checked source diff and parallel forward settlement

2026-12-20 22:48 生产验收回执 replay-7b60ec0-e876e07-01，见 release.md。#54、#61 逐笔权限未变。
