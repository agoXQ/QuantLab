# 所有股票 · 第三代联合验收

## 环境与版本

2026-12-31，按 PRD v3、TD v2 和 [27 个场景](specs/stock-directory/spec.md)重新验证。原第二代[报告](history/gen2/test-report.md)与[审批](history/gen2/gates.json)保留，不能用于本代。待用户验收，未上线。

|仓库|实测映射基线|第三代候选|测试和构建导出|
|---|---|---|---|
|QuantLab|29877cf3|c436ac7a2aee4032302f171c712d6422327e797c|5、6|
|QuantLab-FE|9109c653|6be5dbe3f2c967cc936970b6f1044a4eae17c705|10、11|

两仓均使用 retained-v1，持久工作树及独立导出位置见 [isolation.json](isolation.json)。macOS arm64，Go 1.25.0，PostgreSQL 16.16 临时内存库，Node 24.11.1、Playwright 1.61.0 与 Chromium。测试使用本地行情、模拟账号和两个本机跨仓服务。第三代范围和制品摘要见 [gates.json](gates.json)，[实测摘要](evidence/release/third-1231.txt)。

## AC、场景、命令、预期、实测、结论与证据

|范围|预期与实测|结论|
|---|---|---|
|AC-1.1|默认及条件入口进入首只日线，无额外选股点击。首只无行情不跳过，直接给代码时保留该股。见[窄屏日线](evidence/gen3/daily-618.png)。|通过|
|AC-1.2|单栏和抽屉共用详情。1366 宽显示 10 行，618 宽先请求 1 条并定位，展开后按 9 行定位。320、390、618 均可选股、重开及恢复焦点。[桌面](evidence/gen3/list-1366.png)和[抽屉](evidence/gen3/list-618.png)。|通过|
|AC-1.3|搜索、分页和清空保留已选股，旧入口词与日期、返回路径和自选来源保留，第二页键盘选择后一次返回全景。[搜索结果](evidence/gen3/filter-618.png)。|通过|
|AC-1.4|空自选与无匹配显示对应空态，请求失败允许重试，过期响应不覆盖最新条件，失效入口可恢复。见[核心回归](evidence/gen3/core3.log)。|通过|
|AC-1.5|[单个分类菜单](evidence/gen3/scope-618.png)，三所边界、空态、未知交易所、完整跨市场自选池和登录回跳正确。实库筛选后第 9、10、9 只跨页往返成功。|通过|

- 前端按 gates.json 在导出 10 运行类型检查、lint、[公式测试 5 项](evidence/gen3/formula.log)及[单元 29 项](evidence/gen3/unit.log)。[核心浏览器 73 项](evidence/gen3/core3.log)、[相邻回归 46 项](evidence/gen3/extra.log)、宽度开关[开 7 项](evidence/gen3/breadth-on.log)与[关 1 项](evidence/gen3/breadth-off.log)均通过，无跳过。[窗口检查 2 项](evidence/gen3/visual.log)与[独立验收 5 项](evidence/gen3/acceptance.log)通过。导出 11 运行 npm run build 后通过 Vite preview 托管 dist，指定本机 QUANTLAB_BROWSER_URL 执行 node --test scripts/loading.browser.mjs，[14 项通过](evidence/gen3/loading2.log)。
- 后端在导出 5 使用 [命令](evidence/gen3/test-commands.sh)，SIDEBAR_TEST_DSN 与 QL_RESEARCH_TEST_DSN 指向临时库，COMMUNITY_TEST_DSN 指向其中单独的 community_test。16 项 Sidebar、39 项业务、2 项相邻集成和 8 包 go vet 通过。[Go 结果](evidence/gen3/go-tests.txt)。
- 62 行夹具运行 SIDEBAR_SERVE=1 go test -count=1 -timeout 90m -v ./app/gateway/interfaces/handler -run '^TestSidebarDirectoryIntegration$'，日志写 live62.log。另运行 [live5266.py](evidence/gen3/live5266.py)，实际端口分别为 63333 和 63359。执行 [directory-probe.py](evidence/gen3/directory-probe.py)，24 项 HTTP 断言通过。前端使用两个实际端口运行核心测试。
- 复查 Linux amd64 静态服务 2 份和 Web 118 个普通文件，包内字节与构建目录一致。依赖锁摘要与第二代一致。

## 遗留风险及复验

初测社区测试库 URL 不符合专库限制，重新指定 community_test 后两个集成用例均通过。首次预览在加载测试开始前已退出，改为维持服务至子进程结束，14 项复验通过。两次环境问题均未计为通过。62 行夹具关闭时向整个进程组发送中断，外层命令返回 1，夹具自身记录 PASS 与 ok。另一个夹具的两个进程均返回 0。已确认端口关闭、本次临时库移除并清除本次本地连接文件。未做真机、多浏览器、生产写入或切换。历史定时任务失败信息见[发布记录](release.md)。
