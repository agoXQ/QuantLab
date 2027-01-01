# 策略版本对比 · Coding v2

## 实现版本与范围

2027-01-01 · Coding v2 补充。PRD v2 和 TD v2 已确认。第 1 代 QuantLab-FE 工作树在 b70022eb 上新增本地提交 `c10044d9aeeca266b3ebf71a53992cda880c4157`。本轮完成 G4 / AC-10 的 4.1～4.7，继续回归 G1～G3。[上一轮](#v1) 仅记录 v1 工作。

- 版本表现对比保留「全部版本」，新增默认收起的「公式对比」。使用同一账号、同一策略的授权版本，按可见顺序配对，可交换、跨页改选或查看未变化项。比较不会写 URL、改变主预览、回测范围或走势。权限复核中关闭旧结果，用户可在核验完成后重新打开。
- 按七类规则和公式口径聚合，参数与条件分别展示。超长公式按段标注。未知计划关联项单列未比较。权限依据现有响应和查询失效通知，无法感知服务器尚未通知的权限变动。不推断执行等价或收益原因。
- [桌面 1280](coding-v2/comparison-1280.png) · [1440](coding-v2/comparison-1440.png) · [618](coding-v2/comparison-618.png) · [375](coding-v2/comparison-375.png)。本地生产构建包使用模拟接口，截图按版本表区域裁取。测量后增高视口采集完整面板，避免固定导航遮挡。未访问真实用户数据。

## 任务、AC、测试路径与 Red / Green / Refactor 证据

以下均为 AC-10。用例名对应前端 scripts/strategy-review.browser.mjs。纯函数用例在 scripts/strategy-review.test.mjs。点击前后均按浏览器 DOM 验证，团队评审原型仅用作样例。先对入口和配对建立可失败测试，完成入口后再针对面板内容、刷新和布局验证缺口。

|任务|用例|Red|Green|重构及回归|
|---|---|---|---|---|
|4.1|diff-entry|[可读多版本入口为 0，预期 1](coding-v2/red-entry.txt)|Comparison 复用目录及预览身份。严格检查所属策略、唯一 ID、源码权限和必需原文|验证默认收起、全部版本、单项、缺字段、可执行但不可读、访客及无效 ID|
|4.2|diff-pair|[最早链接版没有可操作的配对入口](coding-v2/red-entry.txt)|strategyDiff 按目录顺序选最近可读版本。对比选择独立于路由和表格页码|50 项加已核实链接版、同名跳号、禁止同端选择、跨页切换和回全部范围。保留原预览与动作目标|
|4.3|diff-summary|[面板没有原型中 4 项变化的摘要](coding-v2/red-diff.txt)|先比较原值，按七类规则和口径分别归类。两端可交换，默认只看差异|核对修改 2、新增 1、移除 1，关闭筛选看八类。仅元数据不同、仅新增和反转方向均有断言。无新增 API 请求|
|4.4|diff-plan|[缺少加仓 1 的条件和比例](coding-v2/red-diff.txt)|按位置展开买卖步骤和参数。已知计划与未知计划混合时只比较双方明确可读的顶层公式|追加 [异常计划反例](coding-v2/unit-first.txt) 发现一侧步骤被误报为移除。改为成对判断能否解析。回归比例精度、5 步、无计划、非法步骤、独立卖出、调仓周期、账户阈值和口径|
|4.5|diff-text|[长句缺少两个分散修改的高亮](coding-v2/red-diff.txt)|formulaDiff 规范换行后保留全部词元。剥离相同首尾，按最长公共子序列对齐，超预算用唯一行锚点与分段标示|双向镜像、CRLF、大小写、空白提示、重复条件、中文、HTML 文本均覆盖。另见 3,000 对文本的保真检查|
|4.6|diff-refresh、diff-session、diff-retry|[目录重新验证时旧面板仍可见](coding-v2/red-diff.txt)|刷新时撤下旧配对与结果，按当前账号、策略和链接资格重算。失败依原查询重试|延迟刷新中不保留正文，新权限生效后不自动重开。回归 403、500、退出和换号。原深链和回测权限各自校验|
|4.7|diff-layout、diff-touch、partial-counts|[有两端内容后宽屏仍未左右排列](coding-v2/diff-first.txt)|限定详情页局部样式，760 px 及以下按类上下排列。切换和收起使用键盘可操作控件|[小屏补测](coding-v2/red-mobile-range.txt) 发现统计截断提示也被隐藏。改为单独换行，[复测](coding-v2/mobile.txt)通过。检查原断点、759/760/761、换版、触屏、焦点、翻页和长词。|

[基线入口](coding-v2/red-entry.txt) · [面板初次断言](coding-v2/red-diff.txt) · [布局调整后](coding-v2/layout.txt) · [功能回归](coding-v2/diff-all.txt) · [专项单测](coding-v2/unit-diff.txt)。首次深链夹具被通用处理覆盖，调整拦截顺序后重跑。原生 option 同时检查 disabled 属性和 :disabled 状态。工具定位失败未计入产品失败证据。

### 复验步骤

E 指向规格仓本变更的 coding-v2 目录。沿用原工作树已安装的锁定依赖。开发服务使用 VITE_FORWARD_ENABLED=true，Vite 仅监听 127.0.0.1:5294。构建预览监听 127.0.0.1:5295。模拟账户切换用例依赖开发模块，在第一组执行。

```zsh
export QUANTLAB_BROWSER_URL=http://127.0.0.1:5294
node scripts/strategy-review.browser.mjs diff-entry diff-pair
node scripts/strategy-review.browser.mjs diff-entry diff-pair diff-summary diff-plan diff-text diff-refresh diff-layout diff-session diff-retry diff-touch
node --test scripts/strategy-review.test.mjs
npm run lint
VITE_FORWARD_ENABLED=true npm run build
node --test scripts/*.test.mjs
node --test --test-concurrency=3 scripts/{strategy-version,strategy-entry,formula-profile,screen-feedback,research,research-acceptance,research-language,training-records,deletion,settlement,strategy-review}.browser.mjs
QUANTLAB_BROWSER_URL=http://127.0.0.1:5295 node scripts/strategy-review.browser.mjs 1.1 1.2 1.3 layout layout-grid layout-stress picker-lifecycle row-returns trend-view trend-scope trend-retry trend-denied partial-counts compare-report directory-limit deep-link old-version-backtest diff-entry diff-pair diff-summary diff-plan diff-text diff-refresh diff-layout diff-retry diff-touch
node "$E/screens.mjs"
node "$E/invariants.mjs"
```

- [ESLint](coding-v2/lint.txt) 退出 0。[构建](coding-v2/build.txt) 包含 TypeScript、Vite 和 5 个模拟盘验证。[全量单测](coding-v2/unit.txt) 139/139。[开发服务回归](coding-v2/regression.txt) 141/141 通过，无跳过或取消。[构建包交互](coding-v2/dist.txt) 26/26 通过。不同组有交集，未累加为独立场景总数。
- [测量脚本](coding-v2/screens.mjs) 与 [结果](coding-v2/measure.txt)。Chromium 149，375～1920 九种视口横溢为 0。相同接口样例普通公式及重复 1,000 个条件的长公式分别展开、交换 4 次、收起重开。各新增 API 调用 0 次。点击到两次动画帧的首次样本分别为 16、34 ms，DOM 后代元素 94、95。长公式达到按段显示路径。样本用于开发观察，无线上耗时承诺。
- [固定种子脚本](coding-v2/invariants.mjs) 的 [3,000 对输入](coding-v2/invariants.txt) 覆盖预算 0、4、90、250000。核对公共片段、规范换行后双侧原文重建、交换对称性、类别总数和预算余量。

## 开发来源与冲突处理（适用时）

[候选](coding-v2/candidate.json) 为原始基线 399d53e5f10e828b2f790f39dfc79b05cc4b0dbd 之后的两个本地提交，原分支和目录保持不变。复核 v2 涉及的 9 个文件差异，SHA-256 为 `5f50c46bd0c68e378844ea22cce91fc7427c5f9a922342f4440f08c1665a1155`。结合 v1 共 15 个前端文件，完整差异与独立 Git 输出逐字节一致，SHA-256 为 `4f6a82d2561c4ba1b88a4f3223c9a106cc5b9655eab53c64d7f52352a5e8d3a3`。无共享目录编辑、依赖变更或合并冲突。排除构建生成的 tsconfig.tsbuildinfo。未合入、推送或发布。以上仅为开发自测。

<a id="v1"></a>

## v1 开发记录

# 策略版本入口与详情布局 · Coding

## 实现版本与范围

2027-01-01，QuantLab-FE 第 1 代，基线 `399d53e5f10e828b2f790f39dfc79b05cc4b0dbd`，本地提交 `b70022eb7274d7968614699e398bc20a835de2c5`。依据 [TD v1](design.md) 与 [任务清单](tasks.md) 实现 D1～D4。前端沿用已有版本目录、任务和摘要接口。无新增服务、依赖、业务写入、迁移或发布。训练入口及此前下线内容维持现状。

- 当前版和历史版入口保持同一个按钮。单版说明只读，多版可选，目录为空、错配或请求失败可重试。
- 详情沿用 550 和 1000 CSS px 内容区断点，预览和回测共享内距。每条回测显示累计收益，失败或没有可靠匹配时显示 —。资产走势图指向预览版最近完成的任务，展示总资产采样，不推断逐日收益或期末资产。
- [单版本](coding-evidence/picker-1.png) · [多版本](coding-evidence/picker-2.png) · [375](coding-evidence/actual-375.png) · [618×665](coding-evidence/actual-618.png) · [1280](coding-evidence/actual-1280.png) · [1440](coding-evidence/actual-1440.png)。截图来自本地构建包与模拟接口，窄屏滚到末尾。数据仅供验证。

## 任务、AC、测试路径与 Red / Green / Refactor 证据

用例路径相对前端根。3.1 在 `scripts/strategy-review.test.mjs`，其余在 `scripts/strategy-review.browser.mjs`。任务号与脚本中的用例名分列。首轮 [界面断言](coding-evidence/red-ui.txt) 检出 7 项未实现行为，另有 [数据断言](coding-evidence/red-unit.txt)。在收益列接入后补测临界宽度，在走势接入后补测权限拒绝。工具、定位器或依赖错误不作业务失败依据。

|任务|验收|用例|Red|Green|重构与回归|
|---|---|---|---|---|---|
|1.1|AC-02|1.1|[单版目录返回后找不到「暂无历史版本」。PRD 样例的版本栏从 30 降至 19 px](coding-evidence/red-ui.txt)|StrategyCard 复用按钮和受控菜单。单版只读，草稿无入口。hub.css 预留箭头宽度|校验节点、下一卡位置、Esc 回焦、Enter 重开及外部关闭。调亮只读文字，冷热打开均保留入口|
|1.2|AC-02|picker-lifecycle、1.2、1.3、directory-limit、list-state|[未知数量就有箭头，实际 1，预期 0](coding-evidence/red-ui.txt)|目录按需加载，校验策略、唯一有效 ID 和单版身份。重试保留弹层，迟到响应不展开|触屏中途关闭、空目录、单项错配、500、切回当前、多卡、50 项上限及分享边界。20 卡片首屏目录请求为 0|
|2.1|AC-08|layout-grid、layout|[375 宽左距差 4 px，基线 1440 宽底边差 62 px](coding-evidence/red-ui.txt)|strategyDetail.css 统一标题、正文与首列内距。并排拉齐外框和表头分隔线|保留同一套规则与表格节点。九宽度测量和末行点击可达性检查通过|
|2.2|AC-08|layout-stress|[原表缺少负收益。加入后在 1000 px 断点仍有横溢](coding-evidence/red-boundary.txt)|长任务号、版本可断行，按容器缩小列距。紧凑模式隐藏日期，保留详情|351、549/550/551、999/1000/1001 容器宽，六条记录翻页后保留买入规则、负收益和操作。另验放大源码字号|
|3.1|AC-09|per-job report、latest completed task、trend requires|[完整报告省略零值时返回 undefined，预期 0](coding-evidence/red-unit.txt)|strategyReview 单次索引摘要与版本。先确定已完成任务，再取唯一匹配报告。仅详情按已核对的协议还原缺省零|保留历史卡片数值语义。重复、错配、失败、缺报告、null、截断及非法采样检查通过|
|3.2|AC-09|row-returns、partial-counts、compare-report|[收益列为空，预期依次为 27.88%、—、0.00%、-5.00%、—](coding-evidence/red-ui.txt)|StrategyDetail 对查询使用 indexRuns，Records 按任务 ID 展示累计收益|反序摘要、失败任务、真零、跨版和第二页 #200 链接通过，分页前后合计一次列表请求|
|3.3|AC-09|trend-view、trend-scope|[桌面走势面板数量 0，预期 1](coding-evidence/red-ui.txt)|StrategyTrend 与版本表共用全部范围索引。复用 Metrics 的 Spark，标识采样和源任务|自动布局和手动选择分离，键盘展开、来源高亮、全等点及报告跳转通过。无全量报告请求|
|3.4|AC-09|trend-retry、trend-scope、trend-denied、trend-user、deep-link|[全部范围失败时没有独立重试。追加拒绝场景发现指定版 403 仍显示另一范围的图](coding-evidence/privacy.txt)|对账号、策略、版本及来源任务隔离状态。拒绝时清除两范围的展示，普通查询错误独立重试|核对延迟切版、全部范围、翻页、换号、退出、拒绝、深链和截断。历史数据不覆盖当前版|

### 重现与结果

在本次独立工作树运行。E 为规格主仓本目录下 coding-evidence 的绝对路径。浏览器用本地 Chromium，接口由测试拦截。以下均为开发自测，未创建整版验收或交付记录。

```sh
npm ci --offline --no-audit --no-fund
npm run lint
VITE_FORWARD_ENABLED=true npm run build
node --test scripts/*.test.mjs
node "$E/screens.mjs"
node "$E/extra.mjs"
```

- [依赖安装](coding-evidence/ci.txt) 提示部分安装脚本未放行，未更改策略。[ESLint](coding-evidence/lint.txt) 退出 0。[构建](coding-evidence/build.txt) 含 tsc -b、Vite 和模拟盘构建包验证 5/5。[全量单测](coding-evidence/unit.txt) 133/133。首轮 lint 报两处全角空格，已修正。
- [尺寸检查](coding-evidence/screens.mjs) 读取 dist 并拦截静态文件与 API。[测量](coding-evidence/measure.txt) 的列序与 PRD 一致。单版与多版交互前后版本栏保持 30 px。375 和 618 视口的左距分别为 11/11、14/14 px，含 1 px 边框。1280、1440、1920 下两栏顶底差均为 0。375 至 1920 共九种视口无页面横溢。
- [补充检查](coding-evidence/extra.mjs) 同时放置 20 张卡，展开指定版走势后仍为两次列表请求，点击链接进入 /backtests/269。[放大源码至 16px](coding-evidence/large-1280.png) 后九种宽度均通过[测量](coding-evidence/extra.txt)。首次从报告返回时已手动展开，不适合断言默认折叠，改用全新导航验证默认值。
- 启动本地开发服务 `VITE_FORWARD_ENABLED=true node node_modules/vite/bin/vite.js --host 127.0.0.1 --port 5294 --strictPort`。最初执行 `node scripts/strategy-review.browser.mjs 1.1 picker-lifecycle layout-grid layout-stress row-returns trend-view trend-retry` 与 `node --test scripts/strategy-review.test.mjs`。补测使用同一脚本的 layout-stress 和 trend-denied。最终回归与构建包验证使用下列命令，预览服务通过 Vite preview 在本机 5295 运行。

```zsh
QUANTLAB_BROWSER_URL=http://127.0.0.1:5294 node --test --test-concurrency=3 scripts/{strategy-version,strategy-entry,formula-profile,screen-feedback,research,research-acceptance,research-language,training-records,deletion,settlement,strategy-review}.browser.mjs
QUANTLAB_BROWSER_URL=http://127.0.0.1:5295 node scripts/strategy-review.browser.mjs 1.1 1.2 1.3 layout layout-grid layout-stress picker-lifecycle row-returns trend-view trend-scope trend-retry trend-denied partial-counts compare-report directory-limit deep-link old-version-backtest
```

- [构建包交互](coding-evidence/dist.txt) 17/17。开发服务 [11 组相关浏览器回归](coding-evidence/regression-final.txt) 在构建结束后独立执行，131/131 通过，无跳过或取消。
- 早期测试修正了弹层退出动画等待和分页链接定位。截图脚本用单元格精确定位 #269，避免与走势标题冲突。首轮[回归](coding-evidence/regression-initial.txt)删除确认弹窗 Esc 超时，[单独运行](coding-evidence/deletion.txt)复现。在 scripts/deletion.browser.mjs 仅增加菜单隐藏及弹窗内焦点等待，保留关闭与零写入断言，[连续三次通过](coding-evidence/deletion-recheck.txt)。
- [第二轮](coding-evidence/regression.txt)与构建同时运行，advancedError 在固定 600ms 后未见首个无效规则聚焦。未修改该用例或编辑器。单独运行 `node scripts/research-acceptance.browser.mjs` [21/21 通过](coding-evidence/acceptance-recheck.txt)。保留初次失败，未确定其原因。

## 开发来源与冲突处理（适用时）

- retained-v2，开发目录 `/Users/agoxq/.devflow/worktrees/ql-picker-0101/QuantLab-FE`，分支 `codex/refine-strategy-picker-and-detail-layout-1`。基线与开工时核实的远端 dev 一致。未引入共享工作区的未提交内容，未合入其他提交，无冲突。
- [候选检查](coding-evidence/candidate.json) 仅含一个本地提交。逐项核对 8 个产品文件和 3 个测试文件，`git diff --check` 通过。提交前暂存内容与提交后 `git diff --no-ext-diff --no-textconv --binary --full-index 399d53e5f10e828b2f790f39dfc79b05cc4b0dbd HEAD` 及候选完整差异 SHA-256 相同，为 `e732489fcf450226b659b3d9f974a7333461b11371cbca6e1344c8582b3073b0`。
- 已排除自动生成的 tsconfig.tsbuildinfo。提交后无暂存、未暂存或未跟踪修改，忽略项仅 node_modules 和 dist，可重建。没有独立进度保护点或未知待移交编辑。未推送、未合入、未触达生产。下一阶段按整版流程重新核实主干、试合和独立导出，不将上述开发构建直接用于交付。
