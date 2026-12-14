## 环境与版本
2026-12-15，QuantLab-FE d3555ec5f42ee85bd53f4b5adb5207adc88c4a53，第 1 代工作树。测试数据使用隔离模拟训练会话与行情。
## AC、场景、命令、预期、实测、结论与证据
预期 AC-01、03 在 360×740 和 390×844 同屏显示至少 220px 主图、约 128px 副图（净高不低于 80px）、独立时间轴、快捷交易。AC-02、18 需覆盖历史选择与缺失、看板和指标切换、0–4 张切换、短屏恢复、相邻页面回归。

测试 run 3 与构建 run 4 的提交和树一致，树 1ee98db96e27f38ad49256ef324aa0002a7002cc，目录见 isolation.json。macOS，Node 24.11.1，Vite 7.3.5，Playwright 1.61.0，Chromium。各自 npm ci --offline --no-audit --no-fund，package-lock.json SHA-256 为 173bcd11e021d50047453bcd367aaa139318c7e7010df8119b99bb2a1066f1f6。
- run 4 执行 npm run build 和 tar -czf frontend.tar.gz -C dist . 通过。frontend.tar.gz SHA-256 为 8bc46502acbb8046448a7380c0aa030e997c76cd14e07c3b7ab037574f9d394c。
- run 3 执行 tsc --noEmit、全部改动脚本和组件 ESLint、node --test scripts/mobile-pane.test.mjs scripts/chart.test.mjs scripts/training-model.test.mjs 通过 19/19。
- node scripts/chart.browser.mjs 通过 320、360、390、697、977、1280、1366 七种宽度，覆盖行情与复盘。1366 环境 100 次切换和 300 帧光标 P95 约 20.6ms 和 17.4ms。详见 evidence-v2/。
- 独立触控检查使用同一导出 Vite 和模拟接口，node evidence-v2/ql-touch-v2.cjs（脚本取自本版本隔离夹具，使用报告目录的绝对路径）。390×844、3 倍像素密度，轻触选中第 57 根，打开看板显示 10.44。关闭后推进至第 89 根收盘，选中状态清除，收盘数据恢复。指标放大可用，仅产生预期的一次模拟推进请求，无脚本错误。
- node scripts/training-workspace.browser.cjs 通过。TRAINING_URL=http://127.0.0.1:58461，NODE_PATH 为本机 Playwright 所在 node_modules，PLAYWRIGHT_MODULE 指向 playwright/index.mjs。360×740 和 390×844 均验证开盘及收盘，另测 697×665、977×665、1366×768。
- AC-01、AC-03 通过。主图 227/265px、分隔线 1px、副图 128px、标题 36px、实际净高约 82px、时间轴 28px。两种尺寸默认首屏无需滚动，主图、均线、成交量与交易操作同时可见。截图见 evidence-v2/training-v2-360-chart.png 与 training-v2-390-chart.png。
- AC-02、AC-18 通过。历史序号、八项读数、缺失保护、展开明细、看板与指标互斥、主图切换、成本线、缩放还原、指标库、0–4 张、短屏滚动、放大标题、跨 840px 断点及回到手机布局均通过。连续 10 帧位置稳定，图表逻辑范围在换指标后保持，训练起点偏移小于 1px。模拟交易及复盘流程回归通过。

## 遗留风险及复验
原失败及修复详见 coding.md。浏览器模拟覆盖上述窗口和触控场景，尚未使用真机微信内置浏览器或线上数据。打开浮层时暂时覆盖主图上方，短屏或长读数允许滚动。未发布。
