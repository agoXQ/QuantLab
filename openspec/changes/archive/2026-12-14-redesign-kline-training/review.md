# 变更交接
- 当前阶段 Deploy 已上线，验证通过
- 无阻塞。下一步封存归档，保留工作树和分支。

|决策|状态|日期、范围、版本、用户决定依据|
|---|---|---|
|需求|已确认|2026-12-14 用户要求“那就按这版原型正式改造一下K线训练页面吧”，限最终原型对应的页面改造，见 prd.md 与 gates.json。|
|技术设计|已确认|2026-12-14 用户回复“确认”，同意 TD v1、六项任务、前端基线和保留下一局。|
|第一代产品验收|通过|2026-12-14 用户回复“验收通过”，限 QuantLab-FE 271009b，测试运行 1、构建运行 2。|
|第二代验收与生产授权|已确认|2026-12-14 见下方第二代验收与生产授权。|

## 变更与回退历史

## 证据索引
- 在同目录建立 gates.json，按 FLOW.md 记录任务、审批依据及逐仓目标。
- 记录各仓库 inspect 选择结果、验收提交与执行环境。更新前重读工作区，冲突时暂停。

## 并行变更（适用时）
- 规格主仓、目标仓、isolation.json 绑定代次、基线、工作区与分支
- 来源复核与换代决定（按 FLOW.md 记录实际依据）
- 测试与构建运行编号、提交、制品摘要、实际目标版本、发布尝试和回执
- 用户在确认原型最后两项修改后明确要求“那就按这版原型正式改造一下K线训练页面吧”。仅限该版正式页面交互，未批准技术选型或新增交易规则。

## TD v1 交接 2026-12-14
主仓与 QuantLab-FE 的 inspect 均为 retained-v1，默认 PRD、TD 指引。严格校验及前端 td 检查通过。前端 dev 与本地 origin/dev 同指 c2ff96974273a7ff95c1f28d95ba154c59ae2bb0，当前有未提交修改，包括 AppLayout、mobile.css。workspace status 无本变更绑定，尚未创建工作树或改动业务代码。共享图表另有 add-chart-subpanes 在途。

## 2026-12-14 Coding 准入
用户回复“确认”，同意 TD v1、六项任务、前端基线和保留下一局。
design.md SHA-256 b87a401bb82039aedebd7b90d3135458ee4c1e739b1e493c4184004a5a86997f，tasks.md SHA-256 e5419a9af41126b643de46b35ed62b9761d051781aba68a4c9ad19ed20949ef9。
QuantLab-FE 第 1 代绑定 codex/redesign-kline-training-1，目录 /Users/agoxq/.codex/worktrees/kline-training-1214/QuantLab-FE，基线 c2ff96974273a7ff95c1f28d95ba154c59ae2bb0。已关联会话，workspace status 与 isolation.json 一致。
该基线未跟踪 scripts/devflow.py、.agents 和 .devflow。在绑定目录使用前端主仓启动器指向该工作树时 inspect 和 coding check 均报 INVALID_INPUT / skills/stack.prd。主仓锁中 32 项有 31 项摘要匹配，AGENTS.md 不同。按项目约束暂停。未写业务代码或复制主仓修改。检查未返回 coding scope，恢复后核实上述摘要并按本次确认补录，无需重新批准同一设计。
用户回复“可以”，同意补齐同版工具。按 installer.matches 校验全部 32 项通过，AGENTS.md 仅校验托管区段，先前用全文比对造成误报。

## 编码交接 2026-12-14
reviewed QuantLab-FE 1 271009b527ff82f11db01f9b4f07e93be970e101 3d332de2c6c4e5ed17f6619d59922f1ec524e47b28a3b32b12451dbecbf64d49 已核对完整差异摘要和两笔提交，32 项工具按清单校验，配置与前端主仓逐字节比对，其余仅训练相关九文件。无用户业务修改混入，工作树干净。
2026-12-14 测试运行 1、构建运行 2，提交与树一致，报告见 test-report.md 和 evidence/。当前无发布授权。

## 2026-12-14 产品验收
用户回复“验收通过”，对应 QuantLab-FE 第 1 代 271009b527ff82f11db01f9b4f07e93be970e101，AC-01 至 AC-06。已复核工作树干净、候选提交与制品匹配。
- 测试报告 SHA-256 33aa0994e31fa9db874b9e3e14c81a851d0bc30a51ed322f68bd2a2fc9fc21d9
- training-dist.tar.gz SHA-256 cfcb86e6f447fce2a1e5bf924d7600caa38f64c17fb44b0da483fffe7b9ea23c
- 未指定目标站点，缺少实测部署基线。prepare-release 返回 unknown or changed baseline，未产生审批 scope。保留本次原始决定，待核实基线后仅对同一验收范围补录。未取得生产授权，未执行远端操作或归档。

## 2026-12-14 发布前核查
用户回复“发布”，指向已验收版本 271009b。依照生产文档与最近发布记录只读核对现网。生产 current 指向 web-20261214T141849Z-24969，入口 SHA-256 为 469c3995c7a2d4281f1af744fb06b02a99f2cd27f7e1b15ed933ac7462ccbd40，对应 openspec/fixes/2026-12-14-workspace-http。保留快照 /private/tmp/ql-width9.ccFNMPB0/ws/QuantLab-FE 中 75 项制品与 5 项修复文件摘要匹配。该快照 HEAD 虽为 c2ff969，但含未提交的已上线改动，不能以该提交代表线上状态。第一代训练包缺少市场宽度模块和工作台 HTTP 修复。prepare-release 未通过，未执行生产操作。三个待修改的训练源文件在快照中与原基线相同。建议先验证重建快照，建立可追溯基线，按 FLOW.md 换代后迁移训练改动、复测并重新验收。原发布请求不绑定新制品。

## 2026-12-14 发布基线换代
用户要求“发布的时候先拉取最新的基线”，以已拉取的 origin/dev 和重建后逐项匹配现网的源码为新基线，仅迁入已核实的训练改动。
git fetch origin 后 dev 仍为 c2ff969。只读复核生产 current 为 web-20261214T141849Z-24969，75 项校验全部通过。使用 origin/dev 与已发布快照内 src、测试脚本在独立目录重建（VITE_MARKET_BREADTH=true），输出 75 项完全匹配。以本地 a6a41cb5be2688d5a85272e0797e4d4b3e888a07 记录该生产基线映射，未推远端。产品交互及实现方案未改变，第一代验收只适用于 271009b，第二代需独立复测验收和授权。

## 第二代候选
reviewed QuantLab-FE 2 67ff6270dd632b700a852114cc415766ebc8c9c9 3d332de2c6c4e5ed17f6619d59922f1ec524e47b28a3b32b12451dbecbf64d49 已对比两代 candidate inspect 的完整 diff，逐字节一致。77b66a5 为同版工具，67ff627 只含上述九个训练文件。未引入主工作区或另一副图分支的修改。第一代交付数据见 evidence/generation-1/。
2026-12-14 第二代测试运行 3 和构建运行 4 通过，目标为原生产站点，待用户验收及发布授权。

## 2026-12-14 第二代验收与生产授权
用户对“是否确认验收新版，并立即发布至原生产环境 43.139.151.228？”回复“确认”，仅限第二代前端 67ff627、构建 4、制品 c07c9d1e。
已再次 git fetch origin，dev 仍为 c2ff969。生产目录与原基线清单 75 项一致。未授权其他变更或后端操作。
2026-12-14 23:25:06 原生产站点前端切换完成，未变更后端及数据库，备份、资源、路由、网关、旧标签及模拟账户浏览器验证通过。见 release.md。
