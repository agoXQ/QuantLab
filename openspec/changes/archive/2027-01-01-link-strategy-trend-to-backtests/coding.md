# 策略详情资产走势 · Coding 记录

2027-01-01，PRD v4 / TD v1，retained-v2 第 1 代。两仓均从已核实的 origin/dev 在独立工作树实现。只提交本次修改，未合入主干，未发布，未修改生产数据。本记录是开发验证，整版试合、测试、构建及产品验收另行记录。

|仓库|基线|开发提交|
|---|---|---|
|QuantLab|`fe798b2f9f40417e8a89e82c29a6ac4cbb86e54e`|`eb059e1318f014ccf0c21a932ec2c7c118359252`|
|QuantLab-FE|`7259c8c1469c9649bce7efe3b765df0f7748489b`|`c6dca93f01e372acbb5678b89335202e47cd1202`|

[原始回归和耗时记录](evidence/coding-runs.txt) · Chromium 实测页面使用合成数据，[320](evidence/coding-320.png)、[375](evidence/coding-375.png)、[1095](evidence/coding-1095.png)、[1440](evidence/coding-1440.png)。

## 逐任务证据

先在开发基线上运行行为断言。前端使用新增浏览器脚本，旧实现 2.1 至 4.2 及两种 5.1 规模的 10 个用例均按行为断言失败。后续按实现补充纯函数、故障与布局验证。后端先单独验证原有覆盖和投影读法、旧路由，保留新预期。下表回归栏列出通过的用例。

|项|失败断言|最小实现与整理|回归结果|
|---|---|---|---|
|1.1|批次汇总得到 7 有效、3 缺失、0 无效，漏掉缺码和坏修订，最后缺口在 4 日而非 9 日|独立只读 index-coverage.sql 按交易日输出数量及 gaps，补充 MARKET_BACKFILL.md|TestIndexCoverageBySymbol 验 10 日，2 有效、4 缺失、4 无效，逐日匹配无批次、缺码、撤销、重复、投影不符和部分更正。采集回归含锁、空响应、冷却、预算、原子替换及重启|
|1.2|直接读投影误收 1 月 6–9 日，期望只剩 10 日|应用定义只读端口，组合根注入现有行情库，单 SQL 快照选最新可见完整修订，核查唯一对象和收盘。拒绝非正及超出浮点表示范围的价格|TestBenchmarkRejectsUntrustedCloses、TestBenchmarkRange、TestTrendService 覆盖撤销不穿透、0/1/242/1697 日、错误、取消、超时、未注入行情。原回测与模拟盘回归|
|1.3|新增路由在旧网关对匿名、坏参数及越权均为 404，期望 401、400、403|追加 GetBenchmark，生成 Go 存根并同步服务封装。网关和 RPC 均校验所有者。旧网关辅助函数允许无主任务，本路由额外要求精确相等。私有响应禁止缓存|TestTrendRouteAuth、TestTrendGatewayContract、TestTrendService 验本人 200、缺失 404、错误身份、非法 ID、未完成、无价格、不支持、无本金、旧 RPC 500、暂时失败 503 / 50006。拒绝不查行情。旧接口沿用原响应|
|2.1|旧页缺 spark 时 #269 面板 0 个，期望 1|从已核实摘要选任务，完整报告不依赖采样。主版本与记录范围分别处理|2.1、row-returns、partial-counts、trend-scope、trend-retry，重复摘要、零值、999/1000 边界、版本、分页与链接|
|2.2|618 宽展开后请求为 []，应仅取 #269 报告及指数各一次|按用户、策略、版本、任务隔离查询。折叠不预取，身份冲突清除，只有暂时失败时才用可核验采样|2.2、report-switch、denial-*、trend-user、trend-denied、trend-view、gap-bad，迟到 #243 不覆盖 #231，采样重试恢复、换号及退出清空|
|2.3|可选行没有键盘入口，期望 1 个|行与按钮联动，详情阻止冒泡。定位按当前过滤范围翻页聚焦。只改变图表选择|2.3、truncated-manual、layout-stress、layout-grid、trend-scope、diff-*。修复长任务号在 1000 宽双栏溢出。可回第 2 页，失败及在途不可选|
|3.1|旧曲线缺少最高 120.00 万等图内标注|先验日期与金额，再以十进制等尺度整数交叉乘积比较前缀涨跌。回撤不符仅隐藏相关区间|3.1、gap-mismatch、gap-bad。100/120/90/117 得 −25% 与 +30%，金额 −30/+27，平局取先，含零与单向、异常序列|
|3.2|旧图缺少 3 天收复前高|谷底后首个恢复到峰值的交易日，按日历日计算时间差。独立计算期末回撤|3.2、3.1、first-and-last。跨月跨年、未收复、无回撤、末点新高和 −2.50%|
|3.3|旧图缺少可逐日读数的键盘焦点图层|SVG 共轴、分段着色、同点合并、实测文字宽度分层排布，提供键盘读数和文本描述|3.3、responsive-normal/flat/coincident、3.1、3.2，鼠标、触摸、方向键、Esc。八种宽度三种曲线无标注相交及页级溢出，切换系统明暗偏好，沿用应用深色外观|
|4.1|首末指数 4000/4400，旧图没有基线|图例三态，按同日收盘和任务本金折算，策略与指数共用金额域，独立计算超额|4.1、gateway、first-and-last、gap-invalid/unsupported。100 万到 110 万、超额 +5 个百分点，首日 +3% 保留，90 万时盈亏 −10 万|
|4.2|旧图无断线子路径。追加断言复现关掉基线未中止请求、孤立价格 0 个而非 2 个|缺价保持空位，独立绘制孤点，禁用时显式取消在途请求。基准失败可单独重试|4.2、benchmark-retry、close-market、cancel-in-flight、gap-range、denial-*。中间断线、末日无超额，关闭跨任务保持，503 不重取报告|
|5.1|旧页 242 与 1697 日夹具均缺少完整报告与指数请求|网关测试以可选 TREND_CONTRACT_OUT 输出合成 HTTP 包，前端 TREND_CONTRACT 消费 data。100 行夹具记录首图和切换耗时，增加响应式及乱序验证|gateway、5.1-242/1697、report-switch、close-market、benchmark-retry、denial-*，两仓独立来源核对，采集另记。覆盖契约传递和边界替身，不含线上或真实集群联调|

## 运行方法和结果

### 后端

Go 1.25.0，darwin/arm64。系统 protoc 的动态库不可用，使用 /private/tmp/qlq-protoc-33/bin/protoc 33.2。重新生成后两个文件的 SHA-256 完全一致。保留原 RPC 顺序，新增方法和消息放在尾部。验证了旧报告映射中的 total_asset、return_rate 与 drawdown。新增行情接口只用本地行情 SQL 与已有身份上下文。

独立 PostgreSQL 容器 ql-trend-0101-pg，127.0.0.1:54974。TREND_TEST_DSN、MARKET_INGEST_TEST_DSN、MARKET_DRILL_TEST_DSN 分别指向 ql_trend_test、ql_ingest_test 与空库 tdx_drill_ingest。数据库连接串不保存。运行时调整临时采集库连接名后重跑，首次鉴权错误不作失败证据。开发验证后容器已关闭。

```sh
go test -count=1 ./app/backtest/infrastructure/marketdata ./app/gateway/interfaces/handler -run 'Test(IndexCoverageBySymbol|BenchmarkRejectsUntrustedCloses|TrendRouteAuth)'
/private/tmp/qlq-protoc-33/bin/protoc -I . --go_out=. --go_opt=module=github.com/agoXQ/QuantLab --go-grpc_out=. --go-grpc_opt=module=github.com/agoXQ/QuantLab api/backtest/v1/backtest.proto
export TREND_CONTRACT_OUT=/private/tmp/qltr10-contract.json
go test -count=1 ./app/backtest/... ./app/gateway/... ./cmd/market-backfill/...
go test -count=1 ./app/market/infrastructure/postgres/market_ingest -run 'TestHistoricalDayReplacementIsAtomic|TestDailyPublication|TestExpandedDaily' -v
go vet ./app/backtest/... ./app/gateway/...
go test -v -count=1 ./app/backtest/infrastructure/marketdata -run 'TestBenchmark|TestIndexCoverage'
```

回测、网关和历史补录共 25 个有测试的包通过。无测试文件的包只计编译。独立采集集成 4 项、最终行情专项 3 项和 vet 通过。对测试库以外的可选集成依赖不声明覆盖。网关使用服务替身导出实际 Gin 序列化响应，前端 gateway 用例读取该文件。服务逻辑与 PostgreSQL 适配器分别验证。新网关遇旧 RPC 返回 500，策略图独立可见。旧网关缺路径时 404 清空私有走势。部署顺序仍为回测、网关、前端。

### 前端

Node 26.9.0，Playwright 1.61.0，Chromium，Vite 7.3.5。沿用锁文件及现有包，npm ci --offline --no-audit --no-fund。单独终端用 ./node_modules/.bin/vite --host 127.0.0.1 --port 5286 --strictPort，API 由用例夹具拦截。下列静态检查在提交前执行，ESLint 范围为本次变动脚本与 TS 文件。

```sh
export QUANTLAB_BROWSER_URL=http://127.0.0.1:5286
export TREND_CONTRACT=/private/tmp/qltr10-contract.json TREND_SHOTS=/private/tmp/qltr10-shot
./node_modules/.bin/tsc --noEmit
./node_modules/.bin/eslint $(git ls-files -mo --exclude-standard | grep -E '\.(ts|tsx|mjs)$')
node --test scripts/strategy-{review,trend}.test.mjs
node scripts/strategy-trend.browser.mjs
node scripts/strategy-review.browser.mjs
node scripts/strategy-trend.browser.mjs 5.1-242 5.1-1697
TREND_ONLY=1 node scripts/strategy-trend.browser.mjs 5.1-242 5.1-1697
```

类型和改动文件 ESLint 通过。单元 18/18，新增浏览器 29/29，既有策略浏览器 45/45。测试修正包括拒绝后直接等待清空提示，断线子路径改验 SVG 命令和独立点。既有采样回归显式模拟 503，原展开零报告断言随 D3 改为每次只读目标报告。未通过的中间结果均重跑，未作产品验收。视口宽 320、375、390、550、618、768、1095、1440，三类走势，明暗系统偏好下以现有深色应用实际效果为准。

## 性能观察

两种规模均为 100 条任务，按组独立运行。原版在实现前使用 TREND_ORIGINAL=1 运行同名规模用例。首图从打开页面到目标图层可见，5 次含首次及 4 次重开。切换从点击行到目标报告链接和图层出现，6 次。下表为最近秩 p50 / p95，单位毫秒，样本少时 p95 即最大样本。请求列为每次操作新增报告与指数 GET 数量，字节列为两种响应 data 的未压缩 JSON 平均字节数，不包含共同的列表、外层包或网络开销。原版无任务切换。仅策略组使用未指定基准的任务。

|点数|组别|首图|切换|请求|字节|
|---|---|---|---|---|---|
|242|原版采样|828 / 1159|—|0|0|
|1697|原版采样|861 / 923|—|0|0|
|242|仅策略|889 / 1028|82 / 114|1|27888|
|1697|仅策略|912 / 983|81 / 135|1|189627|
|242|策略与指数|905 / 1164|107 / 158|2|37926|
|1697|策略与指数|980 / 1242|89 / 158|2|259320|

1697 日叠加时首图中位比仅策略增加 68 毫秒，额外约 70 KB。切换后检查报告链接、图表任务与唯一图层，延迟响应后旧图残留 0 次。无预取，折叠时完整报告和指数请求为 0，逐点读数不发请求。最终 EXPLAIN ANALYZE 对 242、1697 日各一次批量查询，用时 1.611 和 12.649 ms，命中 daily_price_pkey、idx_daily_revision_selection 和 idx_daily_revision_row_object。小型单码夹具由优化器选择主键范围索引。供应商请求为零。以上仅为隔离环境观察，未设生产延时合格线。

## 场景追踪

按 TD 的 22 个场景复核。相近场景由多项用例及代码走查共同覆盖，完整业务路径、跨服务运行与整版构建仍待 Test。特别是记录被实时移除和旧网关混布，开发阶段按范围查找与失效逻辑及替身响应核对。

|规格|场景|任务|用例与复核入口|
|---|---|---|---|
|AC-09|按任务显示累计收益|2.1|strategy-trend.test 2.1、row-returns|
|AC-09|走势来源和跳转|2.1|2.1、trend-view|
|AC-09|版本与全部范围|2.1|trend-scope、deep-link|
|AC-09|缺失和受限数据|2.2|trend-user、trend-denied、denial-*、partial-counts、gap-bad|
|AC-11|从记录切换任务|2.3|2.3、report-switch|
|AC-11|详情与不可选记录|2.3|2.3、row-returns、layout-grid|
|AC-11|从图表找回记录|2.3|2.3、truncated-manual|
|AC-11|跨版本与恢复默认|2.3|2.3、trend-scope、diff-*、old-version-backtest、verified-share|
|AC-11|快速切换与重试|2.2|report-switch、denial-*|
|AC-12|定位最高与最低|3.1|3.1、responsive-normal|
|AC-12|区间涨跌与时间顺序|3.1|3.1、strategy-trend.test 3.1|
|AC-12|并列与单向行情|3.1|strategy-trend.test 3.1、responsive-flat|
|AC-12|逐点读数与窄屏|3.3|3.3、responsive-*、3.1|
|AC-12|数据不足与口径不符|3.1|gap-bad、gap-mismatch、strategy-trend.test 3.1|
|AC-12|按需读取|2.2|2.2、5.1-*、4.1|
|AC-13|收复前高与区间时长|3.2|3.2、strategy-trend.test 3.2|
|AC-13|未收复与无需收复|3.2|3.1、3.2、strategy-trend.test 3.2|
|AC-13|期末资产与期末回撤|3.2|3.1、first-and-last、strategy-trend.test 3.2|
|AC-14|同本金指数曲线|4.1|4.1、gateway、first-and-last|
|AC-14|本金线与关闭叠加|4.1|4.1、first-and-last、cancel-in-flight|
|AC-14|任务切换与对齐|4.2|close-market、report-switch、5.1-*|
|AC-14|基线缺失|4.2|4.2、gap-*、benchmark-retry、denial-*、TestBenchmarkRejectsUntrustedCloses|

## 维护交接

[TD 实查](evidence/index-maintenance.md)记录 2020–2026 年 1694 / 1697 日，2020-01-02、03、06 无价格、批次和发布修订。DaoShare 当时历史探测三日四码 12/12 可得。未改定时器、未人工补录。原作业预计 2027-01-02 01:15 北京时间触发，其完成后按[固定窗口 SQL](evidence/index-verify.sql)核 1697/1697、12/12、0 缺口，再运行后端 deploy/production/index-coverage.sql 看动态逐日原因。仍有缺失按维护交接核查，专项生产操作须另行授权。此项保持待验，不把可获取、调度或开发夹具当作生产已补齐。
