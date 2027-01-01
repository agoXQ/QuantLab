# 策略资产走势联动与基线 · 整版测试报告

2027-01-01，北京时间。PRD v4、TD v1 的 5 组 AC、22 个场景通过。两仓候选均待产品验收。历史行情补录待复核。未合入、未发布。

## 环境与版本

macOS arm64，Go 1.25.0，Docker PostgreSQL 16.16，Node 26.9.0，npm 11.19.1，Playwright 1.61.0 Chromium。后端 H 为 c85d8002，前端 H 为 7269807a。使用独立的 test、build 两份导出，分别核对树、依赖锁、运行 ID 和制品。完整标识见文末。生产仅查询版本、调度和行情覆盖。测试库、用户、任务和日期均为隔离夹具，临时服务已关闭。

[预先登记的判据](evidence/test-01/expected.md) · [复验命令及运行目录](evidence/test-01/commands.md) · [验收规格](specs/strategy-detail-review/spec.md) · [开发记录](coding.md)

## AC、场景、命令、预期、实测、结论与证据

以下字母对应命令记录和同目录的原始输出。

- B 用 go test 覆盖 backtest、gateway、market-backfill，[25 个包通过](evidence/test-01/b-unit.log)。另验 [4 个采集与撤销场景](evidence/test-01/b-market.log)、[3 个行情查询场景](evidence/test-01/b-sql.log)、[3 包定向竞态](evidence/test-01/b-race.log) 和 go vet。未对无关服务做全仓竞态测试。
- F 用 npm ci、npm run build、node --test scripts/*.test.mjs、npm run lint。[144/144](evidence/test-01/f-unit.log) 通过，lint 成功。[测试目录](evidence/test-01/f-test-build.log)和[构建目录](evidence/test-01/f-build.log)均通过 TypeScript、Vite 和 5 个 dist 路径检查。
- T 用 Playwright 执行[走势 29/29](evidence/test-01/f-trend.log)、[原策略 45/45](evidence/test-01/f-review.log)及[社区板块交互](evidence/test-01/f-boards.log)。网关用例消费后端导出的 [benchmark.json](evidence/test-01/benchmark.json)。宽度 320、375、390、550、618、768、1095、1440，普通、平盘和标注重合路径。截图为合成数据，[320](evidence/test-01/screenshot-320.png)、[375](evidence/test-01/screenshot-375.png)、[1095](evidence/test-01/screenshot-1095.png)、[1440](evidence/test-01/screenshot-1440.png)。
- J 用 go test -overlay 和 Playwright 连接本机 Gin、gRPC、回测逻辑和 PostgreSQL。合成身份、任务、报告和策略列表，报告及指数通过实际接口读取。验证未登录 401、他人任务 403、本人 200，1 月 5 日行情撤销后两段路径。375、1095、1440 的[开发服务器](evidence/test-01/joined.log)和[构建预览](evidence/test-01/joined-dist.log)均通过。另以 [edge](evidence/test-01/edge.log)、[N](evidence/test-01/narrow.log) 在构建预览验证缺值、旧 RPC 错误、手选行删除、状态刷新和无采样重试。
- L 从实际生产提交导出的旧前端读取[原网关](evidence/test-01/legacy-oldB11.log)和[候选网关](evidence/test-01/legacy-btest11.log)。RPC 固定同一组样本，摘要及报告 JSON 相同，401、403、跨用户列表拒绝一致，旧端零指数请求。新端遇 404 保守清图，遇 500 未实现可保留策略并重试指数。
- O 用 node oracle.mjs 对 5 种金额的全部 6 点排列逐个枚举点对。核对峰谷、涨跌、起止、日期差、收复、末日回撤、正基数和 6 种缺价位置。[15,625 组通过](evidence/test-01/oracle.log)。

|AC 与场景|任务和层级|预期|实测与命令索引|结论|
|---|---|---|---|---|
|AC-09 · 按任务显示累计收益|2.1 单元|混入其他版本同号摘要、重复摘要、失败 #255 和真实零值，断言仅有效值及 0.00% 可见，其余为 —。|相同任务摘要须唯一且匹配版本。零收益保留，失效项无伪收益。F、T 2.1、L|通过|
|AC-09 · 走势来源和跳转|2.1 组件|内容宽度 999/1000 下分别折叠/展开，点击查看报告进入 #269，展开不改筛选。|999/1000 折叠边界正确。无采样仍保留 #269 和报告地址。T 2.1、J|通过|
|AC-09 · 版本与全部范围|2.1 组件|延迟 v1 后切 v2 再切全部，断言仍为 v2 最近完成任务，无混线。|版本切换和全版本查询保持当前来源，旧响应未回写。T report-switch、原策略回归|通过|
|AC-09 · 缺失和受限数据|2.2 组件|注入换号、403、next_cursor、无效 spark 及无报告，断言不漏数据、不退到旧任务，截断有说明。|拒绝、换号清空。截断有提示，无报告不算走势。T denial、truncated-manual、N、edge|通过|
|AC-11 · 从记录切换任务|2.3 组件|从 #269 点选或键盘选 #243，只有 #243 被选中，重复激活仍可定位。|鼠标和空格可选 #243，只有一行高亮。T 2.3、J|通过|
|AC-11 · 详情与不可选记录|2.3 组件|点击失败、运行中、无报告及其他行详情，当前走势不换，详情路由正确。|失败、运行中和无报告行无选择入口，详情独立跳转。T 2.3、J、N|通过|
|AC-11 · 从图表找回记录|2.3 组件|第 6 行翻页后定位回第 2 页，移除该行后不越界、不放宽范围。|第 2 页 #207 获焦。另测 #211 删除后收回越界页并提示记录消失。T 2.3、edge|通过|
|AC-11 · 跨版本与恢复默认|2.3 组件|v2 主预览手选 v1 再恢复，核对 URL、分享、执行、对比、版本统计不变。|主版本 v2 下查看 v1，URL 保持，能恢复 #269。分享、执行和版本入口回归通过。J、T、原策略回归|通过|
|AC-11 · 快速切换与重试|2.2 组件|令 #231 失败、#243 迟到，重试只恢复 #231。拒绝时连采样也清空。|延迟、取消和报告重试后没有旧图，拒绝后采样也清除。T report-switch、cancel-in-flight、denial、N|通过|
|AC-12 · 定位最高与最低|3.1 单元与组件|100、120、90、117 同时标 120 和 90，重复值取首次，不出现指标按钮。|最高 120、最低 90，重复值首日优先，图内直接标注。F、T 3.1、O|通过|
|AC-12 · 区间涨跌与时间顺序|3.1 单元与组件|100、120、90、117 得第 2→3 点 −25%、第 3→4 点 +30%，差额 −30、+27，浮层含区间。|回撤 −25% 和涨幅 +30% 分属相邻两段，金额差和起止正确。F、T 3.1、J|通过|
|AC-12 · 并列与单向行情|3.1 单元|100、120、90、108 首段 +20% 优先，平盘为零，单向、零基数不产生无穷。|等比涨幅保留首段，平盘无区间，全零缺基数，跌零时保留回撤前峰。F、O|通过|
|AC-12 · 逐点读数与窄屏|3.3 浏览器|触屏、鼠标、左右键、Esc，320 至 1440 宽度下四项可读，无遮挡或页级溢出。|读点、触摸区间、键盘和 Esc 通过，8 宽度 × 3 曲线无标注重叠或越界。T 3.3、responsive、N|通过|
|AC-12 · 数据不足与口径不符|3.1 单元与组件|注入单点、乱序、重复日期、无效金额和回撤不符，核对提示、报告入口及局部降级。|无效序列拒算，回撤不符仅隐藏相关标注。逐点缺值显示 —。F、T、edge|通过|
|AC-12 · 按需读取|2.2 网络拦截|折叠零次，初次展开一次报告，读点或切基线不再加载报告。|折叠零请求，展开一次报告和一次指数，读点、关闭和本金模式不追加请求。T 2.2、close-market、P|通过|
|AC-13 · 收复前高与区间时长|3.2 单元与组件|1 月 2/5/6/8 日为 120/90/119/120，回撤和收复各 3 天，菱形只在 8 日。|1 月 8 日首次收复，前峰到谷底与谷底到收复各为 3 个自然日。F、T 3.2、J、O|通过|
|AC-13 · 未收复与无需收复|3.2 单元与组件|同组截止 6 日显示未收复，切到单调上涨后消失。|截止谷底后未回峰与单调上涨区分，切换清除不适用标签。F、T 3.2、O|通过|
|AC-13 · 期末资产与期末回撤|3.2 单元与组件|最高 120、末值 117、收益 +17% 显示 −2.50%，末点创新高为零，全零或采样无推断。|117 对 120 的期末回撤为 −2.50%，新高为零，最高为零无可用比率。F、T、O|通过|
|AC-14 · 同本金指数曲线|4.1 契约与组件|100 万、4000→4400、策略 +15%，虚线到 110 万，差 +5.00 个百分点。首日实际收益不可抹零。|基准 4000→4400 折算 110 万。+15% 样例差 5 个百分点，联调 +17% 样例差 7 个百分点。F、T 4.1、J|通过|
|AC-14 · 本金线与关闭叠加|4.1 组件|期末 90、本金 100，水平线为 100、盈亏 −10 万。关闭无指数请求和残留图例。|本金模式金额差和关闭状态正确，关闭后晚到的指数未重新显示。F、T 4.1、close-market|通过|
|AC-14 · 任务切换与对齐|4.2 浏览器|跨版本乱序返回后核对新日期及本金，切到关闭不自动恢复，窄屏图例折行。|跨版本按新本金及日期重算，200 万本金样例盈亏 40 万。窄屏图例换行。T 4.2、J|通过|
|AC-14 · 基线缺失|4.2 集成与组件|缺首日禁指数，缺中日断线，缺末日无期末超额，缺本金禁两类，503 仅重试指数，策略独立可看。|首缺不启用，中缺断线，尾缺无超额。撤销日未返回。指数失败可单独重试。B、F、T gap、benchmark-retry、J、edge|通过|

### 性能与请求

P 同机按原版、仅策略、叠加顺序各测 100 条任务，首图含首次打开和 4 次重新打开，切换 6 次，最近秩 p50 / p95，单位毫秒。样本少，p95 为该组最大值。每次新增请求及字节仅统计完整报告与基准的未压缩 JSON 数据，不含共用列表、外壳及传输开销。[原版](evidence/test-01/perf-original.log) · [仅策略](evidence/test-01/perf-strategy.log) · [叠加](evidence/test-01/perf-index.log)

|点数|组别|首图|切换|请求|字节|
|---|---|---|---|---|---|
|242|原版采样|941 / 1713|—|0|0|
|1697|原版采样|903 / 1039|—|0|0|
|242|仅策略|883 / 1157|78 / 131|1|27888|
|1697|仅策略|869 / 1028|81 / 104|1|189627|
|242|策略和指数|934 / 1159|81 / 117|2|37926|
|1697|策略和指数|909 / 1057|98 / 130|2|259320|

1697 点叠加相对仅策略多 1 次请求、69,693 字节，首图中位约多 39 ms，切换约多 16 ms。对照原版首图中位相差约 6 ms。没有观察到旧图残留。无绝对延时门槛，小样本与本地模拟无法推断生产 SLA。SQL 批量查价 242 和 1697 日分别 4.417 和 33.596 ms，命中 daily_price_pkey、idx_daily_revision_selection 和 idx_daily_revision_row_object。详情路径未调用供应商。

## 遗留风险及复验

1. [首次前端单测](evidence/test-01/f-unit-no-dist.log) 143/144，未生成 dist 时静态资源返回 404。保留[原导出](evidence/test-01/f-export-test-01.out)，新导出先建 dist 再测，通过 144 项。首次联调 overlay 挂在不存在的物理包目录，vet 无法进入，[保留首轮](evidence/test-01/joined-01/)。测试桥接改挂真实包后两组重跑通过。
2. [首次独立枚举](evidence/test-01/oracle-first.log) 把所有较早的正值都视作回撤前峰。90→100→0 的百分比同为 −100%，但 90 不是前峰。按 PRD 的收复前高和 TD D4，在合格前峰和前谷之间使用最早结束、最早开始规则。[修订脚本](evidence/test-01/oracle.mjs)显式断言跌零后回到 90 不算收复，回到 100 才算。仅修订测试预期，两个产品 H 未变。
3. [20:59 只读核查](evidence/test-01/index.log) 固定 2020–2026 范围，沪深 300 为 1694/1697。2020-01-02、03、06 三日四码 0/12 有效。[设计阶段核查](evidence/index-maintenance.md) DaoShare 可返回 12/12。缺行情处理通过，实际补录仍待验证。历史定时器 active，上次服务失败，下一次计划 2027-01-02 01:15 北京时间。运行后用[验收 SQL](evidence/index-verify.sql)复核 1697/1697、12/12 和缺口 0，仍有缺失则按维护方案查原尝试和批次。未触发生产采集或写入。
4. 后续合入前须重读主干、实装修订和未决操作。后端先回测再网关，鉴权和基准通过后再切前端。没有执行生产切换或回滚演练。

## 整版清单与验证（retained-v2 生产交付）

每个目标唯一成员均为 `link-strategy-trend-to-backtests`。两目标均采用 refs/heads/dev，手动发布。首次试合遇社区需求并发归档，保留 [attempt-01](evidence/test-01/attempt-01/)。归档后重读两仓 status、plan，无待处理发布。生产后端实际提交与归档主干仅有 [OpenSpec 归档差异](evidence/test-01/archive-diff.log)，应用差集为空。[冻结前](evidence/test-01/before-freeze.log)与[回归时复核](evidence/test-01/post-test.log)的主干、前端链接、后端回执、运行中二进制与磁盘一致。

[后端 16 文件](evidence/test-01/b-diff.log)与开发差异摘要相同。[前端 14 文件](evidence/test-01/f-diff.log)与开发补丁的 stable patch-id 一致，和社区的共同文件 src/types/index.ts 无重叠编辑，未引入额外解决改动。试合阶段[后端](evidence/test-01/b-compat.log)及[前端](evidence/test-01/f-compat.log)回归通过，冻结后再次覆盖社区、策略详情与版本差异、分享、选股训练及模拟盘入口。

### QuantLab · prod/quantlab.wang/backend

- 生产修订 `boards-c4e49443-0101-03`。实装为 `c4e49443290cf80222bcc446f8daaf26d8737269`。下列 P 采用应用等价的归档提交，实装提交保持原记录。
- P 与 M 均为 `981c99bf189d4f48ce815e49e3636b642f35dac4`。开发来源 `eb059e1318f014ccf0c21a932ec2c7c118359252`。
- 整版 R `0a4f09d290bb51c57fcf8a473a77f9fd4e3df5b1e67f2fd14da7cc66a59417ec`
- 候选 H `c85d80021914a745384a5e5783bf53e70b70c6b0`，树 `3ebb3984d2180b0c3cce6b5eeba5dd96caddeee3`。
- test 运行 `7340de46253d4ba691491e3062bdebdc`，目录 `/Users/agoxq/.devflow/worktrees/ql-trend-0101/test-01/b-c85d8002-test`。
- build 运行 `b9b27367f2824c888addd53a5325b3d2`，目录 `/Users/agoxq/.devflow/worktrees/ql-trend-0101/test-01/b-c85d8002-build`。
- 制品 `/Users/agoxq/.devflow/worktrees/ql-trend-0101/test-01/trend-c85d8002.tar.gz`，SHA-256 `29626872789f718bde4c15da241f76a36d0f3630d449a31693dd62ed5554d68e`。包根为 backtest、gateway，Linux amd64，CGO 关闭。
- [整版回执](evidence/test-01/b-freeze.out) · [test 导出](evidence/test-01/b-export-test.out) · [build 导出](evidence/test-01/b-export-build.out) · [制品摘要](evidence/test-01/b-artifact.sha256)

### QuantLab-FE · prod/quantlab.wang/web

- 生产修订 `web-boards-7d624ab0-0101-03`。实装与 M 相同。
- P 与 M 均为 `7d624ab0169e95398eae6de1acb94d8124d05836`。开发来源 `c6dca93f01e372acbb5678b89335202e47cd1202`。
- 整版 R `473b55159687775a590b2c7ce8146dfb5ced7e1b4e0370f59cc8db4407c84236`
- 候选 H `7269807aa4487def04df58217e592728908dcd11`，树 `d3f618a94da0896fd957aedffbe7f1d72427792c`。
- test 运行 `62244f27b986447b8e071fc89fdd2218`，目录 `/Users/agoxq/.devflow/worktrees/ql-trend-0101/test-01/f-7269807a-test-02`。
- build 运行 `d5e1623015a94281a5682f6e1ce0aa5c`，目录 `/Users/agoxq/.devflow/worktrees/ql-trend-0101/test-01/f-7269807a-build`。
- 制品 `/Users/agoxq/.devflow/worktrees/ql-trend-0101/test-01/trend-7269807a.tar.gz`，SHA-256 `cf54abb6cfae96a068f38b9d33914af1ab73f810b07197f2f761563307b35be3`。包根有 index.html 与 assets。
- [整版回执](evidence/test-01/f-freeze.out) · [test 导出](evidence/test-01/f-export-test.out) · [build 导出](evidence/test-01/f-export-build.out) · [制品摘要](evidence/test-01/f-artifact.sha256)

[独立复算](evidence/test-01/verify.log) 通过。两个包逐文件和构建输出一致，前端 133 文件与测试目录 dist 也逐一相同。[静态文件摘要](evidence/test-01/dist.sha256)。测试、构建依赖锁 SHA-256 如下。

- go.mod `a89e380ce25c63ab5051539c6039df1a0403e2b985849c52aee62924f77e8110`
- go.sum `a4a05f77d4f65d917b8f7bc4c426392f9c6b74a3048982dce7ddd875add72c44`
- package-lock.json `0d38f6305b3baf52f5d7d1c94d44eb63d7951d6c4587683a2ecfd4239cb2f0d9`
