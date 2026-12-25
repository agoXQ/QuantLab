## 实现版本与范围
QuantLab 第二代 e82f9db → d41bb99。Go 1.25，独立 PostgreSQL 16 容器 ql-forward-1225-g2，FORWARD_TEST_DSN 与 COVERAGE_SCAN_TEST_DSN 指向回环测试库。
## 任务、AC、测试路径与 Red / Green / Refactor 证据
- 1.1 AC-1 go test ./app/backtest -run TestForwardBudget 缺少两个方法时限，TestForwardWire 两项 3 秒调用均 DeadlineExceeded，截止分支 2.003 秒。加入 10 秒 / 12 秒配置并回归原研究方法、HTTP 创建、调用端提前取消及 10 秒截止，全部通过。最初测试配置字段编译错误已修正，不计为失败证据。
- 1.2 AC-2 go test ./app/market/infrastructure/postgres -run TestWarmLimitMemory -v 原逐日 map 活堆增加 87250616 字节，超过 16 MiB。共享代码索引与精确价格槽位后 11014104 字节。大系数首测溢出，补充分段表示。TestCompactExact、TestWarmSQLParity 核对精度、重复、缺失、限额、部分修订退避和旧查询一致。回归历史包及原前台路径。
- 1.3 AC-2 go test ./app/backtest/internal/svc -run TestRefreshBackoff 旧版 30ms 即重试，低于 60ms。接入限制和退避，TestWarmDelayReset 验证 10/20/30/30/5 分钟和单循环取消。保留 QL_WARM_MARKET 开关、只在校验成功后保存。
- 1.4 AC-3 TestStageLogging 旧版缺少 calendar、commit、elapsed、canceled。新增分段及 trace，关闭这两个方法默认 RPC 内容日志。回归失败、成功、取消、请求内容过滤与后台计时。
- 1.5 AC-4 TestPreparationOutsideTransaction 两次观测连接占用 1，改为事务外准备后 0。TestConcurrentCommandAndRollback 八个并发同键只建一户、快照失败回滚、同键异参拒绝。TestSeasonChangedDuringPreparation 初始夹具触发不可变约束，改为隔离库替换赛季，确认拒绝。重放、截止时间和竞赛测试通过。
- 1.6 AC-5 TestPrepareReuse 旧版 3 次分析和 3 次日历读取，优化后 1 和 2。TestForwardLocalExchange 初次 0 个报名，缓存补上复权方式后预期 1 个。补充日历来源、授权、容量和版本依赖测试。go test -race ./app/backtest/application/forward ./app/backtest/internal/svc ./app/backtest/infrastructure/strategysync 通过。go vet 检出重启测试复制锁，改为构造新实例后重测通过。
- 1.7 AC-1 至 AC-5 旧版真实 RPC 超时见 1.1。Linux ARM64 测试程序在 Docker 2 CPU、896 MiB 硬上限且无交换内存（比 1 GiB 硬上限更紧）并行执行 TestForwardWire 和 TestWarmLimitMemory。WARM_SCALE=baseline、compact、full 三次 cgroup 峰值分别 182136832、89231360、275820544 字节，均无 OOM。前两次 5585×120，第三次 5585×1133 合成样本，两个测试进程共享限额。单独验证 SQL 和业务集成，不代表生产端到端峰值。
- 回归命令 go test -count=1 ./app/backtest/... ./app/gateway/... ./app/market/infrastructure/postgres 通过 23 个有测试包。相同范围 go vet 通过。后续以独立导出为准。
- 第三代 266341365160fe8ddb1b86ca56cd5ff9d537c177 → f98e382c855d554200ad3834546ec5d8510048ab。仅 cherry-pick -x 第二代候选。range-diff 只有提交来源说明，候选全文差异逐字节相同，复用原红测和实现证据，独立回归见 test-report.md。
