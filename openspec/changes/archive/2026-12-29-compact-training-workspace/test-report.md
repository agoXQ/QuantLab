# K 线训练工作台测试报告

**结论**　`fc4f1ea` 的 6 条验收标准、13 个场景全部通过。已验证现网资金榜分页及市场宽度兼容性。未上线。

## 环境与版本

- 2026-12-29，活动训练页面。QuantLab-FE，分支 `codex/compact-training-workspace-2`，基线 `887c01c172367b43256f29e4f1cdbd106b032ba6`，候选 `fc4f1eaf40161d151210ff0f26e128734a96cbf8`，Git tree `0697c7d12cab6d41c413956fcbdaeadd57d6beaa`。
- 第 2 代绑定，按 `isolation.json` 从同一候选分别导出测试运行 5 和构建运行 6。导出摘要 `2044cc4854a53c23a2c9cfe95f116fb0cf5b512a0fd60ffd8a97025bd205a07e`。运行目录分别为 `/private/tmp/QuantLab-FE-compact-training-workspace-fc4f1ea-1229-test-5` 和 `/private/tmp/QuantLab-FE-compact-training-workspace-fc4f1ea-1229-build-6`。
- macOS、Node 26.9.0、npm 11.19.1、Vite 7.3.5、lightweight-charts 5.2.0、Playwright 1.61.0、Chromium 149.0.7827.55。各目录独立运行 `npm ci --offline --no-audit --no-fund`。两份 package-lock.json 的 SHA-256 均为 `5dd20627e415b9f4afd6d4607321c54995f281bb6ff84400a1e5a67a2f7b831c`。
- 真实前端组件，模拟训练、历史与附加行情响应。独立浏览器上下文，DPR 1、2，100% 缩放，模拟鼠标和触屏。没有连接生产账户。尺寸单位为 CSS px。

## AC、场景、命令、预期、实测、结论与证据

### 复测入口

测试目录执行 `npm run dev -- --host 127.0.0.1 --port 5307 --strictPort`，训练脚本使用 `TRAINING_URL=http://127.0.0.1:5307`。图表截图由 `TRAINING_SCREEN=/private/tmp/ql-fc4f1ea-chart-` 指定输出前缀。

| 入口 | 执行命令 |
| --- | --- |
| 行情 | `node scripts/training-quote.browser.cjs` |
| 工作台 | `node scripts/training-workspace.browser.cjs` |
| 多图 | `node scripts/training-panes.browser.cjs`，包含 history、sync、resize、recovery、overflow 和六视口矩阵 |
| 共享图表 | `node scripts/chart.browser.mjs` 和 `node scripts/chart-status.browser.mjs` |
| 单测与静态检查 | 将运行 6 的制品解到运行 5 的 dist 后执行 `node --test scripts/*.test.mjs`，另运行 `npm run lint` |
| 构建 | 运行 6 执行 `VITE_MARKET_BREADTH=true npm run build`，包括 TypeScript、Vite 及 `node scripts/forward.browser.mjs --dist`。制品命令 `COPYFILE_DISABLE=1 tar -czf training-fc4f1ea.tar.gz -C dist .` |

### 场景

| 规格及场景 | 入口 | 预期 | 实测 |
| --- | --- | --- | --- |
| AC-07 · 标注窗口双图 | 工作台、多图 | 开盘和收盘下两种组合均一屏，主图至少 190 | 主图 193，时间轴 28，两个副图、六个决策动作均在首屏 |
| AC-07 · 其他窗口首屏 | 多图 | 五个其他视口无需滚动，增高后图形增大 | 见下表。增高 100 后各图可用高度增加 |
| AC-08 · 信息合并 | 工作台 | 保留买卖手数、冻结、次日可卖、费用及设置 | 空仓禁卖，已有持仓时手数和限制正确，设置不发交易 |
| AC-08 · 反馈与恢复 | 工作台 | 失败后可重试，已受理订单不重复提交 | 委托、推进、推进各按序发出，刷新失败、拒单、撤单和末日结算均符合原规则 |
| AC-09 · 主副图读价 | 行情、单测、多图 | 顶部跟随历史根，缺前收显示缺值 | 第 318 根为 18.59（+6.90%），第 319 根为 18.30（−1.56%）。缺口、静止指针缩放、同根取消与空副图可正确处理 |
| AC-09 · 离开恢复与交易隔离 | 行情 | 离开恢复阶段价，委托不受影响 | 17.82（−2.62%），可买 12／25 手。保留点选、限价 20 和 2 手，市价不带 price，无额外交易写入 |
| AC-18 · 基础行情验证 | 工作台 | 零图显示八项，隐藏未揭示数据 | 八项常显，未揭示收盘及缺失金额为「—」 |
| AC-18 · 手机单副图查看行情 | 工作台 | 开合看板不丢选择和区间，单图尺寸达标 | 360 和 390 宽测试主图 303 和 407，单副图 128，净高均 ≥80，开合区间不变 |
| AC-18 · 窄屏多图查看行情 | 工作台 | 2–4 张收起八项，宽屏仍常显 | 840 宽收起、841 宽常显，切换指标及看板后仍保留选择 |
| AC-24 · 双图读数与图形 | 多图 | 净高至少 80，极值无遮挡，时间一致 | VOL、ATR、正负 MACD 真实图层及链接覆盖断言通过。缩放、拖动、宽度变化后首中末位置横差 ≤1 |
| AC-24 · 三四图空间不足 | 多图 | 仅滚动副图，能到达末图 | 360 宽触屏滑动与 656 宽滚轮均到达第 4 张，关闭中间指标后仍能读图。主图、时间轴、交易坐标固定 |
| AC-25 · 数量与宽度切换 | 多图 | 4→2→1→0→2 和跨断点保留区间及点选 | 时间区间与点选保持。补载期间跨断点，前插 13 根仅请求一次，3–57 正确平移到 16–70 |
| AC-25 · 长读数与数据恢复 | 多图 | 长标题和异常可恢复，缺失不补零 | 620 高、76 高标题净高仍 82，融资双轴连续 10 帧稳定。504 重试、403、空值与过期响应均符合预期 |

### 六种视口的双图实测

两种组合分别为 VOL＋ATR 和 VOL＋MACD。在默认字号、浮层关闭时，两种组合均无需滚动。时间轴均为 28。以下净高按测试脚本取实际绘图区域，去掉标题和上下留白。详见[面板实测](release-evidence/fc4f1ea/training-panes.txt)。

| 视口 | 主图 | 副图一净高 | 副图二净高 |
| --- | ---: | ---: | ---: |
| 656×665 | 193 | 82 | 83 |
| 697×665 | 193 | 82 | 83 |
| 360×740 | 209 | 88 | 89 |
| 390×844 | 261 | 114 | 115 |
| 977×665 | 225 | 96 | 97 |
| 1366×768 | 275 | 122 | 123 |

656×665 的顶部 38、工具栏 32、图表 452、交易区 143，合计 665。与样稿的主图 198、两张副图各 80 相比，实际主图少 5，两张副图分别多 2 和 3。仍满足主图至少 190、每张副图净高至少 80 的要求。交易区不需要向下翻页。

### 执行结果与发布兼容性

- [行情](release-evidence/fc4f1ea/training-quote.txt)、[工作台](release-evidence/fc4f1ea/training-workspace.txt)、[多图](release-evidence/fc4f1ea/training-panes.txt)、[共享图表](release-evidence/fc4f1ea/chart.txt)和[异常状态](release-evidence/fc4f1ea/chart-status.txt)均退出 0。训练页三个脚本输出与首代完全相同。对比 [656×665](evidence-be46aaf/review-656.png)、[指针移到历史根](evidence-be46aaf/review-hover.png)、[四图](evidence-be46aaf/review-four.png)、[手机](evidence-be46aaf/review-mobile.png)，新包生成的四张 PNG 均和首代截图逐字节一致。[比对记录](release-evidence/fc4f1ea/snapshots.txt)。
- [静态检查](release-evidence/fc4f1ea/lint.txt)通过，[自动化测试](release-evidence/fc4f1ea/unit.txt) 83/83，[生产配置构建及构建后测试](release-evidence/fc4f1ea/build.txt) 4/4。制品 `training-fc4f1ea.tar.gz` 的 SHA-256 为 `b7925ab3257b4efe675dc786e8ce8f9b04a0f51dea35b557972c7b42b4b566b3`。测试目录的 dist 解自同一包。包内 114 个文件与两份 dist 完全一致。5 个入口引用和 93 个 JS/CSS 引用存在，API 同源。详见[包校验](release-evidence/fc4f1ea/package.txt)。
- [光标和实例抽查](release-evidence/fc4f1ea/extras.txt)验证移动后 17.82 → 18.59 → 17.82。4→0→2 反复三轮均恢复两个图表，主实例保持不变，window、document、画布监听数分别为 25、23、92。指针移动未触发 API 或设置区间。单次副图滚轮缩放后主图同步一次，另等 12 帧没有追加。30 帧间隔中位数 16.6、16.9、16.7、16.6 ms，浏览器短时堆采样 56.8 MB。旧版图表仍可打开自定义委托。
- 对 `scripts/fund-rankings.browser.mjs`、`scripts/breadth.browser.mjs`、`scripts/market-overview-date.browser.mjs` 分别执行 `VITE_MARKET_BREADTH=true node --test <脚本>`，再用 false 重跑日期脚本。[资金榜](release-evidence/fc4f1ea/fund-rankings.txt) 11/11、[市场宽度](release-evidence/fc4f1ea/breadth.txt) 7/7、[显示宽度面板](release-evidence/fc4f1ea/market-overview-date.txt)和[隐藏面板](release-evidence/fc4f1ea/date-off.txt)各 10/10。覆盖独立翻页、切换类别、日期、旧请求晚到和手机视图。
- [本地演练](release-evidence/fc4f1ea/switch.txt)以发布记录中 887c01c 的 113 个文件和本次包模拟入口切换。先打开旧版学习页，切换资源后点击 K 线训练，仍能使用旧分包。深链刷新加载新分包，能看到两张副图。恢复旧入口并刷新后重新进入旧训练页面。无未捕获异常。

## 遗留风险及复验

- 需求及实现未变，基线因资金榜分页更新。两个提交按原顺序迁移，完整补丁相同。首代报告、回归证据与旧制品保留，[旧报告快照](release-evidence/accepted-be46aaf/test-report.md)中的相对链接以变更目录为基准。前次图表链接遮挡的复现及修复详见 [coding.md](coding.md)，本轮回归通过。
- 订单、训练接口及行情通过受控响应验证，未使用真实账户。旧标签演练在本机完成，未切换线上资源。手机采用 Chromium 模拟，未覆盖实体手机、Safari 和长时运行。正式切换仍须锁内复核生产基线和远端 dev，核实备份及回切授权。
