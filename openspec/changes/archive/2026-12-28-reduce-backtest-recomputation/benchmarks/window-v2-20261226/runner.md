## 2026-12-26 · P0 runner 与服务差分

专属工作树 `e090262` 起点，已通过 inspect、严格校验、Coding check。以下只记录 runner 部分，压测数据见 11.2。PostgreSQL 16 的 `QL_TEST_PG` 指向隔离的 servicechecks 库，使用会话临时表。

### 7.1 · AC-1.1、AC-3.1

- Red　`go test ./app/backtest/tests -count=1 -run '^TestReplayWindowObservations$'`，原 runner 返回 `missing window work: history=0 indexed=0`。
- 最小实现　在原索引位置累计实际保留的 `history_rows` 与实际建索引的 `index_rows`，仅按窗口汇报，未保留行或额外映射。
- Green　相同测试通过（0.532s）。8.3 收紧至 120 天 × 12 股的实际行数，集成测试对照开启及关闭开关的值。

### 8.3 · AC-2.1、AC-2.2

- Red　`go test ./app/backtest/tests -count=1 -run '^TestReplayWindow'` 原索引 `unexpected work: history=720 indexed=2160; want 720 and 1440`。接着 `go test ./app/backtest/application/backtest ./app/backtest/tests -count=1 -run '^Test(ReplayWindow|ServiceWindowedReplayMatchesFullHistory)'` 的 `TestReplayWindowFallback/late` 发现 `indexed 1440 rows, want full index of 2148`。
- 最小实现　逐股拼接并释放旧 history 项，完整历史继续供公式使用。只为新行建日期索引，偏移采用该股历史长度。停牌股保留空索引，缺价为 NaN，无当日开盘快照，同日后行覆盖。日期范围两端只归一化一次，沿用补齐日历，复用本窗日期并集检查上下边界，早返或晚返、归档、空日历全量加载沿用完整索引。
- Green　上述测试分别通过（0.601s，0.422s / 0.523s）。单测另覆盖 59、60、61 与非正 lookback。145 天空、部分、首尾缺口与停牌回归，121 天研究首窗额外 5 天预热，跨窗偏移负对照见 11.1。满池计数由 11.2 单独核验。

### 9.1 · AC-1.2、AC-3.1 的 runner 钩子

- Red　`go test ./app/backtest/tests -count=1 -run '^TestReplayWindow'` 的 `TestReplayWindowLifetime/frozen` 与 `second_load_cancelled` 均报 `loads=2 begin=0 end=0 release=0`。
- 最小实现　仅成功 OpenFrozen 后启用可选 BeginWindowReuse 并立即 defer 清理。每窗完成历史保留后调用 EndWindow，普通行情 Provider 不启用。无日历回退的全量行情在整个回放期共享，随 reader 退出统一清理。
- Green　同命令通过。普通路径零钩子，冻结路径启用一次、结束两窗、退出一次，第二窗读取取消时结束一窗、退出一次。竞态测试通过。

### 11.1 · AC-2.1、AC-2.2

- Red　以独立临时文件将 `offset = len(previous)` 替换为 `offset = 0`，用 Go overlay 仅覆盖 runner.go。执行 `go test -tags=integration -overlay=/private/tmp/ql-v2-window-20261226/runner.overlay.json ./app/backtest/tests -count=1 -run '^TestReplayWindowDifferential$' -v`，普通路径 index、all 首差为 `orders[39] StockCode:000012 FilledAt:2024-03-01 FilledPrice:16.1` 对 `16.19`，研究路径 index、all 亦失败，各无关单项通过。另用 `go test ./app/backtest/tests -count=1 -run '^TestReplayWindowFirstDifference$'` 同时改动成交价和总量，原比较器报 `first changed order hidden by different count: orders count 190 vs 96`。
- 最小实现　比较器优先逐项检查公共前缀，再报告第一条多余记录。真实 PostgreSQL 行情、冻结读写、公式、撮合、持仓及横截面规则与内存作业仓储、固定时间组成回放。普通组独立启用 index、daily，研究 V2 组独立启用 index、digest、carry、decode，各与全关和全开逐日逐笔对照。校验有序信号与得分、解释、订单及关联、成交、现金持仓、净值、报告、输入证明。另对 000002 分别将第二窗首日 2024-03-01 的零收盘改为非零、末日 2024-04-30 的非零改为零，要求首个信号差异只能出现在对应日期及股票。原持仓过滤变体 TestDailyCloseV2Trading 同跑。
- Green　`go test -tags=integration ./app/backtest/tests -count=1 -run '^TestReplayWindowDifferential$' -v` 通过（1.233s）。普通路径 3 批 3 次直读、索引 1,447 行。研究路径 5 块 7 个相交请求、2 次跨窗命中、5 次正文及解码、17 次摘要读取、索引 1,507 行，任务退出缓存计数归零。比较器单测 0.530s 通过。负对照和回归原始记录在同目录 runner.red.log、runner.pg.log、runner.regress.log、runner.race.log。

### 合并回归

- `go test ./app/backtest/application/backtest ./app/backtest/tests -count=1` 两包通过（0.413s / 0.728s）。
- `go test -race -tags=integration ./app/backtest/application/backtest ./app/backtest/tests -count=1 -run '^Test(ReplayWindow|RecomputationTrace|DailyCloseV2|ServiceWindowedReplayMatchesFullHistory)'` 两包通过（1.471s / 3.757s）。
- `go vet -tags=integration ./app/backtest/application/backtest ./app/backtest/tests` 及本次 runner 相关 `git diff --check` 退出 0。

