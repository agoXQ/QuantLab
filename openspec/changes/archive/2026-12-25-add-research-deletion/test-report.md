# 个人策略与回测单条删除验收

## 环境与版本

2026-12-25，macOS，Go 1.25.0、Node 26.9.0、Vite 7.3.5、Playwright Chromium、独立 PostgreSQL 16。两个仓库的第 1 次导出用于测试，第 2 次用于构建，逐仓核对提交、树、变更摘要与绑定代次相同。目录见 isolation.json，命令、依赖锁摘要及本地制品见 gates.json。构建时开启原有模拟盘入口。未部署。

- QuantLab 提交 c7249f5830aebcaf8bc6220f72a527a9b0f297a0，树 ef6e6d5bbe3e38af4556c671e2ed8e3e7f682fa4。services.tar SHA-256 为 dc355e743a88e3fd788ec2c3fe1213df30e81dab382cecb1c9cbe80b64370c7c。
- QuantLab-FE 提交 b1ed809cf941906310424ef525bfd62efd2c6153，树 5a8389bfe4892a2780017437af586f461acf7e7e。web.tar SHA-256 为 a56a630a6ffdf952a627378f4bb63eb34cbbb02d531e1e9df0ce0f3881856ab9。

## AC、场景、命令、预期、实测、结论与证据

|范围|预期|实测|结论|
|---|---|---|---|
|AC-1 单策略、组合策略、依赖保护|公开归档、保留子策略，拒绝活动引用|TestDeletionAcrossStores 验证草稿和发布版本均拦截、纯历史不拦截。真实同号 7871 先返回 409，组合删除后单策略可单独删除。TestRestart 在无实时解析器时继续处理锁定快照|通过|
|AC-2 已结束、仍在执行|仅移出本人终态记录，不改变执行或报告|TestDeletionTerminalOnly、TestDeletionPostgres、TestDeletionRoutes 和移动端 2.2 覆盖三种终态、未知、运行、排队及重算。独立 POST 返回 204，旧 DELETE 仍取消，旧视图可查原任务，历史报告回归通过|通过|
|AC-3 非本人、放弃确认、提交异常|拒绝越权，取消无写入，提交异常不报成功|服务测试拒绝零身份、外人和重复事件。浏览器 2.1 确认广场无入口、Esc 零请求，冲突可重试，2.2-timeout 刷新不重发|通过|
|AC-4 对比选择、末条移除|只移除选中目标，保持有效页和对比状态|2.3 删除 #12 后保留 #13、清空末页游标，刷新一致。联调 21 条时有下一页且第二页 1 条，隐藏最新记录后仅一页 20 条，旧查询仍能读取原记录|通过|

### 实测依据

- 测试导出中执行 go test -count=1 -v 和 go vet，包范围为 app 下的 strategy、portfolio、backtest、gateway 及 pkg/researchref。设置 FORWARD_TEST_DSN 和 QL_DELETE_TEST_DSN。独立双库使用 QL_RESEARCH_TEST_DSN 与 QL_STRATEGY_TEST_DSN 执行组合服务 TestDeletion。首轮合计 234 条顶层通过记录。宽范围命令有 38 条条件跳过，单独用空库补跑策略与回测 TestPostgres_、TestPlanPostgres、组合逻辑包、TestResearchSummaries，共 17 条通过记录，含重复项。未将跳过计为通过。
- 前端测试导出离线 npm ci 后，对 5 个改动文件运行 ESLint，执行 node --test scripts/research.test.mjs、tsc --noEmit。Vite 监听本机 5198，设置 QUANTLAB_BROWSER_URL 与 PLAYWRIGHT_MODULE 后运行 node scripts/deletion.browser.mjs。2 个 Node 用例、5 个浏览器用例及静态检查通过。
- 独立构建导出的三个服务使用回环地址。临时 Go 测试网关编译自测试导出，固定用户 71，复用现有网关处理器。浏览器通过 5199 测试页面请求 38980，组合引用冲突后依次删除组合、归档策略、隐藏回测，刷新为空。通过真实 HTTP 另核对 21 条分页。临时脚本位于 /private/tmp/ql1225-integration，运行日志位于 /private/tmp/ql1225-accept-*.log、ql1225-extra-*.log 与 ql1225-build-*.log。
- 首次附加联调在组合服务就绪前返回 503，页面无组合行，脚本等待超时。等待所有端口就绪后重新验证完整场景通过。测试服务已停止。开发期失败及修复记录见 coding.md。

## 遗留风险及复验

未连接生产身份系统、生产数据或执行生产迁移。未跑依赖外部行情、全市场大文件等无关场景。未逐一注入进程强杀、账号切换与所有写入顺序。跨服务检查使用同机回环 RPC，发布前需核对端口、数据库列及升级顺序。服务异常退出后若保留删除令牌，须先核实请求状态再按令牌释放。旧版回测查询保持原行为。仅供本地候选验收，等待用户决定。

## 第二代联合发布复验 · 2026-12-25

后端 03f25c85ffd33a7066a6a3c0218e480adb412116、前端 688a6b4da061f02cd81ba9c343ac28a6b2d6c032。与第一代整份补丁逐字节一致。环境沿用上述版本，使用全新 PostgreSQL 16 容器和独立库。后端测试 3、前端测试 5、两仓构建 4，同仓提交、树及变更摘要一致。第一代原始证据见 history/generation-1。

- AC-1 至 AC-4 通过。按上文重跑后端，234 条顶层通过记录，隔离库补跑 17 条通过记录，条件跳过不计。go vet 成功。前端 3 号测试在未生成 dist 时运行 forward-web 用例返回 404，未采用。5 号全新导出 npm ci、npm run lint、npm run build 后重新执行。生产模拟盘 4 项、研究与发布保障 11 项、删除浏览器 5 项通过。diff -qr 对比 5 与 4 的 dist 完全相同。生产旧版 verify-web 及匿名模拟盘访问正常。
- 两仓第二代制品、依赖和命令见 gates.json。服务使用 Linux amd64 无 CGO 交叉编译，Web 制品 112 项。校验文件见 bin.sha256、web.sha256。原有形态选股独立发布已回滚，相关既有超时不属本次。未做生产用户数据删除。第二代未重复第一代全链路写入，已重跑两仓契约、数据库与浏览器覆盖。
