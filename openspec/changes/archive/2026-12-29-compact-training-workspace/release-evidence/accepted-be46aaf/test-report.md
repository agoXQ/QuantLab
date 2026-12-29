# K 线训练工作台测试报告

**结论**　`be46aaf` 的 6 条验收标准、13 个场景全部通过。推荐以这一版进行产品验收。未上线。

## 环境与版本

- 2026-12-29，活动训练页面。QuantLab-FE，分支 `codex/compact-training-workspace-1`，基线 `7e7b1b113ba36906cdb9e75a4e802af7a99b6e4a`，候选 `be46aafb608311418183bedfdba413f494e1f881`，Git tree `3d97146ed0c466a7848e39fab894f4b4bea0cf63`。
- 第 1 代绑定，按 `isolation.json` 从同一候选分别导出测试运行 3 和构建运行 4。导出摘要 `2044cc4854a53c23a2c9cfe95f116fb0cf5b512a0fd60ffd8a97025bd205a07e`。运行目录分别为 `/private/tmp/QuantLab-FE-compact-training-workspace-be46aaf-1229-test-3` 和 `/private/tmp/QuantLab-FE-compact-training-workspace-be46aaf-1229-build-4`。
- macOS、Node 26.9.0、npm 11.19.1、Vite 7.3.5、lightweight-charts 5.2.0、Playwright 1.61.0、Chromium 149.0.7827.55。各目录独立运行 `npm ci --offline --no-audit --no-fund`。两份 package-lock.json 的 SHA-256 均为 `5dd20627e415b9f4afd6d4607321c54995f281bb6ff84400a1e5a67a2f7b831c`。
- 真实前端组件，模拟训练、历史与附加行情响应。独立浏览器上下文，DPR 1、2，100% 缩放，模拟鼠标和触屏。没有连接生产账户。尺寸单位为 CSS px。

## AC、场景、命令、预期、实测、结论与证据

### 复测入口

测试目录执行 `npm run dev -- --host 127.0.0.1 --port 5297 --strictPort`，训练脚本使用 `TRAINING_URL=http://127.0.0.1:5297`。图表截图由 `TRAINING_SCREEN=/private/tmp/ql-be46aaf-chart-` 指定输出前缀。

| 入口 | 执行命令 |
| --- | --- |
| 行情 | `node scripts/training-quote.browser.cjs` |
| 工作台 | `node scripts/training-workspace.browser.cjs` |
| 多图 | `node scripts/training-panes.browser.cjs`，包含 history、sync、resize、recovery、overflow 和六视口矩阵 |
| 共享图表 | `node scripts/chart.browser.mjs` 和 `node scripts/chart-status.browser.mjs` |
| 单测与静态检查 | 将运行 4 的制品解到运行 3 的 dist 后执行 `node --test scripts/*.test.mjs`，另运行 `npm run lint` |
| 构建 | 运行 4 执行 `npm run build`，包括 TypeScript、Vite 及 `node scripts/forward.browser.mjs --dist`。制品命令 `tar -czf training-be46aaf.tar.gz -C dist .` |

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

两种组合分别为 VOL＋ATR 和 VOL＋MACD。在默认字号、浮层关闭时，两种组合均无需滚动。时间轴均为 28。以下净高按测试脚本取实际绘图区域，去掉标题和上下留白。详见[面板实测](evidence-be46aaf/panes.txt)。

| 视口 | 主图 | 副图一净高 | 副图二净高 |
| --- | ---: | ---: | ---: |
| 656×665 | 193 | 82 | 83 |
| 697×665 | 193 | 82 | 83 |
| 360×740 | 209 | 88 | 89 |
| 390×844 | 261 | 114 | 115 |
| 977×665 | 225 | 96 | 97 |
| 1366×768 | 275 | 122 | 123 |

656×665 的顶部 38、工具栏 32、图表 452、交易区 143，合计 665。与样稿的主图 198、两张副图各 80 相比，实际主图少 5，两张副图分别多 2 和 3。仍满足主图至少 190、每张副图净高至少 80 的要求。交易区不需要向下翻页。

### 各入口执行结果

- [行情](evidence-be46aaf/quotes.txt)、[工作台](evidence-be46aaf/workspace.txt)、[多图](evidence-be46aaf/panes.txt)、[共享图表](evidence-be46aaf/chart.txt)、[图表状态](evidence-be46aaf/chart-status.txt) 五个浏览器入口均退出 0。
- [Node 测试](evidence-be46aaf/unit.txt) 83 项通过，失败、跳过、取消均为 0。[ESLint](evidence-be46aaf/lint.txt) 退出 0。[构建](evidence-be46aaf/build.txt) 通过，构建后 4 项浏览器检查全部通过。两轮导出均使用锁文件离线安装，未引入新依赖。
- 在真实组件上另做[滚轮和监听器观测](evidence-be46aaf/wheel.txt)。在 656×665 依次切换 4→0→2 共三轮。初始和每轮回到双图时均为两个实例，主图实例相同。Chromium 调试协议测得 window、document、画布子树监听数分别保持 25、23、92。每轮移动指针触发的 API 请求与区间设置均为 0。副图滚轮缩放一次，主图 setVisibleLogicalRange 写入 1 次，副图 0 次，再等待 12 帧没有追加写入。补载用例独立断言请求次数为 1。
- [附加抽查](evidence-be46aaf/legacy.txt) 每轮取 30 帧，帧间隔中位数 16.5、16.7、16.9、16.8 ms，浏览器粗粒度堆采样约 53.5 MB。启用旧版图表后只显示一个主实例，可打开自定义委托。此观察限本机短时运行。
- 构建运行 4 的 `training-be46aaf.tar.gz` SHA-256 为 `6009d33f2c803159458e83b0b07512a0126c1e8583d45f35686a124a2881fd81`。测试运行 3 的 dist 直接解自该文件。只读验收页使用运行 4 的静态资产，独立模拟服务仅提供查看所需响应，拒绝写入。验收脚本已验证 17.82 → 18.59 → 17.82，四图可到达末图，无页面异常。截图见[默认双图](evidence-be46aaf/review-656.png)、[光标联动](evidence-be46aaf/review-hover.png)、[第三和第四张](evidence-be46aaf/review-four.png)、[手机](evidence-be46aaf/review-mobile.png)。另附 [MACD](evidence-be46aaf/chart-656-macd.png) 和[宽屏](evidence-be46aaf/chart-1366-atr.png) 测试截图。

## 遗留风险及复验

- 运行 1 和 2 对应的 `8ea0137` 在主图空行保留来源链接，挡住下方指标。对比[原遮挡](evidence-be46aaf/rejected-8ea0137.png)和[本次复测](evidence-be46aaf/chart-656-atr.png)。修复仅影响活动训练，来源链接保留在指标菜单中。遮挡断言、曲线极值检查和四图人工读图均通过。
- 开发时直接跑全套 Node 测试曾因缺 dist 返回 404，按同版本制品恢复后重测通过。旧图表抽查首次使用精确按钮名被图标干扰，修改临时脚本选择器复测通过。两者均为测试环境问题，未记入产品失败断言。
- 训练和订单使用受控数据，委托验证覆盖请求体和失败恢复。未接入生产账户、未进行真实委托。触屏用 Chromium 模拟，未覆盖实体手机、Safari 和长时间运行。手机长读数按可用空间横向查看。产品验收与发布授权待用户决定。
