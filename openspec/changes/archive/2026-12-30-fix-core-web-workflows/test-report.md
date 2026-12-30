# QuantLab 首轮功能修复 · 正式测试报告

2026-12-30 · 上海时间 · **待用户确认** · [PRD](prd.md) · [技术设计 v2](design.md) · [测试前固定的场景与预期](evidence/test/plan.md)

**最终候选通过 42/42 个 PRD 场景，覆盖 12 个验收编号。** 本轮发现并修复一处 ETF 日期提示错误。五项功能均已在最终前后端组合上复验，范围内失败、阻塞和未执行均为 0。另有一项可在原始基线复现的四副图布局缺陷，未计入 42 项通过数。

| 功能 | 场景 | 最终结果 | 主要证据 |
| --- | --- | --- | --- |
| 组合策略 | 1–8 | 8/8 | [真实网关选取、保存、回读和复制](evidence/test/strategy/extra-run3b.log) |
| 单策略示例 | 9–15 | 7/7 | [创建与草稿](evidence/test/strategy/entry-run3.log)、[边界补测](evidence/test/strategy/frontend-run3.log) |
| 公式选股 | 16–23 | 8/8 | [真实公式处理器与浏览器](evidence/test/formula/live-3.txt) |
| 导航及加载 | 24–33 | 10/10 | [等待与失败](evidence/test/final-load.log)、[逐帧状态](evidence/test/frames.log) |
| 社区互动 | 34–42 | 9/9 | [两账号与数据库复验](evidence/test/community/run3.md) |

**建议确认范围**　仅限下列两个本地候选的五项功能。扩展行情回归首跑 48/50，登录用例单独及整组复跑均通过，仍有四副图页脚越界。建议单独跟踪这一既有问题。本次未部署、未更改生产数据，产品验收和上线授权仍待分别决定。

## 环境与版本

| 仓库 | 最终提交 | 测试 / 构建运行 | 构建目录内制品 |
| --- | --- | --- | --- |
| QuantLab | `d6fe46c78845f964f252b2305978d3b06daacee7` | 1 / 2 | `dist-linux-amd64.tgz`，网关、公式和社区三个服务 |
| QuantLab-FE | `926455abf8874c4606466f4b774c7cb6608ce57d` | 3 / 4 | `dist-web.tgz`，116 个静态文件 |

- 两仓均在第 1 代绑定工作树核对提交、差异摘要和 Test 准入。前端初次送测 `9df763b` 的运行 1 / 2 已由新候选代替。后端未变，保留同一独立测试与构建导出。两轮编号及路径可查 [isolation.json](isolation.json)。
- 本机 darwin/arm64，Go 1.25.0、Node 26.9.0、npm 11.19.1、Vite 7.3.5、Playwright 1.61.0、Chromium 149.0.7827.55、PostgreSQL 16.16。前端最终开发服务和生产包预览仅监听本地 5296、5297。测试库和本地页面服务已关停。
- 组合和社区通过本地网关、gRPC 服务与独立 PostgreSQL 验证。社区使用合成账号和真实 JWT，登录与续期响应由夹具提供。公式联调使用真实解析、求值、HTTP 处理器和内存行情。单策略保存和回测提交检查模拟接口上的请求内容及次数。延迟、断网与受控错误通过浏览器注入。未提交真实回测任务，未实测生产服务、线上性能、真实手机输入法或历史互动计数。
- 验证时按上表提交分别导出测试和构建目录，未借用原工作区的本地修改。逐文件复核后端 6035 个、前端 424 个已提交文件。前端构建仅 TypeScript 缓存产生预期变化，所有业务源码与锁文件一致。制品逐项比对构建目录通过，详见[产物实测](evidence/test/artifacts.txt)。

## AC、场景、命令、预期、实测、结论与证据

下表序号对应[场景清单](evidence/test/plan.md)的操作顺序。每个场景只计一次，单测、跨服务和界面套件可能重复验证同一场景。

### 组合策略

| # | PRD 场景 | 验收判断 | 实测 | 结论与证据 |
| --- | --- | --- | --- | --- |
| 1 | AC-09 · 首次选取 | 展示可读版本，两路合并去重 | A、B 和第 101 条 C 可选，B 仅出现一次。无版本、归档、他人私有、组合与已选项均被排除。 | [通过](evidence/test/strategy/README.md) |
| 2 | AC-09 · 无可选策略 | 双空时给出下一步 | 两路成功返回空，提示先保存单策略或选择公开策略，已填名称未变。 | [通过](evidence/test/strategy/frontend-run3.log) |
| 3 | AC-09 · 搜索无匹配 | 清空关键词后恢复候选 | 先提示未找到匹配策略，清空后恢复选项，已选 A 未丢失。 | [通过](evidence/test/strategy/frontend-run3.log) |
| 4 | AC-09 · 来源失败后重试 | 加载失败可按原条件重试 | 单源或后页 503、游标异常及版本告警都未报无匹配。重试保留名称、关键词、A v1 和 37% 权重，可继续添加 C。 | [通过](evidence/test/strategy/README.md) |
| 5 | AC-09 · 未登录访问 | 访客受登录保护 | 未登录时无私有查询或写入，模拟登录后返回组合创建页。 | [通过](evidence/test/strategy/entry-run3.log) |
| 6 | AC-10 · 保存并回读 | 仅创建一个私有版本并可回读 | 库中仅本人私有草稿 V1。A v1 和 C v2 各 50%，月调仓，回撤 10%。编辑和复制均能加 B，无发布或回测请求。 | [通过](evidence/test/strategy/extra-run3b.log) |
| 7 | AC-10 · 成员或权重不合规 | 无效成员与权重均不保存 | 0 项、1 项、同策略两版本和 0+100、49+50、51+50 均受阻，保留输入。直接提交也未生成版本。 | [通过](evidence/test/strategy/README.md) |
| 8 | AC-10 · 成员失效 | 指出失效项，其他配置保留 | 撤销 C 权限后返回 400 并指出第 2 项，未换版。重新选择后保存成功。 | [通过](evidence/test/strategy/extra-run3b.log) |

### 单策略示例

| # | PRD 场景 | 验收判断 | 实测 | 结论与证据 |
| --- | --- | --- | --- | --- |
| 9 | AC-07 · 空白仍须填写 | 空规则不能进入配置 | 显示示例尚未应用和选股未填。点击回测定位选股，未创建版本或任务。 | [通过](evidence/test/strategy/frontend-run3.log) |
| 10 | AC-07 · 使用并编辑示例 | 示例可改，其他步骤不变 | 应用后将周期 20 改为 30，切换步骤后正文与总览仍一致，其他六项未变。套用未提交。 | [通过](evidence/test/strategy/README.md) |
| 11 | AC-07 · 进入回测配置 | 确认前不提交，确认后只提交一次 | 取消配置无写请求。再确认时一个任务引用唯一新版本，公式周期为 30。 | [通过](evidence/test/strategy/entry-run3.log) |
| 12 | AC-07 · 清空规则 | 仅空白也要恢复必填状态 | 清空及只填空格均恢复示例入口，不能沿用旧公式。 | [通过](evidence/test/strategy/frontend-run3.log) |
| 13 | AC-07 · 写入无效公式 | 保留错误输入并阻断提交 | 校验请求包含 `MA(CLOSE,)`，提示选股规则错误，未回退到示例或保存、回测。 | [通过](evidence/test/strategy/README.md) |
| 14 | AC-08 · 已有内容优先 | 已有内容优先于示例 | 手写、版本、草稿、公式库和选股带入均保留。加载和恢复决策期间没有覆盖入口。 | [通过](evidence/test/strategy/README.md) |
| 15 | AC-08 · 仅带入其他类别 | 仅补齐选股规则 | 仅带排序时选股为空。主动套用后原排序正文和口径仍在。 | [通过](evidence/test/strategy/frontend-run3.log) |

### 公式选股

| # | PRD 场景 | 验收判断 | 实测 | 结论与证据 |
| --- | --- | --- | --- | --- |
| 16 | AC-3.5 · 缺少周期参数 | 指出周期、示例和位置 | 校验与选股保留 `pos:17`。界面指出第二参数缺失，给出 `MA(CLOSE,20)`，定位第 1 行第 18 列。 | [通过](evidence/test/formula/results.md) |
| 17 | AC-3.5 · 服务异常 | 超时和服务不可用可重试 | 503 和超时保留输入，提示重试，无虚假位置、零结果或旧表。 | [通过](evidence/test/formula/browsers-3.txt) |
| 18 | AC-3.5 · 修正并保存 | 修正并保存不触发重跑 | 修改即清旧错误，保存 201 并可回读，仍提示待选股，旧表只读。 | [通过](evidence/test/formula/live-3.txt) |
| 19 | AC-3.5 · 原条件未改 | 未修改就保存仍保留执行错误 | 保存有独立回执，原失败及修正入口未消失。两次保存前后选股请求数均为 2。 | [通过](evidence/test/formula/live-3.txt) |
| 20 | AC-3.2 · 条件与结果绑定 | 旧选择不能跨条件提交 | 公式、交易日、手填池、上限和来源改变后旧选择失效，原确认框不能提交旧行。 | [通过](evidence/test/formula/results.md) |
| 21 | AC-3.2 · 上次结果只读 | 保留最近成功结果并限制操作 | 原公式、日期、数量可查，表头显示只读，勾选清空，不能加自选、跟踪或转策略。 | [通过](evidence/test/formula/live-3.txt) |
| 22 | AC-3.2 · 迟到响应 | 迟到请求不能污染新条件 | 旧成功、旧失败、拒绝日期和解锁均被隔离。新条件未执行时保持待运行。 | [通过](evidence/test/formula/browsers-3.txt) |
| 23 | AC-3.2 · 重新选股成功 | 新结果替换旧表，零命中也清空 | 合成结果从 600001 切至 600002，操作恢复，再执行得到 0 条，无旧行。 | [通过](evidence/test/formula/live-3.txt) |

### 导航与行情加载

| # | PRD 场景 | 验收判断 | 实测 | 结论与证据 |
| --- | --- | --- | --- | --- |
| 24 | AC-4.1 · 首页首次进入 | 挂载前可辨识站点 | 访客冷开可见 QuantLab 和加载文字，就绪后撤下。 | [通过](evidence/test/loading3/welcome.png) |
| 25 | AC-4.1 · 等待目标页面 | 目标页接管导航，旧正文不可操作 | 社区切策略中心时发布入口消失，六种宽度逐帧均依次出现目标页、列表等待和新数据。 | [通过](evidence/test/frames.log) |
| 26 | AC-4.1 · 取消离开 | 取消离开后保留输入与地址 | 点击继续编辑后仍为原编辑地址和标题，无社区等待残留，访客保护另见第 5 项。 | [通过](evidence/test/final-load.log) |
| 27 | AC-4.1 · 页面资源失败 | 分块失败可恢复原地址 | 手动重载回到原查询和锚点，未重放 POST。 | [通过](evidence/test/final-load.log) |
| 28 | AC-4.2 · 首次请求未完成 | 请求中不得提前报空 | 首轮 ETF 提前报无交易日。修复后复验策略、全部指定行情分区、自选报价和个股交易日，等待时未再误报。 | [修复后通过](evidence/test/final-dashboard.log) |
| 29 | AC-4.2 · 上次为空再次进入 | 旧空列表不能遮蔽新数据 | 再次进入先显示列表等待，不出现旧空提示。放行后新策略出现。 | [通过](evidence/test/loading3/empty-return.png) |
| 30 | AC-4.2 · 已有数据刷新 | 有旧行时刷新状态明确 | 刷新保留原行并提示更新。失败后标明上次数据，重试可恢复。 | [通过](evidence/test/final-load.log) |
| 31 | AC-4.2 · 空结果与失败 | 空、无日期和失败区分处理 | 成功空才显示空。ETF 503 未报无日期，重试仍使用 000300.SH，成功后日期为 2026-12-22。 | [通过](evidence/test/frames.log) |
| 32 | AC-4.3 · 连续切换 | 以当前筛选或页面为准 | 切广场后原“我的策略”迟到成功及 503 均不覆盖广场数据，迟到资金请求未改变当前看板日期。 | [通过](evidence/test/final-nav.log) |
| 33 | AC-4.3 · 账号变化 | 账号切换隔离旧数据 | 策略和自选都延迟旧账号请求，切到新账号后放行旧响应，只见新账号数据。 | [通过](evidence/test/final-load.log) |

### 社区互动

| # | PRD 场景 | 验收判断 | 实测 | 结论与证据 |
| --- | --- | --- | --- | --- |
| 34 | AC-5.1 · 游客登录返回 | 登录返回原目标，无自动互动 | 列表引导返回对应详情，详情查询和锚点保留，取消或完成登录都未自动写入。 | [通过](evidence/test/community/run3/viewer.log) |
| 35 | AC-5.1 · 识别本人 | 总数相同，本人状态不同 | 两人总数均为 1，仅已操作用户选中。延迟换号时未沿用上个账号的状态。 | [通过](evidence/test/community/run3/35-switch-851.png) |
| 36 | AC-5.1 · 本人状态未知 | 未知状态不允许盲写 | 等待期间按钮禁用，读失败或缺项只能重查。完整返回后恢复操作。 | [通过](evidence/test/community/run3/integration.log) |
| 37 | AC-5.2 · 跨页取消收藏 | 收藏可跨页撤销 | 甲列表添加、详情取消、刷新与翻页后总数依次 1→2→1。乙仍收藏，点赞不变。 | [通过](evidence/test/community/run3/exercise.log) |
| 38 | AC-5.2 · 反向验证点赞 | 点赞反向切换保留上下文 | 详情点赞、列表取消再回详情为 0→1→0，收藏、评论草稿和滚动位置不变。 | [通过](evidence/test/community/run3/exercise.log) |
| 39 | AC-5.2 · 连续点击 | 重复操作只生效一次 | 连点仅一次 POST。两人并发重复写最终两条赞，反复撤销无负数。 | [通过](evidence/test/community/03-perf.log) |
| 40 | AC-5.3 · 明确失败 | 明确拒绝保留可重试状态 | 拒绝后图标和计数回到已确认值，允许重试且另一类互动不变。 | [通过](evidence/test/community/run3/exercise.log) |
| 41 | AC-5.3 · 提交结果未知 | 结果不确定时先读回 | 丢请求可重试，丢响应后读回实际成功状态，核查也失败时只允许重新核对。 | [通过](evidence/test/community/run3/41-recheck-390.png) |
| 42 | AC-5.3 · 登录失效或内容撤下 | 失效或撤帖停止写入 | 401 后续期失败出现登录提示。帖子改私有后写入和重查均为 404，回列表不再显示该帖。 | [通过](evidence/test/community/run3/viewer.log) |

## 遗留风险及复验

### 已修复 · ETF 交易日提示过早

1. 原加载用例 [13/13 通过](evidence/test/loading.log)。独立延迟 ETF 请求时，[第 28 项仍失败](evidence/test/dashboard-2.log)。列表正在加载，页头却显示“暂无已同步交易日”。页头在列表等待组件外，未判断数据是否已返回。
2. 回到任务 4.2，在旧包执行新增用例 `etf-date`，[应有 0 个空日期提示，实际 1 个](evidence/test/etf-red.log)。补充提交 `926455a` 保留可用的旧日期，查询成功且空闲后才允许给出空日期结论。未改日期来源、接口或筛选规则。[开发复验](evidence/test/etf-green.log)通过，之后重新导出并重跑前端全部验收组。
3. 新包在等待和 503 时均不报空。重试保留 `000300.SH` 条件，恢复后交易日为 2026-12-22。另测确无日期时仍能显示正确空状态。见[等待截图](evidence/test/loading3/etf-waiting.png)、[失败截图](evidence/test/loading3/etf-failed.png)、[重试成功截图](evidence/test/loading3/etf-recovered.png)。

### 尚未修复 · 个股四副图页脚越界

在 1366×768 的个股行情中选择 4 张副图，滚至图表底部，再将光标移到历史数据不足的 K 线。新增提示行挤出页脚，`scripts/stock-sidebar.browser.mjs:365` 的底部可见性断言失败。基线 `bef2999`、初次送测和最终版本均可复现，三次使用相同断言。影响副图阅读位置，未影响第 28 项的加载、空态或交易日判断。保留原检查，建议另项修复提示行占位。

| 运行 | 结果 | 判断 |
| --- | --- | --- |
| [原始前端基线独立复现](evidence/test/chart-baseline.log) | 0/1 | 四副图断言失败 |
| [前端运行 1 行情扩展](evidence/test/market.log) | 49/50 | 同一四副图失败 |
| [前端运行 3 行情扩展](evidence/test/market3.log) | 48/50 | 四副图失败。另有模拟登录时浏览器上下文销毁，发生在功能断言前 |
| [仅重跑登录短列表](evidence/test/shortlist3.log)及[全部股票侧栏](evidence/test/sidebar3.log) | 1/1、11/12 | 登录用例连续两次通过，未更改候选或断言。上下文销毁的确切诱因未确定。侧栏仅剩四副图失败 |

### 验证工具与首轮异常

- 最初的访客看板脚本定位了登录后的内容区，[等待超时](evidence/test/dashboard-1.log)。更正为访客容器后，ETF 出现可重复的真实文本冲突。股票目录改用独立列表容器，非个股侧栏。[最终访客补测](evidence/test/final-dashboard.log) 7/7。
- 固定延迟时自动化轮询曾[错过列表提示](evidence/test/navigation-1.log)。补测改为先观察状态再放行，并在最终包独立用固定 210 ms 延迟逐帧采样。六种宽度的实际序列均为目标页提示 → 列表等待 → 新内容，未采到旧正文、空态或空白。[逐帧记录](evidence/test/frames.log)
- 组合与社区附加脚本调试中出现过定位、页面关闭后读取响应和执行计划参数错误。保留原始输出与复验证据，见[组合复跑说明](evidence/test/strategy/README.md)和[社区首轮诊断](evidence/test/community/run1.md)。这些异常没有作为业务通过证据。

## 计时与交互检查

下列为同机测试期间的观测值。等待测试主动延迟资源及 API，耗时包含人为控制和浏览器观察开销，不能据此推算线上响应速度。

| 场景 | 实测 |
| --- | --- |
| [访客冷开首页](evidence/test/final-dashboard.log) | 入口资源 1 次，245.5 ms。入口完成到观察到正文 838.6 ms，合计约 1.09 s。未发业务 API |
| [社区切到策略中心](evidence/test/final-nav.log) | 每种宽度 1 次路由分块、1 次列表 API。1366×768 用 Enter 切换，分块 217.5 ms，API 213.7 ms，收到响应到渲染观测 87.7 ms，总计 618.9 ms |
| [返回空缓存与已有行](evidence/test/final-nav.log) | 每轮初次和返回各 1 次请求。空缓存返回 API 213.2 ms，渲染观测 104.2 ms。已有行分别 212.3 ms 和 108.4 ms |
| [第 101 项组合候选](evidence/test/strategy/extra-run3b.log) | 初载 mine 0、square 0 和 100 共 3 次请求，32.3 ms。搜索 C 共 2 次，6.1 ms。指拦截转发至返回，不含渲染 |
| [1 帖与 100 帖批读](evidence/test/community/03-perf.log) | 各预热 1 次、测 9 次。各 9 次 HTTP 对应 9 条关系 SQL。网关处理耗时中位数为 0.674 ms 和 0.914 ms |
| [同一帖子并发写入](evidence/test/community/03-perf.log) | 3 轮各观察到 6 个写入等待锁，读取约 4.4–5.3 ms 内返回。读完继续人为持锁 80 ms，各轮写请求端到端中位数 109.1、113.1、109.3 ms。每轮均为 2 赞、1 藏，计数与实际关系相符 |

[六种视口](evidence/test/final-nav.log)覆盖 360×800、390×844、768×1024、851×800、1366×768 和 1440×900。窄屏触控、桌面键盘均能切页，检查的页面未产生整页横向滚动。[触控和键盘](evidence/test/final-access.log) 4/4，模拟软键盘缩小到 360×450 后，编辑器和选股页的输入焦点仍在底部操作栏上方。

## 命令和制品

在对应运行目录执行。令 `E` 指向本变更的 `evidence/test` 目录。以下为实际命令入口，测试库连接变量和补测脚本启动顺序见各组记录。所有测试都在隔离环境执行。

| 验证组 | 入口和结果 |
| --- | --- |
| 组合、单策略 | [命令和夹具](evidence/test/strategy/README.md)。`go test -count=1 ./app/portfolio/...` 6 组，网关 `TestPortfolioWorkflow` 和附加 `TestStrategyAcceptance` 均通过。入口和边界浏览器各 7 项通过 |
| 选股 | [后端命令](evidence/test/formula/backend.txt) 27 项通过，[前端命令](evidence/test/formula/browsers-3.txt) 35 项通过。[实际联调](evidence/test/formula/results.md)收到 10 次选股、2 次保存、0 次其他写入 |
| 社区 | [命令与首轮](evidence/test/community/run1.md)、[最终复跑](evidence/test/community/run3.md)。`go test -count=1 -v ./app/community/... ./app/gateway/interfaces/handler -run 'Community\|Reaction'` 11 组和两组补测通过 |
| 后端常规检查 | [静态及包回归](evidence/test/vet-be.log)。`go vet -tags integration ./app/gateway/interfaces/handler ./app/portfolio/... ./app/community/... ./app/formula/infrastructure/parser ./app/formula/tests` 通过。网关处理器和公式 HTTP 测试通过 |
| 前端单测 | [测试输出](evidence/test/unit-fe3.log)。`npm run lint`、`node_modules/.bin/tsc --noEmit -p tsconfig.json` 通过。按锁文件安装后先构建单测需要的网页目录，再执行 `node --test scripts/*.test.mjs`，105/105 |
| 加载与交互 | [生产包加载](evidence/test/final-load.log) 14/14、[跨宽度及乱序](evidence/test/final-nav.log) 9/9、[访客与行情](evidence/test/final-dashboard.log) 7/7、[逐帧与 ETF](evidence/test/frames.log) 7/7。具体命令见下方 |
| 独立构建 | [后端](evidence/test/build-be.log)三项 Linux amd64 服务构建成功。[前端](evidence/test/build-fe4.log)生产构建及 4 项网页检查通过 |

```sh
# 前端测试目录，联调服务与预览服务各自独立
npm ci --offline --no-audit --no-fund
export QUANTLAB_BROWSER_URL=http://127.0.0.1:5297
SHOTS="$E/loading3" node scripts/loading.browser.mjs
node "$E/navigation-2.mjs"
node "$E/dashboard-3.mjs"
SHOTS="$E/loading3" node "$E/frames.mjs"
QUANTLAB_BROWSER_URL=http://127.0.0.1:5296 node scripts/research-acceptance.browser.mjs reachable touchControls keyLinks desktopKeys
node --test --test-concurrency=1 scripts/{market-overview-date,fund-rankings,stock-sidebar,quote-workspace}.browser.mjs
node --test --test-name-pattern='signed-in short list' scripts/stock-sidebar.browser.mjs
node --test scripts/stock-sidebar.browser.mjs

# 前端构建目录
npm ci --offline --no-audit --no-fund
VITE_FORWARD_ENABLED=true npm run build
COPYFILE_DISABLE=1 tar -czf dist-web.tgz dist

# 后端构建目录
export GOOS=linux GOARCH=amd64 CGO_ENABLED=0 GOPROXY=off
set -e
go version
go env GOOS GOARCH CGO_ENABLED
mkdir -p dist
for service in community formula gateway; do go build -p 3 -trimpath -ldflags='-s -w' -o dist/$service ./app/$service; done
COPYFILE_DISABLE=1 tar -czf dist-linux-amd64.tgz dist
```

初次直接打包带有 macOS 扩展属性文件。交付归档重新从各自构建目录的 dist 打包并排除这些元数据。下表是[最终逐文件校验结果](evidence/test/artifacts.txt)，以此处摘要为准。运行路径和源码树登记在 [isolation.json](isolation.json)，依赖锁摘要及运行编号在 [gates.json](gates.json)。

| 文件 | SHA-256 |
| --- | --- |
| `dist-linux-amd64.tgz` | `6499a3f5bc095646579ed5e1a14c81bf2db48af4e4f13b73587f990513dd6ecf` |
| `dist-web.tgz` | `d92aa2a14d4fcc24a1a69eef1c2f199527af5302db2145158f204ed9554af8ea` |
