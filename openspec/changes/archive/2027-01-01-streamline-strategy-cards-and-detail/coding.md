# 策略卡片与详情 · Coding 记录

2027-01-01，按 TD v1.1 和已确认的紧凑原型开发。目标为 QuantLab-FE 第 1 代独立工作树，基线 `da55eb1bf177328e5d425777e4694ff3604eac66`，开发提交 `147a4f5fd56e66cc850c80089adde965b3b88dc5`。本阶段仅做本地开发和回归，未合入、未部署。

## 测试过程

在绑定目录执行 `npm ci --offline`，使用 Node 26.9.0、Playwright 和 Vite，服务地址为 `http://127.0.0.1:5276`，开启 VITE_FORWARD_ENABLED。浏览器夹具拦截接口，发布、发帖、删除和回测均为本地模拟。测试命令中的单个用例名可作为参数追加到 strategy-review.browser.mjs。

- Red　先在原始业务代码上执行 `QUANTLAB_BROWSER_URL=http://127.0.0.1:5276 node scripts/strategy-review.browser.mjs`。最初 10 项全部触发业务断言，见 [首次失败记录](coding-evidence/red.txt)。1.2 和 2.2 的首次失败位于入口断言，后续补充摘要、请求顺序与异常测试。未把缺少构建产物、数据夹具或热更新造成的失败计入 Red。
- Green 与重构　按任务先做可用的切版、分享与详情，再提取版本解析、只读模型、社区表单字段和复用的步骤标题。回归发现历史深链回测页选中失败、50 版延迟到达时页码未定位、375 像素分享图标隐藏，修复后分别复测。切版期间跨策略、跨账号、无权查看的源码和报告都不可沿用。
- 兼容回归　在未修改的 `da55eb1` 临时导出中复现四项旧选股测试失败。按实际约束验证 A→B→A 仍只读、重新执行后可写、无效公式拒绝保存、有效公式可保存。只额外允许应用启动时已有的权限检查请求。等待交易日加载与按钮过渡结束再测对比度，保留原阈值。其他旧用例更新了入口定位和模拟版本的归属与权限字段。
- 数据范围　版本目录只列最近 50 版，合法深链另行核对。对比按本人可见回测查询，单批 100 条，截断时标明范围并省略无法确认的指标。历史卡片逐页查询所选版。帖子关联策略，无法保证发布和发帖两次请求之间的原子性。

## 逐项证据

### 1.1 · AC-02

- Red　原卡片没有版本按钮，期望 1、实际 0。
- Green　StrategyList 仅在作者的单策略卡上挂载 StrategyCard。按需读取版本，单版转为标签，空草稿保留编辑与详情。
- 回归　1.1、directory-limit、list-state。双卡首屏无目录请求，目录失败可原位重试。50 版、单版、草稿及同号组合不改变筛选、排序和翻页。

### 1.2 · AC-02

- Red　没有切版入口，历史摘要场景在首个切版断言得到 0。
- Green　按账号、策略、用途和版本隔离缓存。历史任务按可见范围逐页读取并传递取消信号，完成时间和任务 ID 决定同一份图表与指标。
- 回归　1.2、report-error、account-change、historical-run 和模型测试。跨页、空结果、无报告、失败重试、迟到覆盖、切回当前版和换号隔离通过。创建回测和删除会使对应缓存失效。

### 1.3 · AC-03

- Red　版本整行操作缺失。补测发现目录外旧版在切换后消失，且进入回测时无法选中。
- Green　详情和 BacktestCreate 共用 useStrategyVersions。严格解析单个正整数，单查目录外版本并核对归属。版本行、菜单和分页分离，AppLayout 在选版时保留滚动位置。
- 回归　1.3、deep-link、historical-run、old-version-backtest、directory-limit、scroll-and-legacy 及 strategy-version。回测请求携带选定 ID，重复参数、跨策略和 403 均未回退执行。构建的模拟盘历史入口也已核对。

### 2.1 · AC-04

- Red　卡片没有分享按钮。首次实现回切后标题为空。
- Green　作者入口共用 StrategyShare 与社区表单字段。打开时核对当前版本，主动切回后预填，取消不写入。
- 回归　2.1、community-sharing。已公开策略直接发帖，跳转返回的帖子 ID，普通社区发帖和公式分享仍有独立对象与确认。

### 2.2 · AC-04

- Red　详情缺少受控分享入口，原实现无法覆盖分阶段恢复。
- Green　提交时再次核对身份、版本、可见性。私有策略须先确认公开并回读，发帖拒绝可单独重试，未知结果停止重发。
- 回归　2.2、verified-share、double-submit、share-conflicts、account-change。覆盖取消、改版、换号、公开拒绝和超时、重复点击、发帖拒绝、断网及缺少内容 ID。

### 2.3 · AC-01

- Red　作者卡片仅 4 个操作，预期 5 个。
- Green　编辑、回测、详情、分享使用有边框的按钮，保留更多和原删除确认。窄屏压缩图标与间距。
- 回归　2.3、list-state、deletion、strategy-entry。375、618、1280 宽的触控高度、历史编辑提示、横溢以及广场和组合入口通过。

### 3.1 · AC-05

- Red　原页面只有一块公式，分类按钮为 0，预期 7。
- Green　strategyReview 只解析实际规则和支持的交易计划，保留表达式原文、批次顺序和比例，不使用编辑器的初始示例。
- 回归　3.1 和 strategy-review.test。核对各槽位、旧版 AND、直接建仓、多次加仓、减仓、清仓、仓位、调仓和风险限制。

### 3.2 · AC-05

- Red　未找到只读预览面板。
- Green　复用 editor/studio 的步骤和问题标题，仅挂载一个类别面板。先判断权限，再显示源码、行号、比例和试算。
- 回归　3.2、layout、deep-link、no-version-and-retry、formula-profile。跨版保留有效类别，失效回退，保护版无明文或试算入口，空版及重试、长行换行均核对。

### 3.3 · AC-06

- Red　仍有 1 个信号跟踪区域，期望 0。
- Green　移除详情跟踪挂载、选股页保存及回链和会话字段，保留后端数据与接口。
- 回归　3.3、scroll-and-legacy、screen-feedback、research-acceptance。带旧批次参数和旧 savedBatch 的恢复会话无跟踪请求，原公式重跑、只读、自选、另存策略和保存校验继续有效。

### 3.4 · AC-07

- Red　页面文本仍命中训练胜率、关联训练和训练累计收益。
- Green　删除训练查询和派生统计，回测次数进入记录标题。版本对比在公式前，复用跨版回测，截断时注明范围并隐藏无法确定的指标。
- 回归　3.4、partial-counts、compare-report、layout、training-records、research-language。验证无逐版查询、无训练记录请求、同源摘要、真实零、截断样本、授权范围和顶部及行内训练入口。

## 最终开发自检

|执行项|结果|
|---|---|
|`npm run lint` 与 `git diff --cached --check`|通过|
|`VITE_FORWARD_ENABLED=true npm run build`|TypeScript 与 Vite 构建通过，含 5 项模拟盘产物检查|
|`node --test scripts/*.test.mjs`|构建后 130 项通过|
|下方 11 组浏览器用例|共 122 项通过，含本需求 26 项|
|`TEST_URL=http://127.0.0.1:5276 node scripts/unified.browser.mjs`|Chrome 在 360、390、768、1366、1440 宽度通过。控制台仍提示 Ant Design Space 属性弃用与表单连接警告，未出现页面异常。|

```sh
QUANTLAB_BROWSER_URL=http://127.0.0.1:5276 node --test --test-concurrency=3 scripts/{strategy-version,strategy-entry,formula-profile,screen-feedback,research,research-acceptance,research-language,training-records,deletion,settlement,strategy-review}.browser.mjs
```

[回归摘要](coding-evidence/regression.txt) · [卡片](coding-evidence/list-618.png) · [375 详情](coding-evidence/detail-375.png) · [618 详情](coding-evidence/detail-618.png) · [桌面详情](coding-evidence/detail-1280.png)

以上为独立开发分支上的验证，整版试合、候选验收与生产授权均待后续阶段处理。

