## 实现版本与范围
2026-12-14 QuantLab-FE 基线 0dd75c1，保留原 StockQuotePanel、tsbuildinfo 及形态相关未提交工作。主仓仅此变更材料。双仓 inspect 选 devflow-coding，coding 准入通过。Node 24，Chromium，127.0.0.1:5197，模拟接口。浏览器命令 node scripts/research.browser.mjs 编号，单元命令 node --test scripts/research.test.mjs，回归重复运行对应组并检查 node_modules/.bin/tsc --noEmit。原型不作证据。
## 任务、AC、测试路径与 Red / Green / Refactor 证据

### 1.1 AC-3.2 AC-3.3
单测原截断忽略数 0≠50，提取 snapshot 规范化有效字段，重复与隐藏字段回归通过。

### 1.2 AC-3.1 AC-3.2
浏览器失败重试后样本消失。useScreen 分开保存最近成功值与请求状态，保留历史断言通过。

### 1.3 AC-3.3
浏览器跨策略版本仍能执行。核对来源和口径，重试入口及阻断断言通过。

### 1.4 AC-3.2 AC-3.4
浏览器改公式仍有 1 个可用自选按钮。绑定执行序号并统一保护，重跑变为 0。

### 1.5 AC-4.1 AC-4.2
浏览器 390px 页末按钮位置断言失败。共享 ResearchActions 吸底，位置及高度通过。

### 1.6 AC-3.1 AC-3.3 AC-4.1
浏览器初始缺少尚未执行状态。增加状态、差异恢复和执行摘要，抽离 KLineChart。1.2–1.6 浏览器 5/5 及 tsc 通过。

### 2.1 AC-2.1 AC-2.2
浏览器缺本机数据库。IndexedDB 事务按账号修订写入，两次同修订并发保留副本，跨账号读取为空。

### 2.2 AC-2.1 AC-2.3
浏览器 1.5s 未出现暂存时间。防抖与写入串行后标题可恢复且未发创建请求。

### 2.3 AC-2.2
刷新无恢复入口，增加基线及草稿恢复选择，浏览器恢复标题通过。

### 2.4 AC-2.3
不可写时侧栏离开无提示。启用数据路由及 blocker，模拟存储不可用，取消离开保留输入。

### 2.5 AC-2.2 AC-2.3
退出无确认。会话清理与代次检查后退出清库断言通过。2.1–2.5 浏览器回归 5/5，tsc 通过。

### 3.1 AC-2.4 AC-4.1 AC-4.2
浏览器缺高级分组，三个交易规则可见、其余折叠后通过。

### 3.2 AC-2.4
原校验错误仍发创建请求，诊断回传和提交前复核后写入数为零。

### 3.3 AC-2.5 AC-2.6
建版失败二次保存曾重建策略。saveFlow 持有步骤回执，创建计数为 1。

### 3.4 AC-2.6
500 后曾重复建版。pending 核对后写入一次，显示待核对。

### 3.5 AC-2.5 AC-2.6
原发布直接写入，增加确认、分步提交和取消。取消零写入，保存留在编辑路由。

### 3.6 AC-2.5
原无配置入口。新流程精确进入 7/12，零回测提交。3.1–3.6 浏览器 6/6。

### 3.7 AC-3.4 AC-2.2
原无转策略入口。FILTER 预填独立草稿，浏览器 URL 不含表达式。tsc 及 node --test scripts/formula-{profile,mixed-profile,dsl,replay}.browser.mjs（PLAYWRIGHT_MODULE 指向本机缓存，QUANTLAB_BROWSER_URL 指向 5197）4/4。

### 4.1 AC-1.1 AC-1.3
单测同策略重复且活动任务未前置，project.ts 分组排序后 2/2 单测通过。

### 4.2 AC-1.1 AC-1.2
工作台无刚保存的研究甲，增加独立草稿与个人列表后可直达恢复。

### 4.3 AC-1.2 AC-1.3
实际回测链接空，按活动、时间、ID 排序后链接为 4、3、2，列表一次请求。

### 4.4 AC-1.2 AC-4.1 AC-4.2
窄屏缺个人区和快捷工具，调整布局和推荐降级后 4.2–4.4 浏览器 3/3，tsc 通过。原项目 eslint 未安装，使用隔离副本补验。

### 5.1 AC-1.1 AC-2.1 AC-2.5 AC-3.2 AC-3.4
工作台示例进入后缺少标记，增加示例标识后浏览器通过。真实服务联调遇到 SIGNAL 不能转策略、空列表原始字段为 null、保存后停留编辑器三处夹具差异。改用经接口核实的 FILTER 表达式、规范化空数组并从详情继续原断言，重跑工作台到配置及原重放联调通过。

### 5.2 AC-2.2 AC-2.6 AC-3.4
其他标签页清除授权后仍显示标题，存储不可用时无法退出。处理会话移除并增加明确退出路径，旧弹窗、跨页撤销、并发编辑、代次、迟到响应及旧回测兼容验证通过。

### 5.3 AC-4.1 AC-4.2 AC-2.1 AC-3.2
扩展至选择框、开关时 360px 下触控区域不足。主按钮初测对比度约 2.92，手机无结果返回入口。修正触控样式、颜色和手机摘要，五档布局、参考抽屉焦点回归、视口缩小、主按钮及状态文字抽样、性能和静态回归均通过。

## 2026-12-14 末轮回归

- 工作树为 QuantLab ab2839c、QuantLab-FE 0dd75c1 加本地改动，未提交。主仓相关服务使用当前源码编译，未改业务实现。前端按 screening、editor、workspace、shared 分层，图表与规则槽独立。测试使用 Node 24，浏览器脚本设置 PLAYWRIGHT_MODULE 指向本机 Playwright 的 index.mjs，QUANTLAB_BROWSER_URL=http://127.0.0.1:5197。
- 前端 npm run dev -- --host 127.0.0.1 --port 5197 --strictPort。node scripts/research.browser.mjs 共 32/32，0 跳过。早期按编号附参数分组运行，末轮全跑。node --test scripts/{research,pattern,formula-availability}.test.mjs 共 11/11。node --test scripts/formula-{profile,mixed-profile,dsl,replay}.browser.mjs 共 4/4。
- 30 次浏览器末次输入至暂存确认 P95 655.6ms、最大 655.8ms，1000 代码修改到下一帧确认禁用 P95 30.2ms、最大 30.9ms。仅为本地样本。覆盖 360×800、390×844、768×1024、1366×768、1440×900，模拟软键盘缩小视口，抽查主按钮和状态对比度。未进行物理手机和全部文字的逐项审计。
- 隔离联调使用临时 PostgreSQL 16 Alpine 空库 e2e，监听本机，单独启动 go build -o <临时目录>/ ./app/{market,user,strategy,formula,backtest,gateway} 的服务，使用本地假行情、自动迁移、关闭外部消息，QUANTLAB_HTTP_HOST=127.0.0.1。指定 FORMULA_E2E_FIXTURE_DSN 指向一次性库、QUANTLAB_BACKEND_ROOT 指向主仓。FORMULA_E2E_PHASE=seed go test ./app/formula/tests -run '^TestPostgres_FormulaE2EFixture$' -count=1 通过。node --test scripts/formula-e2e.browser.mjs 1/1。回测配置读取版本 2，任务数仍为 0。另跑既有回测与修订重放，快照 16、19，成交日 2025-06-06。结束后停止 6 服务与本轮临时容器，未使用业务库。
- node_modules/.bin/tsc --noEmit、git diff --check、node_modules/.bin/vite build --outDir <临时目录>/build 均通过，未覆盖现有 tsbuildinfo 或 dist。npm run lint 因工作树未装 eslint 无法直接运行。使用本机独立依赖执行 /private/tmp/ql-test-tdx-1214/lint/node_modules/.bin/eslint --config /private/tmp/ql-test-tdx-1214/lint/eslint.config.mjs .，配置 cmp 一致，修正测试未使用变量和全角空格后 0 错误。
- 本记录属于 Coding 验证。PRD 的两组用户可用性测试、产品验收和发布未执行。多设备同时写入仍受现有服务能力限制，未新增服务端幂等契约。

## 2026-12-14 Test 回流修复
- blankReload、slowStorage 与真实联调复现刷新和慢读丢失编辑内容。为新草稿独立分配标识，等待读取结果后再挂载编辑器。重新打开和版本 2 联调通过。
- touchControls、keyLinks、desktopKeys 暴露目标过小、返回隐藏及焦点不可达。调整触控区域、返回路径和原生链接与按钮。versionRejected 复现创建成功后错误提示不清，补充分步提示并验证重试请求次数。
- TestWorkspaceRankingUnavailable 复现依赖缺失时网关 panic。列表处理复用 503 降级，handler 全包与隔离服务复测通过。
- 抽取共享浏览器夹具，新增验收脚本与原流程分别回归 20/20、32/32。逐项结果及环境边界见 [测试报告](test-report.md)。

## 2026-12-14 WebKit 补测回流（3.1、3.2、4.4、5.3）

- Red（AC-4.2）用 Playwright WebKit 运行 node scripts/research-acceptance.browser.mjs lateTitle，标题框 y=40.234375，被 52px 导航遮挡。增加焦点和补全菜单断言后复跑，仍有 1 个菜单可见，期望 0。见 [修复前](evidence/webkit-before.png)。
- Green 策略编辑器复用 focusTitle，聚焦时禁止默认滚动，再将标题居中。公式编辑器在 blur 时关闭补全。500ms 和 1900ms 实测 y=350.234375、焦点保持、可见菜单 0。[修复后](evidence/webkit-after.png)。
- slowStorage 在 WebKit 首轮未安装延迟钩子，属于测试夹具问题。提前注册脚本并仅在草稿页拦截 IDBFactory.prototype.open，仍延迟 900ms。rankingTap 验证周期与跳转。双引擎各 21/21，tsc、ESLint 和生产构建通过。命令和回归记录见 test-report.md 补测章节。
