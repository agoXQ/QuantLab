# QuantLab 第二轮网页反馈 · 正式复测报告 v2

2026-12-30 · 上海时间 · **通过，待用户验收** · [PRD 与单项补充](prd.md) · [发布与回滚方案 v2](release.md)

**建议验收前端 `246c9551`。** 原 PRD 44/44 通过，另行确认的四副图修复通过。股票目录原生回归由 35/36 恢复至 36/36。未发布的股票目录改版在独立副本验证 27/27，交付包仍沿用生产的列表入口。没有生产写入或发布。

## 环境与版本

| 核对项 | 实测 |
| --- | --- |
| 生产与远端 | 现网为第 03 批恢复站点，入口对应 `926455abf8874c4606466f4b774c7cb6608ce57d`，前端 dev 相同。股票目录第 04 批未写入，此后任务暂停。22:41 与 22:54 的主站全量快照相符 |
| 交付候选 | QuantLab-FE `246c95518a66d9568f3b8a589d6cc3a20efabb9e`，Git 树 `b5e7a6843cd1602820e0b9478c0069aa5dded10e`，完整差异 SHA-256 `682d4444e9a24d8332ed99b48df687e71e7e2d82633ce8953d249044adaac08d` |
| 来源与边界 | `a13736ab`、`a5b3acb0`、`246c9551` 三笔线性提交，39 个路径。末笔只改 `ChartWorkspace.tsx` 和 `stockQuotePanel.css`。新目录入口、交易所筛选、后端及管理后台均未纳入 |
| 运行环境 | macOS arm64，Node 26.9.0，npm 11.19.1，Vite 7.3.5，Chromium 149.0.7827.55。本机浏览器与可控响应，证券查询另用隔离的真实网关、Market 和 PostgreSQL 16.16 |
| 隔离导出 | [运行 5 测试、运行 6 构建](isolation.json)。均为第 1 代同一提交，初始 434 文件逐一相同。测试目录源文件未变，构建仅更新编译缓存。依赖锁摘要 `5dd20627e415b9f4afd6d4607321c54995f281bb6ff84400a1e5a67a2f7b831c` |
| 交付包 | `quantlab-fe-246c9551.tar.gz`，1,385,134 字节，SHA-256 `4fd9063e538d1496aaa5669f3fb0a37075d387d605ad54192958e66f3b1b556a`。两份独立 dist 与包内 [118 个静态文件](evidence/retest/final/web.sha256)逐项一致 |

[现场与基线](evidence/retest/baseline.txt) · [最终导出、原包及再次核验](evidence/retest/final/artifacts.txt) · [脚本、运行命令及日志索引](evidence/retest/final/commands.md) · [首份已验收报告](test-report-v1.md)

## AC、场景、命令、预期、实测、结论与证据

### 先失败、后修复

1. **原候选**　运行 3 和 4 在 `a5b3acb0` 上独立执行。[股票回归](evidence/retest/first/stocks.log)第 2.1 条失败。1366×768 下从一张切到四张副图，滚到底并悬停早期 K 线，缺失提示新增一行，滚动区域又多出 25 像素。[测量](evidence/retest/first/panels-red.log)显示页脚下沿为 779.97，容器下沿为 760，500 ms 后偏差仍为 19.97 像素。[单例重跑](evidence/retest/first/panels-repeat.log)三次均失败，[生产源版本](evidence/retest/first/panels-base.log)也复现。循环外层退出 0 只说明采样结束，三次子进程均为 1。
2. **限定修复**　按用户决定，仅复用股票目录开发版两个图表文件中的提示修复。提示随缺失的副图读数显示，非行情视图保持原路径。未改动原断言。见[修复记录](coding.md)及[定向测试](evidence/retest/first/panels-green.log)。
3. **AC-7.1 通过**　运行 5 的[原始用例](evidence/retest/final/stocks.log)、[独立测量](evidence/retest/final/panels.log)和运行 6 的[实包浏览器验证](evidence/retest/final/panels-dist.log)均通过。提示出现后页脚下沿为 755.17，距容器底部向内 4.83 像素，滚动余量为 0，500 ms 后稳定，满足原 1 像素容差。[查看四副图实测截图](evidence/retest/final/panels-1366.png)

### 最终候选测试汇总

| 层级 | 结果 | 核验重点 |
| --- | --- | --- |
| PRD v1 | **44/44** | 榜单与统计 8、训练 8、列表 11、回测与公式 9、版本 4、404 返回 4。补充 AC-7.1 单独统计 |
| 编译与单元 | [检查与单元](evidence/retest/final/static.log) 113/113，[构建自检](evidence/retest/final/build.log) 4/4 | 离线安装、ESLint、TypeScript、Vite 均完成。公式 3 项及股票 [25 项](evidence/retest/final/sunit.log)与全量单元有重合 |
| 浏览器 | [主套件](evidence/retest/final/web.log) 79/79，[跨页](evidence/retest/final/cross.log)通过 | 五档宽度及编辑流程，另跑 23 项训练分支、两类列表身份切换、口径与版本等补测，见逐项矩阵 |
| 交付包中的股票目录 | [原生回归](evidence/retest/final/stocks.log) 36/36，[实包补测](evidence/retest/final/legacy.log) 2/2 | 桌面和触屏直达与刷新，手动选中第二只、下一只、刷新详情和返回，原日期和关键词保留。包含 5,266 行[本地证券联调](evidence/retest/final/market-5266.log)，第 317 和 586 页请求各执行两条 SQL |
| 相邻功能 | [行情日期、返回和资金](evidence/retest/final/adjacent.log) 39/39，[宽度开关](evidence/retest/final/breadth.log) 7+1 项通过 | 未更改生产开关或数据 |
| 双向页面兼容 | [2/2](evidence/retest/final/tabs.log) | 已打开的页面在模拟切换及回切后均能加载策略列表分包，刷新后获得目标入口 |

### 未上线股票目录的独立试合

[27 个场景逐项实测](evidence/retest/joint/summary.md)均通过，覆盖入口 4、宽窄布局 3、交互及返回 6、异常与恢复 7、交易所与自选 7。试合测试包含 127 项浏览器回归、2 个视口、5 项专项补测、16 项后端测试和 24 条 HTTP 断言。两条实库用例均已注册并执行。

该副本使用 `246c9551`，另加 `2958332f` 中未包含的 24 个路径和隔离后端 `921a0dd1`。两个已完全相同的图表文件没有重复应用。试合副本无发布包，不能据此认定股票目录新版已上线，也不能据此替代将来新生产基线上的验证。

### 原 PRD 44 个场景

[操作与完整预期](evidence/retest/expectations.md)在本次执行前已固定。以下仅统计修复后的运行 5、6。两类列表分别验证共用条件 25～27，场景不重复计数。各行最后一栏链接至[命令索引](evidence/retest/final/commands.md)同名日志。

| 编号 | 验收场景 | 通过条件 | 本次观察 | 结果与证据 |
| --- | --- | --- | --- | --- |
| 01 | AC-10.1 · 同一行对照回撤与收益 | 回撤无符号，收益保留正号，切周期更新 | 回撤显示中性 14.60%，收益保留 +9.20%，切换周期后回撤更新。 | 通过 · [g1](evidence/retest/final/g1.log)、[web](evidence/retest/final/web.log) |
| 02 | AC-10.1 · 训练榜的回撤与零值 | 回撤用幅度，收益单位不变 | 训练榜回撤 14.60% 和 0.00% 均无盈亏色，+36.00 和 +1.20% 的单位正确。 | 通过 · [g1](evidence/retest/final/g1.log)、[web](evidence/retest/final/web.log) |
| 03 | AC-10.1 · 零值与不可用值 | 省略零与有效零相同，错误或缺记录占位 | 显式零和协议省略零都显示中性零，无效值及缺记录显示破折号。 | 通过 · [g1](evidence/retest/final/g1.log)、[web](evidence/retest/final/web.log) |
| 04 | AC-10.2 · 全部亏损 | 全亏时最佳、最差也为负 | 全亏样本显示红色 -5.00 和 -20.00，标的与日期分别对应原记录。 | 通过 · [g1](evidence/retest/final/g1.log)、[web](evidence/retest/final/web.log) |
| 05 | AC-10.2 · 全部盈利 | 最差仍可为正，保留金额和比例 | 全盈样本显示绿色 +8.00 和 +3.00，最差单局未误标为亏损。 | 通过 · [g1](evidence/retest/final/g1.log)、[web](evidence/retest/final/web.log) |
| 06 | AC-10.2 · 持平及无记录 | 舍入零无方向，无记录不补零 | 舍入后金额和比例均为无符号零，空账号两项均为破折号。 | 通过 · [g1](evidence/retest/final/g1.log)、[web](evidence/retest/final/web.log) |
| 07 | AC-10.3 · 逐个切换五个子榜 | 固定周期，标题对应所选榜单 | 固定周期 6，切换五次所得评分列与请求类型 1、2、3、4、6 逐次对应。 | 通过 · [g1](evidence/retest/final/g1.log)、[web](evidence/retest/final/web.log) |
| 08 | AC-10.3 · 分数与比例同时出现 | 分数和比例单位不同，排序保留 | 85.4 与 14.60% 分列，默认排名及手动排序均保留。 | 通过 · [g1](evidence/retest/final/g1.log)、[web](evidence/retest/final/web.log) |
| 09 | AC-8.1 · 开盘买入后仍在当天 | 开盘买入仅到当日收盘 | 第 1 天开盘买入后进入当日收盘，下一步显示第 2 天开盘。 | 通过 · [g2flows](evidence/retest/final/g2flows.log)、[g2](evidence/retest/final/g2.log) |
| 10 | AC-8.1 · 收盘进入下一日 | 观望不委托，下单只提交一次 | 收盘观望只推进一次，有委托时先提交一次再推进一次，行情随阶段切换。 | 通过 · [g2flows](evidence/retest/final/g2flows.log)、[g2](evidence/retest/final/g2.log) |
| 11 | AC-8.1 · 最后一日与终局 | 末日收盘指向结算，不出现第 31 天 | 第 30 天收盘指向本局结算，正常、提前结束和破产均进入结果页。 | 通过 · [g2flows](evidence/retest/final/g2flows.log)、[g2](evidence/retest/final/g2.log) |
| 12 | AC-8.1 · 紧凑窗口可决策 | 三档窗口两个阶段均可读可操作 | 三档窗口各测开盘和收盘，双副图下六个控制和七个信息项可用，布局未溢出。 | 通过 · [g2flows](evidence/retest/final/g2flows.log)、[g2](evidence/retest/final/g2.log) |
| 13 | AC-8.2 · 受理待成交 | 限价受理与成交分开，防重复提交 | 限价单受理后显示待成交，连点没有重复下单。 | 通过 · [g2flows](evidence/retest/final/g2flows.log)、[g2](evidence/retest/final/g2.log) |
| 14 | AC-8.2 · 拒单或撤单 | 拒单、撤单不额外推进 | 拒单停留在原阶段，成功撤单只发生一次取消，不额外推进。 | 通过 · [g2flows](evidence/retest/final/g2flows.log)、[g2](evidence/retest/final/g2.log) |
| 15 | AC-8.2 · 已受理但尚未推进 | 已受理且未推进，只补推进 | 恢复路径只有一次委托，首次推进失败后仅补推进。 | 通过 · [g2flows](evidence/retest/final/g2flows.log)、[g2](evidence/retest/final/g2.log) |
| 16 | AC-8.2 · 进度未确认 | 核对前禁止重发，刷新只读 | 刷新分别覆盖已经推进、未推进和仍未知。无法确认时没有重复委托。 | 通过 · [g2flows](evidence/retest/final/g2flows.log)、[g2](evidence/retest/final/g2.log) |
| 17 | AC-4.4 · 个人库确实为空 | 空库只给有效新建入口 | 首次为空、空白关键词和删除最后一条均显示个人库提示，新建只开一个编辑器。 | 通过 · [g3](evidence/retest/final/g3.log) |
| 18 | AC-4.4 · 公式广场为空 | 公开库与示例均为空才报空 | 公开和示例均空时显示广场提示，不显示个人新建引导。 | 通过 · [g3](evidence/retest/final/g3.log) |
| 19 | AC-4.4 · 筛选无匹配并清空 | 筛选无匹配可清除并回原来源首页 | 个人库与广场分别测试关键词、类型及组合，清空后均回当前来源第 1 页。 | 通过 · [g3](evidence/retest/final/g3.log) |
| 20 | AC-4.4 · 保留暂存与示例 | 保留可用暂存与示例，来源不串 | 云端为空时仍显示符合条件的本地暂存或示例，两个来源相互隔离。 | 通过 · [g3](evidence/retest/final/g3.log) |
| 21 | AC-4.4 · 删除末页唯一一条 | 删除后回最近有效页，不闪空 | 删除筛选结果第三页的唯一记录后回第二页。未闪空，刷新失败重试未二次删除。 | 通过 · [g3](evidence/retest/final/g3.log) |
| 22 | AC-4.5 · 尚未完成训练 | 无条件零条仍可创建训练 | 无训练记录时显示完成训练后复盘的提示，保留训练入口。 | 通过 · [g3](evidence/retest/final/g3.log) |
| 23 | AC-4.5 · 已查询但没有匹配记录 | 四类筛选均可重置 | 各筛选条件返回零项时可重置，恢复第一页和正确总数。 | 通过 · [g3](evidence/retest/final/g3.log) |
| 24 | AC-4.5 · 条件尚未提交 | 只认已提交的有效条件 | 只编辑未提交时沿用已查询状态，仅空格与默认选项按无条件处理。 | 通过 · [g3](evidence/retest/final/g3.log) |
| 25 | AC-4.6 · 等待与迟到响应 | 旧响应不覆盖当前列表与数量 | 两类列表都在等待时清除不适用的空提示，迟到数据没有覆盖新查询。 | 通过 · [g3](evidence/retest/final/g3.log) |
| 26 | AC-4.6 · 查询失败后重试 | 保留条件、标清失败来源，定向重试 | 仅重试失败来源，保留筛选条件和匹配内容，未把旧结果误报为已更新。 | 通过 · [g3](evidence/retest/final/g3.log) |
| 27 | AC-4.6 · 登录失效或无权 | 退出、换号、拒绝访问均隔离私有数据 | 两页均覆盖退出、换号和拒绝访问。未残留旧账号条目、编辑器或详情。 | 通过 · [g3](evidence/retest/final/g3.log) |
| 28 | AC-12.1 · 当前与历史任务状态 | 七种任务值跨页同义，操作不变 | 七种任务状态在多入口保持一致，历史 SUCCESS 按完成处理，操作权限与状态一致。 | 通过 · [g4](evidence/retest/final/g4.log) |
| 29 | AC-12.1 · 委托成交与信号 | 买卖方向和订单状态独立 | 买卖方向与订单状态分列，两种取消拼法均正确，成交记录使用实成数量。 | 通过 · [g4](evidence/retest/final/g4.log) |
| 30 | AC-12.1 · 未知与缺失状态 | 未知可查，缺值占位，不推断方向 | 未知状态和方向保留原值可核对，缺值使用破折号，未额外开放操作。 | 通过 · [g4](evidence/retest/final/g4.log) |
| 31 | AC-12.2 · 分批交易 | 批次不作股数 | 两种空格写法均识别第 1 批，后续加减仓的批次没有被当成股数。 | 通过 · [g4](evidence/retest/final/g4.log) |
| 32 | AC-12.2 · 动作与目标股数 | 动作、目标和实成数量分别显示 | 调仓目标 100 股、委托 90 股与成交 73 股独立显示，清仓及换股语义正确。 | 通过 · [g4](evidence/retest/final/g4.log) |
| 33 | AC-12.2 · 非交易与原文 | 已知原因翻译，原文及未知可辨 | 四种非交易原因获得对应中文说明，中文和自由文本保留，未知协议码可查看。 | 通过 · [g4](evidence/retest/final/g4.log) |
| 34 | AC-12.3 · 同一函数多次出现 | 重复 MA 只列一种 | 两个 MA 调用只列一种函数，公式库与策略规则入口一致。 | 通过 · [g4](evidence/retest/final/g4.log) |
| 35 | AC-12.3 · 多种与零种函数 | 多种、零种与错误分开 | MA 与 REF 计两种，无函数计零，语法错误不报成功，口径切换会撤下旧摘要。 | 通过 · [g4](evidence/retest/final/g4.log) |
| 36 | AC-12.3 · 公式类别与变量 | 四种类别、未知类别及标识正确 | 四类已知类别正确显示，未知值可查看，变量与周期保留。 | 通过 · [g4](evidence/retest/final/g4.log) |
| 37 | AC-12.4 · 数字版本只出现一个前缀 | 数字只加一个 v，策略名不变 | 数字 1、v1、V1、vv1 均为 v1，v12 和含 v 的策略名不误改。 | 通过 · [g5](evidence/retest/final/g5.log) |
| 38 | AC-12.4 · 跨页保持选中版本 | 版本行保留 v1，顶部仍用最新版 | 行级跳转使用 ID 12，顶部快捷入口保持 ID 24。组合提交为 (7,12)、(8,33)。 | 通过 · [g5](evidence/retest/final/g5.log)、[web](evidence/retest/final/web.log)、[cross](evidence/retest/final/cross.log) |
| 39 | AC-12.4 · 缺失编号与自定义名称 | 记录 ID、无标识、自定义名称不混用 | 只有 ID 时显示版本 #42，完全缺失用破折号，自定义 value-A 原样保留。 | 通过 · [g5](evidence/retest/final/g5.log) |
| 40 | AC-12.4 · 不可用与受限版本 | 失效及受限入口不泄露或自动提交 | 失效版本要求重新选择，受限版本不泄露源码，不借用其他策略的版本。 | 通过 · [web](evidence/retest/final/web.log) |
| 41 | AC-15.1 · 桌面与窄屏可读 | 四档首屏完整，三处文字均 ≥ 4.5∶1 | 四档宽度首屏均可读。标题、说明、按钮对比度分别为 16.38、10.06、8.64 比 1。 | 通过 · [web](evidence/retest/final/web.log) |
| 42 | AC-15.1 · 访客键盘返回 | 访客键盘操作只返回一次 | 320 与 1366 宽度均可见 3px 焦点，访客按 Enter 返回公开首页。 | 通过 · [g6](evidence/retest/final/g6.log)、[web](evidence/retest/final/web.log) |
| 43 | AC-15.1 · 登录用户触屏返回 | 登录用户触屏返回保留会话 | 登录态触屏返回后抵达工作台并保留会话。 | 通过 · [web](evidence/retest/final/web.log) |
| 44 | AC-15.1 · 有效路由仍由原页面处理 | 有效路由自行处理资源错误或登录 | 有效帖子缺失和访客访问训练页仍由资源页与登录流程处理。 | 通过 · [web](evidence/retest/final/web.log) |

[训练窄屏开盘](evidence/retest/final/final-phase-390-open.png) · [紧凑窗口收盘](evidence/retest/final/final-phase-656-close.png) · [404 键盘焦点](evidence/retest/final/focus-320.png)

## 遗留风险及复验

- 最终范围内无失败、阻塞或未执行项。以上统计存在覆盖重叠，不能相加作为场景总数。原先失败的版本、实测和环境问题均保留在[首次复测记录](evidence/retest/artifacts.txt)和[运行说明](evidence/retest/final/commands.md)。
- 浏览器采用本机数据与视口模拟。未使用真实交易、生产业务写入或真实手机。跨页脚本使用本机 Chrome。线上仅对入口、健康和公开接口做只读核对。生产切链、备份恢复和发布后冒烟仍待另行授权。
- 预览、临时服务与独立数据库已停止，未重启共享 Docker。若其他任务先变更生产或远端基线，停止使用本次包，重新整合、复验和确认。本次报告只提交验收，不代表已获准发布。
