## 实现版本与范围
294b18a，独立 QuantLab 工作树。采集历史、调度与安装，未改变前端及既有每日增量程序参数。
## 任务、AC、测试路径与 Red / Green / Refactor 证据
1.1 AC-02、03 cmd/market-backfill/history_test.go。TestRecentYearBeforeOlderFresh 首次多选 2025-12-14，TestSectorCoverageBoundary 首次报告两接口 unbounded。按日历截止日划分近年与历史层，增加边界，保留人工重查。近年、120 上限、重试及板块边界回归通过。
1.2 AC-01、02 chart_schedule_test.go 首次 TestChartSchedules 和 TestLateFeedRecovery 报窗口与补偿缺失，TestHistoryBudgetAndInstall 报预算与安装缺失。拆出补偿单元、检查窗口与空间、共享预算，TestWindowEdges 及调度回归通过。
1.3 AC-01、03 TestFullInstallAndIncrementalReserve 首次缺少三个 chart 安装项。补齐安装清单、保留原计时器恢复。go test -count=1 ./cmd/market-backfill、带 breadthfeed 标签的回归、go vet 和两脚本 bash -n 通过。隔离数据库重跑见后续测试报告。
