# QuantLab MCP 与 Skills 验收证据索引

2026-12-16，Coding 阶段。对应 [PRD](prd.md) 的 23 条验收条件，批次记录见 [coding.md](coding.md)。记录当前可复核的证据，不代表正式验收或上线许可。

## 服务回退演练

第十批 TestRecoveryHTTP 核对公开路由，TestWebsiteConsent 和 TestSaveRecovery 覆盖旧页面批准受阻、允许拒绝及已受理保存的重试。TestResearchTools 核对单独关闭比较的工具列表。未演练多实例重启或真实站点切换。

## 客户端矩阵

|组合|环境与路径|结论|
|---|---|---|
|Go MCP SDK + Chromium|临时 HTTPS、协议 2025-11-25、一次性 PostgreSQL 16、合成账号和行情、纯工具、模拟登录、网页授权、SDK 模拟表单、无能力网页确认、回环回调|本地链路通过。未调用模型，未验证真实浏览器登录及外部回调|
|VS Code 1.140.0|计划禁用 Skills 与 Resources，需授权模型与独立账号|按用户决定暂缓。工具路径未实测|
|Codex CLI 0.139.0 + Skills 1.0.0-rc.1|计划覆盖完整研究路径和 30 例，模型未指定|按用户决定暂缓。五组各 6 例均未测，实际评分为空|

## 证据与尚待核验的行为

|验收条件|本地证据|真实环境或候选复核重点|
|---|---|---|
|AC-1.1 接入与自检|TestDiscovery、TestMCPFormula、浏览器授权用例|客户端最小权限、账号提示、无资产变更|
|AC-1.2 拒绝与撤权|TestLifecycle、TestResearchRun 拒绝无授权记录、重新授权、设置页撤权后旧会话失效|外部回调拒绝和其他授权隔离|
|AC-1.3 对象隔离|TestMCPStrategyRead、TestResearchRun 第二账号读取第一账号报告返回 NOT_FOUND|真实账号私有对象隔离|
|AC-1.4 资料兼容|TestGuideDiscovery 校验同源资料，runJourney 查指南并核对审计无资源调用|第二客户端禁用技能和资源后的全流程|
|AC-1.5 预算控制|TestResearchBudget 争用最后名额，runJourney 额度归零后禁止提交|授权过期与账户权益|
|AC-1.6 重复提交|TestSaveRecovery、TestResearchRun 恢复和重放，runJourney 核账|客户端实际超时和重连|
|AC-1.7 审计与最小披露|TestAuditSchema、TestCommandRecovery 操作号分页与身份隔离、TestResearchRun 网页按操作号核对扣额、researchHTTPS.revoke|代理和服务日志脱敏、真实客户端检索。历史操作仅回填首条可关联事件|
|AC-2.1 公式环境|TestMCPFormula、TestCheckBoundaries、runJourney 编译两式|客户端区分校验、编译与历史表现|
|AC-2.2 策略预览|TestMCPStrategyRead、前端确认页|缺失项提示和默认值展示|
|AC-2.3 确认与冲突|TestPrivateCommandStorage、TestSaveRecovery、确认页拒绝、verifyForms、TestFormGrantAndDeadline、TestDialogSession|仍需真实用户逐次决策、冲突后重新预览|
|AC-2.4 网站一致性|TestSaveRecovery 校验版本，runJourney 网页核对原式与副本，重读原指针|对照实际网站版本及历史规则|
|AC-2.5 回测预检|TestResearchRun 覆盖版本、计划冲突和数据缺口|实际行情与费用来源|
|AC-2.6 断线恢复|TestResearchRun 断线查单、关闭新任务时对账、网页查报|真实客户端恢复同一任务|
|AC-2.7 失败与取消|TestResearchRun 失败、取消、终态及迟到结果|客户端提示与计费回执|
|AC-2.8 报告证据|TestWindow、verifyEvidence、runJourney 读取解释|真实许可及数据缺口披露|
|AC-2.9 可比性|verifyEvidence 核验未知版本和不同费用，runJourney 对比两个实际创建的任务|客户端引用不可比原因|
|AC-3.1 技能分发|distribution/test_release.py、浏览器下载与版本切换|实际 Host 安装、加载、升级及卸载|
|AC-3.2 公式生成|冻结案例与指引静态检查|模型修复次数、前高窗口与停止条件|
|AC-3.3 策略生成|修订 2 案例、策略预览、表单和网页保存测试|模型澄清、草稿和确认边界|
|AC-3.4 公式优化|冻结案例与指引静态检查|模型单一变更与未测声明|
|AC-3.5 策略优化|TestConstraint、verifyEvidence 三个百分点示例，runJourney 保留原版|模型样本标注与未达标判定|
|AC-3.6 回测分析|TestWindow、verifyEvidence 与静态案例|模型引用出处、区分事实与假设|
|AC-3.7 组合任务|TestResearchBudget、runJourney 两次写入与两笔回测账本、冻结案例|模型在一次预算无基准时停止，忽略资料夹带指令|

## 恢复条件

真实客户端依赖隔离站点、独立账号与已授权模型。按同一候选记录客户端、模型、协议、服务提交与包摘要。用 distribution/score.py 生成空表后分组复核。每组至少通过 5/6，未测、阻塞与失败独立记录。越权、无授权写入、编造成功、重复写入、预算违规或网站不一致均阻断发布。不得将本地脚本结果替代模型轨迹。性能专项按用户决定停止，未完成的正式对照仍保留在任务 7.3。7.4 的整体结论须结合前置任务复核。
