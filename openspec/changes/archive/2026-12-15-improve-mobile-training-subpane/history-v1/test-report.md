## 验收预期
AC-01 手机 360×740 和 390×844，选择单图时轴净高至少 80 CSS px，量柱可区分，主图不缩小，快捷交易可用。
AC-02 切换指标、缺失后返回可用指标、看板开合和长标题后图表不抖动，时间范围保持，关闭至零图和恢复多图正常。检查行情、复盘与桌面。

## 环境与版本
2026-12-15，macOS、Node 24.11.1、Vite 7.3.5、Playwright 1.61.0、Chromium，使用模拟训练接口和合成行情。基线 0de0924，候选 9547e330f02573b7a7d826cbf2fdc73b048bfa80，第 1 代，测试 run 1 和构建 run 2 的树均为 b72689ef725a4f498810917471d39b43541dd3a1。路径见 isolation.json。
两份导出均执行 npm ci --offline --no-audit --no-fund。package-lock.json SHA-256 为 173bcd11e021d50047453bcd367aaa139318c7e7010df8119b99bb2a1066f1f6。构建目录运行 npm run build 和 tar -czf frontend.tar.gz -C dist . 成功。包 SHA-256 为 db1b39d0c7b8303bda8b4c515e4961264e4a27fca820239a2481a30f460767fc。

## AC、场景、命令、预期、实测、结论与证据
- node --test scripts/mobile-pane.test.mjs scripts/chart.test.mjs scripts/training-model.test.mjs 通过 18/18。改动脚本和组件 ESLint 通过。
- node scripts/chart.browser.mjs 通过 320、360、390、697、977、1280、1366 七种宽度，含行情、复盘、历史读数及失败重试。1366 下 100 次切换和 300 帧光标的 P95 分别约 18.9ms 和 17.6ms。
- 训练脚本使用 TRAINING_URL=http://127.0.0.1:58452，NODE_PATH 指向本地 Playwright 上级 node_modules，图表脚本 PLAYWRIGHT_MODULE 指向该模块 index.mjs。
- node scripts/training-workspace.browser.cjs 通过 360×740、390×844、697×665、977×665、1366×768。AC-01 通过。360 下原主图 116、量图 43、标题 36，修改后主图 118、量图 127、标题 36。390 下主图 193、量图 128、标题 36。按实际轴边距计算，两者可绘制约 81 和 82 CSS px。检查 VOL、MACD、KDJ 及融资双轴，快捷交易可达。见 before-360.png、after-360.png、after-390.png。
- AC-02 通过。验证 0–4 图、说明和关闭、展开和收起、缺失读数返回 VOL、76px 标题、逻辑区间一致，标题位置连续 10 帧稳定。无浏览器脚本错误。详见 training.log、chart.log 和 unit.log。

## 遗留风险及复验
原失败与修复见 coding.md。小屏首次显示单图会在图表区滚到副图，看完整行情摘要或均线控件需滚回上方。测试使用桌面 Chromium 模拟手机窗口，未在真机微信内置浏览器或生产数据上验证。未发布，待验收。
