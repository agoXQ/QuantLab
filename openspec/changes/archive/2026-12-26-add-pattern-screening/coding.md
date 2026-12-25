# 形态选股实现记录

基线 QuantLab e5d679d、QuantLab-FE 8de3996。未提交的双仓改动。用户追加确认“增加独立的历史样本模式，默认仍用正式批次”。显式 sample 请求只用配置的 PatternSampleVersion，生产配置生成器清除该项。正式路径不自动回退。两个入口共用评分，样本因子来自指定版本的日线本身。正式路径只读批次和独立因子表。

## 行为与回归

以行为组记录测试。首轮领域测试因缺少 Bar/Extract 无法编译，网关 TestPatternEndpoints 先复现 404，前端测试先因缺少 pattern.ts 无法加载。另有若干场景在实现后补测，并非每个任务均单独留有 Red 断言。

|任务|验证位置与结果|
|---|---|
|1.1|本地只读数据库核查确认缺少正式表。TestPatternDatabase 使用会话临时表验证正式路径。|
|1.2|TestSimilarity 覆盖 9、10、60、61 和预热，TestPatternDatabase 验证最新未完成批次不会进入参考。|
|1.3|domain/pattern 的同形异幅、平线、异量和相同序列测试通过。|
|1.4|TestWeightsAndRounding 与 TestPatternDatabase 验证加权、半入、同分排序、超过 50 项。|
|1.5|批量查询和临时表测试验证单次排除、参考剔除、游客去重，登录自选只依据调用者。|
|2.1|网关 TestPatternEndpoints、TestPatternWatchlistInput 覆盖未配置、身份字段、过期身份与超时。只读临时表覆盖修订冲突。|
|2.2|scripts/pattern.test.mjs 覆盖反向框选和叠加归一化，浏览器实测 18 根。独立弹窗保留原图。|
|2.3|历史样本查询含覆盖统计，最低分改为 100 后零命中，空自选提示切换。|
|2.4|浏览器并排、叠加、取消、调整权重以及打开新窗口返回通过。用户变化通过组件 key 隔离。|
|3.1|历史样本首屏 30 次 P95 3426 ms，单次进程内存日志 Sys 约 113 MiB，非峰值。|
|3.2|固定序列测试与浦发银行样本对比走查。未做独立用户盲评。按 Market、Gateway、前端顺序交付，异常先关闭前端入口。|

回归执行 go test -count=1 ./app/market/... ./app/gateway/...、go vet ./app/market/... ./app/gateway/...、node --test scripts/pattern.test.mjs scripts/formula-availability.test.mjs、tsc --noEmit、隔离副本 npm run build。数据库测试需要 PATTERN_TEST_DSN 指向允许建临时表的 PostgreSQL。仅使用临时表写入夹具，不修改业务表。前端 npm run lint 缺少 ESLint，另用临时 ESLint 9 和 typescript-eslint 推荐规则检查改动 TS 文件。

## 补充反向验证

以 go test -overlay 在临时副本注入错误，再用原始实现回归。1.1 有效候选存在时误报不可用、1.2 接受 9 根、1.4 改成向下取整、1.5 包含参考标的、2.1 跳过修订检查、2.3 过滤等于阈值的样本、3.2 展示第 51 名均触发断言失败。1.3 将首末收益特征清零时原测试未捕获，已补 TestAmplitudeReturn，错误副本失败，原始实现通过。以上为事后测试有效性验证，未替代开发顺序记录。

前端 2.2 的框选与归一化测试起初缺少模块，2.4 的返回与取消仅做浏览器功能验证。3.1 性能评估为直接测量，没有先故意制造性能退化。表中没有独立失败证据的项目保留缺口，不以模块加载失败或虚构断言代替。

## 补充行为测试与最终复验

在已完成浏览器验证的基础上，针对 2.2 拖动越界、2.4 请求身份和取消、3.1 第 29 个观测值超限增加独立断言。首次 node --test scripts/pattern.test.mjs 三项 AssertionError。随后抽取 barIndex、canPublish，新增 scripts/pattern-budget.mjs。复跑 7 项通过，实测序列也通过预算函数。隔离前端生产构建、临时 ESLint 推荐规则通过。以上是事后补测，不追溯宣称所有代码都是测试先行。

## 2026-12-12 TD v2 任务 4.1，AC-1.3、AC-2.2

新增 scripts/market-data/capture_pattern.py 与 pattern_audit.py。仅采集公开历史数据，回放工具不访问数据库。python3 -m unittest discover -s scripts/market-data 首轮空行为 6 个断言失败，补充双基准诊断时预期 4 个差异而未报告，之后同日历缺口未拒绝、零锚点除零，原始价比对预期 12 项未返回。逐项实现后全套 11 个通过。git diff --check 通过。真实数据未通过，4.1 不勾选。

本地回放命令（tmp 下数据不入 Git，SHA-256 见 baostock-audit.json）

    python3 scripts/market-data/pattern_audit.py tmp/pattern-evidence/pairs tmp/pattern-evidence/raw.csv

原始价已核对 57452 项，退出 1，reconciliation failed。另用 diagnose 回放 tmp/pattern-evidence/suspension/000002.json。采集依赖 baostock==0.9.4，命令为 python3 scripts/market-data/capture_pattern.py <新目录> 2022-01-01 2026-12-11 600000 000002 000001 601166 600519 000858 600036 601318 000333 300750 600900 002415。补测区间 2015-11-01 至 2016-08-31。原始价 CSV 仅取生产 tushare-daily-raw-v1 同期正成交日的 stock_code、trade_date、open_price、high_price、low_price、close_price。

- raw.csv SHA-256 9770840ffe0476a5c4456485a36283002af8334406a382037f09e8af92cf3a83
- 停牌补样 SHA-256 416284e8ad74f3f42f47248e28a89d1db670586428d04358ac0c723de65c4d70

## 2026-12-12 TD v3 回归

- 4.1、4.6。先运行旧公式回放，万科 A 超差 2924 项，旧版退出 1。认证测试中旧实现拒绝有完整对账的比例异常。新实现按生效日取 fore，使用完整日历和真实原始价，单独校验截断窗口。复验 python3 scripts/market-data/pattern_audit.py tmp/pattern-evidence/pairs tmp/pattern-evidence/raw.csv 退出 0，见 baostock-v3.json。比例异常的无证据输入、过期日期和直接前复权超差继续被拒绝，事件修订改变摘要。旧 back-factor-reconciliation 失败保留在 v2 报告中，退出新版必需检查。
- 4.2。本机临时表首次建批无法返回版本，同日旧采集覆盖新版本测试预期拒绝但被接受。添加独立迁移、采集时间比较、串行化事务、覆盖、证据及不可变区间。PATTERN_TEST_DSN 指向本机，python -m unittest discover -s scripts/market-data 共 15 个通过，覆盖禁用异常裸事件、失败回滚、重复导入、撤销修订及乱序。
- 4.3。TestPatternDatabase 初次断言 missing snapshot fell back to Tushare。加入显式配置、区间联接、异常原始价校验和版本摘要后 go test -count=1 ./app/market/... ./app/gateway/... 与 go vet ./app/market/... ./app/gateway/... 通过，含临时表，跨生效日 10 元调整为 8 元。隔离数据库实际读到 97 个区间。
- 4.4。新增覆盖标签测试先返回空串，加入正式模式标签后 node --test scripts/pattern.test.mjs scripts/formula-availability.test.mjs 全部 8 项通过，tsc --noEmit、隔离 ESLint、隔离 npm run build 通过。Go 集成检查相同参考价格不同快照拒绝提交。浏览器验证见 test-report.md。
- 4.5。生产数据覆盖未达标，保留未勾选。压力测试只记录本地接口，未用合成数据替代正式验收。

## 2026-12-25 TD v4

后端 shared-v1 工作区 f762524 带原有未提交文件，见 daoshare-backend.sha256。与 origin/dev 1112ebf 交叉比较形态文件。前端 5df1e93 的独立工作树，候选 66fba2e。生产仅按用户许可读取 2026-05-06 至 12-24 共 160 个交易日的公开数据，在一次性 PostgreSQL 16 测试，未复制用户数据。环境变量 PATTERN_TEST_DSN 指向单独空 pattern_test，PATTERN_PERF_DSN 指向隔离行情快照。

|任务|失败行为与最小实现|回归|
|---|---|---|
|5.1|TestDaoPreview 在旧表存在但为空时返回 Unavailable。改为按已完成日、日线投影和修订验证。首次缺旧表属夹具错误，已补空表重跑。|当日完整、次日部分、行数不符及因子撤销通过。|
|5.2|同一失败用例无法返回 688017 的 80 根及预期 5/6/4/5.5。接入整股成交量、末日锚点和按代码合并读取。|TestDaoWindowBoundaries、历史截止与独立 SQL 四价比对通过。|
|5.3|TestDaoScreen 在准备参考时被旧数据源拒绝。按日期批读和停牌补足，对小池使用日期与修订数组配对。|53 只中 51 有效，1 停牌、1 缺因子。自选去重、前 50、排名及 5557 只逐股对照通过。|
|5.4|TestDaoSameDayChange 首次失败 daily projection contradicts withdrawal。校验更正对象及撤销，缓存限定 48 MiB 并绑定发布向量和公共池。|同日修订、撤销、重复加载、取消、并发与 race 通过。|
|5.5|TestPreviewDeadline 缺独立期限，TestPatternCallBudget 缺 2500/5500 ms，前端新来源显示空串。增加方法级期限及来源显示。|旧页面读取新服务，新页面模拟旧响应、503 重试、比较、重选通过。首次 JSX 括号缺失已修复。|
|5.6|旧站预览 504，全池 SQL 诊断 3.5 秒中止。前端分路径预算测试对超限错误放行。修正预算、合并小池查询、复用公共窗口。|浏览器 30 组见 daoshare-development.log。双请求、60 根、内存与旧页面回切冒烟通过。旧页兼容脚本最初重复打开同股弹窗，后又误用样本计数，修正脚本后单次端到端通过。未在生产切换。|

执行 go test -count=1 ./app/market/... ./app/gateway/...，go vet ./app/market/... ./app/gateway/...，go test -race 选取 patternstore、Market、Gateway 的相关用例。前端 npm ci --offline、node --test scripts/pattern.test.mjs、npm run build、node scripts/pattern-browser.mjs。浏览器夹具见 TestPatternRPCFixture 与 TestPatternHTTPFixture，分别设置 PATTERN_RPC_FIXTURE_DSN 与 PATTERN_BROWSER_FIXTURE=1，脚本通过 PLAYWRIGHT_PATH 指定本机 Playwright ES 模块。隔离数据与生产执行各自独立，未取用户账户或自选。
2026-12-25 基线整合后，npm run lint 在 pattern-browser.mjs 出现 13 个 no-undef。535e575 仅声明四个 Playwright 页面全局对象。旧导出不用于发布。

## 2026-12-25 回滚后性能修复（5.3、5.4、5.6）
用户要求优化全市场、回溯和预热并验证生产规模冷启动，授权独立只读限额探针，未授权替换线上版本。保留第二代失败回执。
- TestDaoSparseHistory 仅一根成交的新股旧实现触发 81 次索引范围扫描，改用代码与有效日期范围找最近成交后通过不超过 8 次的断言。生产 security 上市日期全为空，不能用作截断依据。
- TestDaoPreheat 原来没有公共窗口预热。后台使用单独只读一致性快照，预热最大 79 根，复用同版本窗口的尾部。测试隐藏因子表后仍能取得 49、29、79 根。
- TestDaoDenseBatches 最初夹具只有 54 只交易，补齐至 615 只交易后原实现读取 49 日使用 50 条含探针的语句。将完整批次按每组至多 8 日读取，更正日单独解析。回归通过。前后均保留单日版本和缺失检查。
- 生产只读探针首次超时。补一根时仍读取整个窗口，TestDaoDenseBatches 用窗口外异常值复现 22P02。按证券传入剩余根数后通过。生产第二轮触发第 977 日因子缺口。TestDaoSparseHistory 用上市前缺因子复现 ErrMissing。遇无效日时按证券索引验证是否尚有更早成交，确有历史仍拒绝，确无则结束。测试双向通过。复测全池、独立 SQL、并发、同日修订及竞态。
