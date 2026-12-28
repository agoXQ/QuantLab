# 执行器开发记录

2026-12-27，QuantLab generation 1 的 `0fc5aa0` 起点，以下命令相对该专属树。行为试验限定 `app/backtest/application/backtest` 和 `app/backtest/tests`。本记录不含正式验收或资源达标结论。

## 17.1 · AC-3.1 · 分窗观察

`go test -count=1 -v -run '^TestReplayWindowPhases$' ./app/backtest/tests` 第一次 [未收到任何阶段事件](runner-171.red.log)。接入同步标量观察。按同一试验程序的窗口顺序记录加载边界、拼接与索引、日内结束、历史复制中点与尾声、移交、结束和进入落库。取消在执行阶段记录 aborted。三窗合计索引行和旧历史行各 484，末窗无复制，第二窗取消时无落库，EndWindow 在复制结束后调用。[回归](runner-171.green.log)覆盖旧路径、归档、提前与迟返。

## 17.3 · AC-2.1、AC-2.2 · 历史与索引差分

初始版本在原 runner 的四份临时覆盖层上分别执行 `go test -overlay "$overlay" -count=1 -run '^TestReplayWindowReference$' ./app/backtest/application/backtest`。在复制一股后分别删除来源项或修改首行，另将索引写入限制为非零偏移或减去历史长度。四种错误均被拒绝。

- [删除来源](runner-173-drop.red.log)与[覆盖旧数组](runner-173-overwrite.red.log)在样本 0 的 s00 被发现。
- [缺失零位置键](runner-173-missing.red.log)在样本 0 的 s46 被发现，日期 2025-01-03。
- [忽略历史长度](runner-173-offset.red.log)在样本 0 的 s00 被发现，预期 61，实得 0。

不带变异时 `go test -count=1 -v -run '^TestReplayWindow(Reference|HistoryLength|Index|Fallback|Lifetime)$' ./app/backtest/application/backtest ./app/backtest/tests` [通过](runner-173.green.log)。随机种子 31882，80 组各两种历史模式。独立按本地年月日和原行序求偏移，逐股核对结果、nil、空片和缺失。将末尾数据交给保留 map 与切片的假执行器，交接后修改借出的数据再次核查独立副本。后续同时回归新版入口。

## 18.1 · AC-1.2、AC-2.1、AC-2.2 · 占用与释放

`go test -count=1 -v -run '^TestReplayWindowPrivateHistory$' ./app/backtest/tests` 首次[未发生要求的两次私有交接](runner-181.red.log)。仅同一个可识别的格式 2 reader 且分窗有效时，对非末窗、正 lookback 使用私有历史表逐股接替。原表仍由调用者观察。实际复制结束后独立保留 K 行。原路径无权主动删除外部持有的 map。三窗的第 1、2 窗中点、尾声旧引用分别 2、1。5,000 股每股 121 行，lookback 60 时保留 305,000 个独立槽，采样的旧引用数与逐股地址核对相符。覆盖极长 lookback 和空股。[复测](runner-181.green.log)。

## 18.2 · AC-2.1、AC-2.2 · 拼接

`go test -count=1 -v -run '^TestReplayWindowExactMerge$' ./app/backtest/tests` 首次[第二窗 480 行占 508 个槽位](runner-182.red.log)。受限路径容量不足时核对长度加法，按实际行数分配。三窗共 8 次精确扩容。另测 61 + 60 行，容量 61 时严格扩到 121，容量 121 和 122 时保留原数组。[复测](runner-182.green.log)。

## 18.3 · AC-2.1、AC-2.2 · 日期索引

`go test -count=1 -v -run '^TestReplayWindow(SharedIndex|Template)$' ./app/backtest/application/backtest ./app/backtest/tests` 首次[同日历股票没有共享日期表](runner-183.red.log)。选择最长且同长时按代码升序的单一模板，要求原日期严格递增，校验偏移、逐日存在位和绝对位置。仅偏移和日期均相同的股票共享日期查找，各读本股价格。4 股三窗共享 9 次。间隔、重复日和乱序、不同历史长度、无当日行情、首日缺键、禁用和模板无效均回退。[复测](runner-183.green.log)。另用轻量合成同日历股票循环 22 窗，5,000 股共享 109,978 次，仅核查计数，非完整服务压测。

## 18.4 · AC-2.1、AC-2.2 · 服务差分与分片

`go test -overlay "$overlay" -count=1 -v -run '^TestReplayWindowServiceEquivalence$/frozen$' ./app/backtest/tests` 临时把启用共享路径的 000001 第一根新行收盘价改为 −1。比较器 [在 2024-03-01 的 MA5/60 卖出信号首位定位差异](runner-184.red.log)。原始执行去掉覆盖层后 `go test -count=1 -v -run '^TestReplayWindowServiceEquivalence$' ./app/backtest/tests` [通过](runner-184.green.log)。普通与冻结逐笔对齐，未标识来源、整段预载和提前报价对照，迟返报价按首窗本身已缺行情的语义只断言恢复完整索引与停用快路。补测 4,096 股分片出错时不发布部分结果，左侧完成后才返回。[分片失败与密集计数](runner-184.extra.log)。

## 重构和回归

- `go test -count=1 -v -run '^TestReplayWindow.*$' ./app/backtest/application/backtest ./app/backtest/tests` 用于多次分窗回归。各次精确选集在上述日志中。
- `go test -count=1 -v -run '^Test(ReplayWindow.*|DailyClose.*|Recomputation.*|DailyMeanShard.*|Decision.*|Service_.*|ReplayHistory.*|BarIndex.*|MatchingSnapshot.*)$' ./app/backtest/application/backtest ./app/backtest/tests` [重构后回归](runner-refactor.log)。
- `go test -count=1 ./app/backtest/application/backtest` [通过](runner-regression.log)。`go vet ./app/backtest/application/backtest ./app/backtest/tests` [退出 0](runner-vet.log)。
- `go test -count=1 -v -race -run '^Test(ReplayWindow.*|DailyMeanShard.*|DailyClose.*|RecomputationTrace|Decision.*|Service_TDXStatefulSignalsReplay)$' ./app/backtest/application/backtest ./app/backtest/tests` [竞态回归](runner-race.log)覆盖 4,095、4,096、4,097 股分片，MA、账户及状态隔离、轮换、非持仓过滤与新旧窗口。上述两次正则回归都同时匹配了额外的 PostgreSQL 认领测试 `TestDecisionPostgresClaim`，未设置 BACKTEST_TEST_DSN，由原测试跳过。该项不计为通过。没有连接其他数据库。
