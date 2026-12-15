## 实现版本与范围
QuantLab-FE 代次 1，codex/add-stock-sidebar-1，d3555ec 至 53226cbc853f4df2170da368e00dfd0cc478e071。StockBoard、stockBoard.css、utils/stocks 及两份测试。无依赖改动。

## 任务、AC、测试路径与 Red / Green / Refactor 证据
在绑定工作树按锁文件 npm ci --offline --no-audit --no-fund。使用本机 Playwright 执行 node scripts/stock-sidebar.browser.mjs。最初拦截范围误含前端模块，改为 /api/v1 后在原版获得以下五个断言失败（/private/tmp/stock-red21215.log）。首次实现 1.1、1.3 通过，1.2、1.4、1.5 遇到图标与两字按钮可访问名称差异，补充明确标签并按既有按钮空格匹配。再次运行五项通过（stock-green21215.log）。
|任务|AC|原版失败|实现与回归结果|
|---|---|---|---|
|1.1|AC-1.1|交叠分页 31 行，预期 30|抽取查询、按代码去重，目录、防抖、游客及两账号名单通过|
|1.2|AC-1.1、AC-1.2|desktop sidebar missing|增加可折叠双列、当前链接高亮，主图随宽度变化且副图可见，过滤不切股通过|
|1.3|AC-1.2|directory search missing|保留侧栏实例与来源，第二页滚动、日期、前进后退及请求计数通过|
|1.4|AC-1.3|second stock unavailable|共享错误态与翻页重试，行情按原键独立重挂，迟到响应、空数据、错误恢复通过|
|1.5|AC-1.4|drawer trigger missing|监听容器宽度、抽屉复用列表，触控、键盘、焦点及页面宽度通过|

重构返回文字映射、补全自选入口和触控断言后，node --test scripts/stock-sidebar.test.mjs 2/2，浏览器 5/5（/private/tmp/stock-reg1215.log），node_modules/.bin/tsc --noEmit、变更 TS 与 mjs 的 ESLint、git diff --check 通过。

### 2026-12-15 图表测试回归修复
53226cb 复现 npm run lint 退出 1，唯一诊断为 scripts/chart.browser.mjs:144:33 no-unused-vars。55b5bed 只将 history.map((b, i) 改为 history.map((b)，保留所有断言和 ESLint 规则。重跑 npm run lint、git diff --check 均退出 0。独立回归见 test-report.md。
