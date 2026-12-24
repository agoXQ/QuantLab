# 编码与隔离验证 2026-12-24

基线 117d1fc，候选 5c42fd0。PG16 容器 ql-breadth-1224，仅合成数据。以下是开发时实际观察，未做线上写入。

|任务|预期失败及实际观测|最小实现和回归|
|---|---|---|
|1.1|空库 test_lookup.sql installed=false 报 restricted lookup missing。首次误用已有 schema 的错误已排除。|lookup.sql 按逻辑号限定可见头及原键。installed=true 的历史、实时、撤回、越权、碰撞及撤销函数检查通过。|
|1.2|TestRestrictedRows 报 coverage/stocks still joins full detail view。|按构建选择取行接口，Coverage 共用因子集，主档、日输入和指数切换。双构建通过。合成 82306704 行背景下 EXPLAIN ANALYZE 走 revision_id 索引，646 号 5573 行 28.963 ms，shared hit 3 read 1292。|
|1.3|TestMissingCode 无 000001.SZ，TestRepairScope 未识别参数。|计数并返回首个代码，限定重取单日且复用原写锁和 Save。TestFactorRecheck 覆盖缺行、重复、值变和可补齐输入。未连接供应商。|
|1.4|TestIndependentTimer 检出旧成功依赖，TestReadyArguments 未识别就绪参数。|单独 timer、批次检查、失败缓存和到期报错，TestPendingUntilCutoff 覆盖跨日、来源更新、缓存、已发布和迟到。三段 systemd-analyze calendar 均解析通过。|
|1.5|TestBusyPublication 仅得 snapshot changed，不能区分锁冲突。|保留 ErrConflict 并增加阶段。TestSourceMovedDuringPublication 通过阻塞写入并更新来源验证回滚。TestDaily 覆盖权限中断、失败重试、重跑和禁止日期倒退。|
|1.6|verify-nine.sql 检出 publication behind 2026-12-24。|按 recovery.md 演练，六表有序全行摘要逐轮与原程序一致，九日明细和四周期对账通过。三轮均从 11 日物理快照恢复，耗时 64.465、33.517、32.375 秒。|

开发回归使用 BREADTH_TEST_DSN 指向 breadth_test，go test -p 1 -count=1 ./app/market/infrastructure/postgres/breadth ./cmd/market-backfill ./cmd/market-breadth ./app/market/domain/breadth，go test -tags breadthfeed ./app/market/infrastructure/postgres/breadth -run TestRestrictedRows，go vet 默认与 breadthfeed 涉及包。PG16 单独运行 test_overlap.sql，补加载 daily.sql 后通过。基线使用 git show 取回原文件的 Go overlay 构建，未修改基线。原生与 feed 数据布局不同，版本标识按来源生成，仅比较结果表。模拟库保留时间跨度和明细规模，真实成分分布、生产资源争用和供应商能否补齐仍须上线前核对。

## 2026-12-24 D6 · be171ba
### 2.1
PG16 混合构建 TestMixedReader 首先在 12-14 断言失败，普通读取返回 stale「上游数据已更新，当前为上次构建的快照」。以受限只读函数返回原始摘要，在同一事务内拼接逻辑摘要并沿用提交前二次复核。普通构建与 breadthfeed 的 TestMixedReader、TestMixedPrivilegesAndZone、TestMixedConcurrentWithdrawal 分别按适用标签通过，覆盖跨时区、越权与切换前撤回。六表排序摘要与旧版完全一致。
### 2.2
TestMixedSchedule 同日修订应允许重算、四指数应等待 index_daily，原先均返回 true/空。改为核对双摘要、明确六个正收盘价指数，队列保留 7500 秒锁及任务超时。回归调度和命令测试通过。每轮恢复 69 日旧版，直接 daily，不采集，三轮 32.88、35.23、35.14 秒，逐日验证九日及普通构建 MA20 明细。两种构建 vet 通过。生产切换、回退条件见 release.md。

## 第二代整合 · 2026-12-24

生产先后运行 51a8b11 与 6e6054f。按部署指引 git cherry-pick -x 重放 5c42fd0 和 be171ba，得到 d062fd7 和 5fca4fd。仅 cmd/market-backfill/main.go 三处上下文冲突。保留图表审计、按版本修复及 OpenExisting，因子修复另行校验 backfill 单日，与图表要求的 incremental 互斥。git range-diff 及 31 个路径复核通过。原有行为失败证据不变，覆盖两个分支的数据库回归见测试报告。本次生产范围不替换采集程序。
