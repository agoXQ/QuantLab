## 实现版本与范围

2027-01-01，QuantLab-FE 第 1 代独立工作树 codex/align-responsive-workspace-panels-1，从 399d53e5f10e828b2f790f39dfc79b05cc4b0dbd 至 23d327b3954f00a56c32c6406fb3cd54d60f325b。仅 7 个前端展示文件与 scripts/panel-alignment.browser.mjs。无额外依赖、后端或构建缓存。

## 任务、AC、测试路径与 Red / Green / Refactor 证据

离线 npm ci，VITE_FORWARD_ENABLED=true npm run dev -- --host 127.0.0.1 --strictPort --port 5193。下列断言均在改实现之前用 QUANTLAB_BROWSER_URL=http://127.0.0.1:5193 node scripts/panel-alignment.browser.mjs 实测失败。977×665，Chromium，模拟数据。

|任务与 AC|失败断言|实现与复跑|
|---|---|---|
|1.1 AC-1.1 recommendation-heights|底边差 -188.59375|限定外卡拉伸，热门计数可换行。四对六、十对一、加载、空态、失败和重试通过|
|1.2 AC-1.2 ranking-scroll|排行溢出 309|仅表内横滚，列宽合计由列定义得出。11 个宽度末列、侧栏、周期、排序和跳转通过|
|2.1 AC-2.1 paired-forms|工作台上排差 43|四组复用同行卡片样式，页面及弹窗确认通过|
|2.2 AC-2.2 ranking-controls|标题两行，预期一行|标题组完整保留，筛选区换行，切换类型、周期和训练排行通过|

首次修复后 1.1、2.1 通过，另外两项因表格隐藏测量行与表头重复命中而报定位错误。限定实际 columnheader，保持断言，1.2、2.2 复跑通过。整理共享卡片定位后完整复跑 4/4，同地址 node scripts/metric-display.browser.mjs 2/2。改动文件 ESLint、tsc --noEmit、git diff --check 通过。

## 开发来源

candidate inspect 只含本项一笔提交。git diff --no-ext-diff --no-textconv --binary --full-index 对基线至 HEAD 的原始摘要与工具一致，详见 review.md。主目录用户改动未纳入。
