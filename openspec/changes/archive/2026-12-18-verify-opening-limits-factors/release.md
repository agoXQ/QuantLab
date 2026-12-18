# 生产交付
2026-12-18 依用户直接授权。dev efd72055d79e4ee8237279408f43c6e36249228d 包含生产 Backtest 9da66ca 及 MCP 0b2e92f，候选 218bfbfbd00ae77b2a8e0ca5b2467d8cd4aa5144。双锁内复查远端、运行摘要、系统盘及扩容盘、无活动任务和预检、历史快照。无 DDL，无需更改数据库备份。
export GOOS=linux GOARCH=amd64 CGO_ENABLED=0 COPYFILE_DISABLE=1;mkdir bin;go build -trimpath -o bin/backtest ./app/backtest;go test -c -trimpath -o bin/probe ./app/backtest/internal/svc;cp scripts/market-data/history_audit.py bin/;tar --no-xattrs -czf opening.tgz -C bin backtest probe history_audit.py
{"backtest":"d4b43a96b15e460a427dee655f1553427d469f538fed67a3df8d5445f18df4bf","history_audit.py":"635c4dabeb54b94ec4efc366ead5c7014d1787644c3359748f3c80ec8264ab3a","probe":"6c609353f2497e04130349373f3fbd5e9c22b2be310b4c8d277b47a1f0a3a6f5","opening.tgz":"a7be11990d60aba2f9cc0b4496d0ca1e9b51767e07ec10272b6fa84197a9f9f0"}
保留原程序 6763e2d5ba4d522cf5a487e4f60d95f5f3787e87a40bbb744a1ce4da03b34e6b 在扩容盘本次目录 old。沿用 market-sync.env，仅新增手工核查程序。切换前后运行只读探针及健康检查。预检失败不切换，切换失败确认空闲后停 Backtest、原子恢复原程序、启动核验端口与健康。手工命令可停止，独立观测留存，不覆盖原表。核对历史记录并运行一次签名任务。

## opening-218bfbf-01
2026-12-18 14:33:03.841 至 14:33:06.396 CST 切换，14:33:13 验证完成。双锁已检查，生产程序摘要与制品相同。只读探针前后均通过，9 个缺口全部核实为停牌，上市前 128 天，指数 33 条。MCP、Backtest、定时器 active，外部发现入口 200。只清理本次四个上传临时副本，扩容盘保留 old/backtest，未迁盘或操作数据库备份。
真实 MCP 本人策略 8 版本 10，2025 年 60 只，strict，默认 100 万元，签名预检和报告限价摘要一致。任务 14 completed，report_ready=true，消耗 1。14571 条开盘核验，26 涨停、11 跌停，0 未核实。独立 SQL 对照全部 72 买 68 卖均无方向违规，2 次涨停拒买与次日开盘和上限同价，另 40 次预算不足。真实样本无跌停拒卖，隔离测试覆盖。累计收益 0.2082%。日历仅含开市日导致区间回撤不可用，243 个日期摘要与净值日期一致，独立复算最大回撤 11.7003% 与汇总相符。
旧任务 id<=13 验证前后相同
job|13|759b7285eccaf83dd69d7a93d995f299
report|7|0328b6c151a36f559841991718cf0664
trade|175|be85d740f0f1d057b4a295e1fb0fdfd1
2025 原行情 000070 与 000151 的行摘要均未变。未重跑全部旧策略。
复权 2024-06-24 至 2026-12-17，605 个交易日，3306395 行，12067 次日因子变化中 6854 无同日事件。事件侧 5302 次相对误差不超过万一，43 次无法核对，1 次分歧（000002.SZ 2025-01-09）。不覆盖旧因子。
2024 年 14518 匹配，000007 7 月 1 日和 000070 5 月 13 日仅单源停牌。2026 至 12 月 17 日 13912 匹配，8 停牌交叉核实。两段共追加 28440 独立观测。
2025 年全部 60 只额外只读对照 14571 匹配，9 停牌交叉核实。三段共 43020 证券日。
