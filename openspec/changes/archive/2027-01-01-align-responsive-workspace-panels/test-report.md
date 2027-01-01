# 工作台与同类页面布局验收

2027-01-01，候选 1977399 的四条验收条件全部通过，尚未合入或上线。对照 [原图](evidence/_workspace-977.png)、[977×665 修复后](evidence/verified-977.png)、[390 窄屏](evidence/verified-390.png)、[1600 宽屏](evidence/verified-1600.png)。[排查记录](audit.md)包括 26 个入口的样本范围和局限。

## 验收结果

基于[预先记录的期望](evidence/expectations.md)，用本地接口夹具和 Chromium 149.0.7827.55 检查 360、390、767、768、900、901、977、1280、1440、1600、1920 CSS px。[浏览器测试](evidence/browser.log)和[构建后独立测量](evidence/verified.log)均通过。

| 编号 | 输入和期望 | 实测 |
| --- | --- | --- |
| AC-1.1 | 4 对 6、10 对 1，同行顶底差 ≤ 1 px。切换加载、空榜、单侧和双侧失败重试 | 通过。977 的底边差从约 189 降至 0，8 个并排尺寸均为 0，重试恢复数据 |
| AC-1.2 | 末列可达、卡片不越界，切换侧栏和尺寸保留周期 | 通过。977 原本溢出的 309 px 现在仅在表内滚动，11 档均能查看末列，无整页溢出。纵排左右齐，恢复后可排序并跳转 |
| AC-2.1 | 四组双栏随行高拉伸，窄屏自然纵排 | 通过。工作台上方、[公式试算](evidence/after_formulas_sandbox-977.png)、[公式选股](evidence/after_formulas_screener-977.png)、[新建回测](evidence/after_strategies_7_backtest-977.png)在 11 档检查边界，弹窗另测 977、390 |
| AC-2.2 | 标题和竞技场链接完整，筛选可用 | 通过。[独立排行榜](evidence/after_rankings-977.png)标题从两行恢复为一行，类型、日榜与训练排行可切换 |

## 版本与复现

- 唯一目标 QuantLab-FE，手动目标 prod/quantlab.wang/web。公开入口摘要与上次回执 web-strategy-399d53e5-0101-01 一致。[实测](evidence/observed-final.log)的生产与远端 dev 均映射到 399d53e5f10e828b2f790f39dfc79b05cc4b0dbd。无未决尝试、待发差异或同版依赖。
- [整版清单](evidence/out-freeze.json) 4951d10bc53cfab0e630edf00f9077010f9559a9ee2185160e59991e7e042167 仅含 align-responsive-workspace-panels。第 1 代开发提交 23d327b3954f00a56c32c6406fb3cd54d60f325b，本地试合候选 1977399120d4c0d9ac67a53a9546f9cdfd2c8c24，树 a961622c48d9907f518d8e101e8b036c99cf28a2。无冲突，[完整差异](evidence/merge.log)与开发来源相同。首次冻结多传路径参数被工具拒绝，按已登记试合路径重新调用成功。
- [测试导出](evidence/out-export-test.json) e55ffa88cb6d4535a5aa0030e16d83e0 位于 /Users/agoxq/.devflow/test-runs/align-panels-23d327b-01-test。[构建导出](evidence/out-export-build.json) ebd203db58e9411b92417054ea0d3e90 位于 /Users/agoxq/.devflow/test-runs/align-panels-23d327b-01-build。两处均用 Node 26.9.0、npm 11.19.1，npm ci --offline --no-audit --no-fund，锁文件 SHA-256 0d38f6305b3baf52f5d7d1c94d44eb63d7951d6c4587683a2ecfd4239cb2f0d9。
- [静态检查与公式回归](evidence/static.log) npm run lint、tsc --noEmit、npm run test:formula 5/5。VITE_FORWARD_ENABLED=true 的 Vite 仅监听本机 5194，QUANTLAB_BROWSER_URL=http://127.0.0.1:5194 下分别运行 node scripts/panel-alignment.browser.mjs 4/4 和 node scripts/metric-display.browser.mjs 2/2。
- [构建](evidence/build.log) VITE_FORWARD_ENABLED=true npm run build，附带模拟盘回归 5/5。[123 文件清单](evidence/dist.sha256) SHA-256 6e0c26e687b92968b7b960db605b5d597c68214c8ea6258083a2c29a115e2be5。vite preview 监听本机 5193，独立运行 [smoke.mjs](evidence/smoke.mjs) 复测工作台，使用已安装 Playwright 1.61.0 的本地目录。

## 遗留风险

使用模拟数据，未覆盖所有线上长文本、真实账户及 Safari、Firefox 或触屏真机。短卡会保留空白，窄容器需在表内滑动。未操作线上数据。若主干或候选改变，依项目流程复核并重验。
