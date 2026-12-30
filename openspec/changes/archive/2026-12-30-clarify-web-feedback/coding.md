# 第二轮网页反馈改进 · 开发记录

2026-12-30　[PRD v1](prd.md) · [TD v1](design.md) · [任务清单](tasks.md) · [交接与评审](review.md)

## 实现版本与范围

QuantLab-FE 第 1 代工作树完成 10 项任务，覆盖 G1～G6 的 13 条要求。只调整前端显示、列表反馈及相关测试，沿用原有算法、接口、权限、交易流程和依赖。QuantLab 仅维护变更文档。以下为本地开发回归，44 个具名场景留给正式 Test 逐项判定。

| 来源 | 已核对的值 |
| --- | --- |
| 分支 | `codex/clarify-web-feedback-1` |
| 基线 | `926455abf8874c4606466f4b774c7cb6608ce57d` |
| 本地候选 | `a5b3acb09cab7dcda47e3513799ea5b580cbedcf` |
| Git 树 | `e4e2c90bc51f5960c05035cd91551bd8ed4dc0db` |
| 完整差异 SHA-256 | `db9e5f5bf4429b51d7cdc4f78939aae79d89286aafd053fb01a264c2dedd667c` |

从干净基线开始，首个提交 `a13736ab` 完成应用与相关测试。复核中发现组合下拉框的点击时序会导致用例超时，追加测试提交 `a5b3acb0`，只改 `scripts/unified.browser.mjs`。核对两个提交的完整差异、`candidate --action inspect` 与 `git diff --no-ext-diff --no-textconv --binary --full-index 926455ab HEAD` 一致。20 个前端源文件和 17 个测试文件，未混入其他分支、依赖清单或流程工具改动。工作树仅忽略本地 `node_modules/`，未推送。

## 任务、AC、测试路径与 Red / Green / Refactor 证据

每行先记录旧实现违反的断言，再记录改动及整理后通过的回归。脚本均在前端仓库 `scripts/` 下。AC-4.6 对两种列表分别验证。

| 任务 | 需求 | 失败断言 | 最小实现 | 整理与回归 |
| --- | --- | --- | --- | --- |
| 1.1 | AC-10.1、AC-10.3 | `metric-display.browser.mjs ranking-metrics` 的策略最大回撤实际为 `+14.60%`，期望 `14.60%`。 | 两榜回撤改用中性幅度，按当前策略选项取评分标题。零值按字段是否允许省略处理，原收益和排序不变。 | `metric-display.test.mjs` 和榜单浏览器用例通过。复测五种评分、收益与回撤、周期切换、手动排序、零局和负最佳。 |
| 1.2 | AC-10.2 | `metric-display.browser.mjs personal-metrics` 期望“最差单局”，实际仍为“最大亏损”。首轮样本 −5 元为绿色。 | 两项沿用概览记录，按金额和比例各自的显示精度计算颜色。`ProfitValue` 复用原 `MetricValue`，没有改动其他指标的默认样式。 | 浏览器分别验证全亏、全盈、±0.004 舍入零、缺记录及标的日期。测试中的累计收益排序定位限定为表头，避开 Ant Design 隐藏的测量行。 |
| 2.1 | AC-8.1、AC-8.2 | `training-workspace.browser.cjs --feedback` 首日买入后只见“委托成功后自动进入次日开盘 · 买入已计费用”，未说明当前第 1 天收盘。 | 在现有训练会话工具中派生阶段、当日及下一步。复用恢复锁与订单状态，核对数字和字符串阶段，明确待成交。 | 阶段单测、三窗口反馈、原工作区和光标回归通过。覆盖撤单、已推进丢响应、只补推进及刷新。双副图 14 组通过，656×665 主图 193，副图净高 82 和 83 CSS 像素。四副图诊断见下。 |
| 3.1 | AC-4.4、AC-4.6 | `formula-library-state.browser.mjs` 首次 7 个断言失败。空库误报无匹配，示例/目录失败仍报空，拒绝访问后仍见缓存及本机条目。 | 公式库按账号、来源、已提交条件、可见条目与分页决定提示。只在数据完整时纠正页码，重试不重复删除。 | 该脚本 12 项通过，包含离线、部分失败、删除末页、身份切换和 401/403。保留原有唯一新建入口及草稿。 |
| 3.2 | AC-4.5、AC-4.6 | `training-records.browser.mjs training-filter training-failure` 筛选无匹配误报从未训练，503 后表格展示 1 行概览，期望 0 行。越界补测另发现回到前页仍显示缓存旧总数。 | 账号隔离、按提交值筛选，记录不再用概览回填。用原 LoadState 反馈读取状态，越界只让目标页缓存失效。 | 该脚本 7 项通过，覆盖四类条件、未提交编辑、重置、迟到、缓存失败、权限和越界。页序 1 → 2 → 1，恢复总数为 1。 |
| 4.1 | AC-12.1 | `research-language.browser.mjs task-labels order-labels` 详情仍显示 `COMPLETED`、`BUY` 和 `FILLED`。补测发现数字型未知值触发 `.trim` 类型错误。 | 统一任务、订单、方向及信号的名称，未知值用中性中文并保留原码。历史成功状态不再显示等待，不扩充操作资格。 | 标签单测、详情、策略、编辑器和历史回归通过。追加 `task-status-actions` 校验 8 种状态和原操作。普通成交无方向不做推断。 |
| 4.2 | AC-12.2 | `research-language.browser.mjs order-reasons` 的成交 80 股行仍显示 `entry: 1`。`backtest-labels.test.mjs` 先有 2/4 项失败，`add:2 target=100` 未区分批次与目标。 | 仅翻译已知动作和协议格式，批次及目标股数分别处理。自由文本保留，日志显示原来已有的成交方向及数量。 | 详情与编辑器核对第 1 批建仓、第 2 批加仓和目标 100 股。回归空值、原文、跳过原因及合法/非法后缀。 |
| 4.3 | AC-12.3 | `research-language.browser.mjs formula-explain rule-explain` 两项均显示 `FILTER` 和“调用 1 个函数”，未说明 MA 的种类数。 | 两个入口共用 FormulaExplainPanel，按已返回的函数名称去重，保留变量、周期、无效公式错误及仅有旧摘要的兼容分支。 | 两个入口均核对单种、多种、零种、未知类别和旧摘要，未增加计算或改动公式。 |
| 5.1 | AC-12.4 | `strategy-version.browser.mjs` 详情实得 `vv1`，期望 `v1`。只有记录 ID 时未显示“版本 #12”。数字型组合候选触发字符串判断异常。 | 在 `hub.ts` 统一数字标签。按来源与允许查看的 ID 匹配，原链接、组合成员和提交仍使用实际 ID。 | `unified.test.mjs` 8 项通过，版本脚本 3 项和策略入口脚本 7 项通过。覆盖异源、受限、无编号、自定义和旧版行跳转。 |
| 6.1 | AC-15.1 | `not-found.browser.mjs` 4 项中 1 项失败，首轮说明与按钮对比度分别为 1.08 和 2.92，低于 4.5。 | 仅调整未匹配页的背景、留白、排布和按钮配色。保留首页路由及授权分流。 | 4 项通过。四档视口的标题、说明、按钮对比度分别为 16.38、10.06、8.64。键盘、触屏、业务资源缺失及受保护路由均通过。 |

### 重现任务断言

在本机 Vite 开发服务上使用模拟接口。下列为按任务定位的入口，直接运行同一脚本可一次验证其中多个断言。失败观察取自各任务实现前的相应测试版本。

```sh
export QUANTLAB_BROWSER_URL=http://127.0.0.1:5297
export TRAINING_URL=http://127.0.0.1:5297
node scripts/metric-display.browser.mjs
node scripts/training-workspace.browser.cjs --feedback
node scripts/formula-library-state.browser.mjs
node scripts/training-records.browser.mjs training-filter training-failure
node scripts/research-language.browser.mjs task-labels order-labels
node --test scripts/backtest-labels.test.mjs
node scripts/research-language.browser.mjs order-reasons
node scripts/research-language.browser.mjs formula-explain rule-explain
node scripts/strategy-version.browser.mjs
node scripts/not-found.browser.mjs
```

## 候选复核与实际命令

Node v26.9.0、npm 11.19.1、Playwright Chromium。本地使用可控响应，未配置工作台的可选真实网关，未连接生产环境。两次提交分别在全新的临时目录解包 `git archive HEAD`，按锁文件离线安装。79 项浏览器和训练回归使用 `a13736ab` 的代码与预览。`a5b3acb0` 仅补强导航测试，重跑检查和构建后用 `diff -qr` 核实两份 dist 逐文件相同。以下三组输出分别保存，重叠覆盖不相加。

| 环境 | 结果 | 可核对的输出 |
| --- | --- | --- |
| 提交快照 | ESLint、TypeScript、Vite 构建通过。构建自带 4/4，Node 测试 113/113，0 跳过。 | [构建与 Node](evidence/coding/build-node.txt) |
| 构建预览 5295 | 专项、加载、兼容、工作台等 79/79，0 跳过。其中诊断脚本自行启动 Vite。训练阶段反馈另通过 656、390、1366 三档宽度。 | [浏览器回归](evidence/coding/browser.txt) |
| 已提交源码 5297 | 训练工作区、交易反馈、光标、多图、恢复和导航通过。最终导航脚本覆盖 360、390、768、1366、1440。 | [训练和导航](evidence/coding/training.txt) |

```sh
# 快照内执行，构建后才具备 forward 测试需要的静态文件
npm ci --offline --no-fund --no-audit && npm run lint && npm run build && node --test scripts/*.test.mjs
# 另一个终端在快照内启动 node_modules/.bin/vite preview --host 127.0.0.1 --port 5295 --strictPort
QUANTLAB_BROWSER_URL=http://127.0.0.1:5295 node --test --test-concurrency=1 scripts/{loading,formula-library-state,not-found,training-records,research-language,metric-display,strategy-entry,strategy-version,formula-profile,diagnostics,workbench}.browser.mjs
TRAINING_URL=http://127.0.0.1:5295 node scripts/training-workspace.browser.cjs --feedback

# 前端工作树的 Vite 开发服务监听 127.0.0.1:5297
export TRAINING_URL=http://127.0.0.1:5297 TEST_URL=http://127.0.0.1:5297
node scripts/training-workspace.browser.cjs --feedback
node scripts/training-workspace.browser.cjs
node scripts/training-workspace.browser.cjs --desktop
node scripts/training-quote.browser.cjs
node scripts/training-panes.browser.cjs
node scripts/unified.browser.mjs
TEST_URL=http://127.0.0.1:5295 node scripts/unified.browser.mjs
```

### 排查记录与验证边界

- 首次 Node 回归 109/111。数字未知状态触发的异常已由 4.1 修复并补断言。另一处因缺少构建输出失败，调整检查顺序后全量通过。
- 开发服务上的加载相关组合最初 39/42。`welcome`、`navigation`、`chunk-retry` 拦截打包文件，转到构建预览后 54/54，最终随 79 项重跑。反过来，图表脚本通过 `TrainingKLineChart.tsx` 注入测试句柄，构建预览中无法读取 `testChart.timeScale`。包含该脚本的命令在此中止，改用开发服务从头跑完。两种环境的限制均未记作行为失败证据。
- 在原基线也复现了工作台 5 处超时及公式兼容脚本旧入口超时。按当前页面更新报告样本、选择器、套用步骤及诊断的中文预期。旧公式修复后重新载入并核对保存内容，再验证新建。尚未专项模拟保存结束前快速连续打开两个弹窗。
- 360 像素四副图用例在基线与改动版均复现到达底部后立即点击未回顶。触摸惯性尚未停止，首次点击可能只会停止滚动。脚本改等原生 `scrollend`，保留原滚动位置及选中项断言，未改图表业务逻辑。`node scripts/training-panes.browser.cjs overflow` 连跑两次及全套均通过。验证覆盖滚动结束后的点击。
- 跨页脚本 `unified.browser.mjs` 最初通过，随后在源码和构建预览均复现第二个组合选项点击超时。事件记录显示下拉框进入动画尚未结束时，虚拟列表已滚动，目标选项被移除。调整为只点击展开动画结束后可见的准确标签，并在原权重断言外核对成员和版本。构建预览中的独立保存操作连续三轮均为策略 1 / 版本 11、策略 2 / 版本 12，各 500000。完整路径在源码与构建预览复跑通过。输出中保留改动前失败记录及修正后结果。
- 保留 npm 安装脚本提示、Node 实验特性和开发模式 Ant Design 的 `Space.direction`、`useForm` 警告。未改变依赖或全局样式。

## 交接

代码基于上述本地提交。正式 Test 应从已复核的同一候选分别导出测试目录与构建目录，逐项检查 8、8、11、9、4、4 个具名场景。本次临时构建不作为验收或发布制品。

## 2026-12-30 · 复测回退与任务 7.1

- AC-7.1 对应 stock-sidebar 既有 2.1 用例。运行 3 的 `node --test --test-concurrency=2 scripts/{stock-navigation,stock-sidebar,stock-data}.browser.mjs` 配置本地 SIDEBAR_LIVE，35/36，失败在 `stock-sidebar.browser.mjs:365`。同候选单独执行 3 次均失败，生产基线单独执行也失败。独立诊断记录四副图提示前后布局，滚到底后页脚比容器底部低 19.96875 CSS 像素，500 ms 后仍越界，阈值 1。见[原断言](evidence/retest/first/stocks.log)、[诊断](evidence/retest/first/panels-red.log)。
- 用户选择仅纳入四副图修复。使用 `git diff --binary 926455ab 2958332f -- src/components/ChartWorkspace.tsx src/components/stockQuotePanel.css` 和 `git apply` 只提取这两处已有实现，先检查适用性。行情模式的缺失提示随副图读数展示，训练等非行情模式保留原说明行。没有导入并行提交、测试断言或目录功能。
- [转绿与回归](evidence/retest/first/panels-green.log)保留原生测试脚本，定向 `node --test --test-name-pattern='2.1 equal desktop panels' scripts/stock-sidebar.browser.mjs` 通过。补测四种布局，提示正常，四副图底边向内 4.828125 像素。代码文件与股票目录对应两文件无差异，未放宽容差。新候选 `246c95518a66d9568f3b8a589d6cc3a20efabb9e`，完整测试与构建另行从提交导出。
