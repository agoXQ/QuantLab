## 实现版本与范围
QuantLab-FE 第 1 代工作树，基线 0de0924。TrainingWorkspace 传入窄屏状态，TrainingKLineChart 在单副图时测量并预留标题、坐标轴及主图高度。沿用图表内部滚动，首次选择时滚到副图，手动上滚可查看完整看板。未更改行情、交易逻辑与接口。
## 任务、AC、测试路径与 Red / Green / Refactor 证据
### 1.1 AC-01
node --test scripts/mobile-pane.test.mjs 以原权重和固定留白计算，160/36 与 216.5/64.2 两项断言失败。singlePane.ts 分离尺寸计算并预留 2px 舍入，三例通过。合并 chart.test.mjs 和 training-model.test.mjs 回归 18/18。
### 1.2 AC-01
Vite 本地端口 58451，node scripts/training-workspace.browser.cjs 模拟训练。360×740 原主图 116、VOL 43、标题 36，仅余 7px，断言失败。测量标题并设置画布高度和轴边距后 360 和 390 通过，补充真实纵轴净高、双轴、MACD 和 KDJ 断言。
### 1.3 AC-02
同一浏览器脚本，单图切四图时高度低于 549px，因旧观察器清理覆盖新内联高度。改成独立 CSS 变量并清理。长标题关闭按钮不稳定，逐帧记录看板换行导致画布在 305 和 315px 间振荡。保留当前尺寸下最大可用空间和摘要高度，连续 10 帧坐标稳定。覆盖 0–4 图、说明、关闭、看板展开收起、缺失指标切回 VOL、逻辑区间不变及交易入口。

候选 9547e330f02573b7a7d826cbf2fdc73b048bfa80。node scripts/training-workspace.browser.cjs 五组尺寸及 node scripts/chart.browser.mjs 七种宽度通过。tsc --noEmit、改动文件 ESLint、git diff --check 通过。浏览器使用本机 Playwright 和合成数据。
