## 环境与版本
2026-12-26 第三代 QuantLab f98e382c855d554200ad3834546ec5d8510048ab，树 d00caf5458bc51837ee04649f2d461ac5c3b4ba6。Go 1.25.0，macOS，独立 PostgreSQL 16 Alpine 及 Linux arm64 限额容器。测试导出 5 /private/tmp/QuantLab-fix-forward-timeouts-f98e382-test5。构建导出 6 /private/tmp/QuantLab-fix-forward-timeouts-f98e382-build6。同一代码树。go.sum SHA256 a4a05f77d4f65d917b8f7bc4c426392f9c6b74a3048982dce7ddd875add72c44。
## AC、场景、命令、预期、实测、结论与证据
运行 go test -count=1 -json ./app/backtest/... ./app/gateway/... ./app/market/infrastructure/postgres，FORWARD_TEST_DSN、COVERAGE_SCAN_TEST_DSN 指向本机专用容器。原始输出 /private/tmp/ql-fw25-test5.jsonl。23 个测试包 289 项含子测试通过；40 项有环境条件的测试跳过。另建四个专库执行 TestLimitOverlay、TestFrozenLevels、TestDeletionPostgres 和 TestPostgres_ 系列，8 项通过。冻结价格表仅去除专用表空间设置。相同范围 go vet 通过。go test -count=1 -race 覆盖 forward、internal/svc、infrastructure/strategysync、gateway/interfaces/handler，全部通过。
- AC-1 慢预览与创建、超时与取消通过。TestForwardWire 真实 RPC 合成延时两项各 3 秒成功，调用方截止 0.25 秒、服务端截止 10 秒。TestForwardHTTP 覆盖 HTTP 到 RPC、账户创建、拒绝跨用户读取和停止。
- AC-2 缓存失效通过。TestWarmSQLParity 新旧查询一致，部分修订后台退避；TestCompactExact 验证预算及数值边界。TestWarmDelayReset 失败退避及恢复通过。Linux 测试二进制以 2 CPU、896 MiB 硬限、无交换内存并行执行 TestForwardWire 和 TestWarmLimitMemory，比生产 1 GiB 硬限更紧。5585×120 同样本，原逻辑活堆 87273096 字节，新逻辑 11044968 字节，容器峰值 182132736 → 87896064 字节。5585×1133 合成日表峰值 277090304 字节，三组均无 OOM，3 秒请求成功。
- AC-3 耗时定位通过。TestStageLogging 和 TestForwardBudget 覆盖阶段、失败分类与日志内容保护，代码复核后台 pool、scan、refresh。
- AC-4 事务外准备、原子创建通过。单连接准备占用为零，八并发同键仅一户，写快照失败全回滚。已完成命令断开上游可重放，赛季变化与跨截止拒绝。原停止、比赛、结算及重启测试通过。
- AC-5 重复访问、输入变化通过。两次预览和一次创建仅解析一次、读日历两次；版本复用仍检查作者。过期、容量、授权、指标修订、版本、规则、日历、推算尾部和取消边界通过。
## 遗留风险及复验
第二代原始失败及修复见 coding.md，运行 1、3 已通过，基线变化后未发布。第三代所有本次必要项通过。全市场生产数据、独立浏览器等环境测试未计为通过。限额验证使用两个同容器进程，测量日表和 RPC 竞争，不能预测生产整轮时间。生产只做只读冒烟，不替用户创建模拟账户。后台超预算可能推迟研究预热。

未执行 32 项（缺专用数据、外部服务或浏览器夹具）

TestFrozenMarket、TestRecoveryAfterDisconnect、TestQueueProjection、TestQueueEstimate、TestResearchSummaries、TestEvidenceCycles、TestFreshGrant、TestOriginalVersionRetry、TestVerifiedHistorySQL、TestSupplement、TestFrozenSeries、TestReadOnlyVerifiedMarket、TestHistoricalRange、TestPrepareYears、TestPackedHistory、TestAttemptJournal、TestBacktestTelemetry、TestSettlementOutbox、TestDecisionPostgresClaim、TestPlanPostgres、TestMarketData_EndToEndRun、TestOriginalReplay、TestFullMarketMorningStarMemory、TestFullMarketPool、TestBreadthBrowser、TestChartWindowHTTP、TestPatternHTTPFixture、TestCoverageScanScale、TestDailySyncPostgresAcceptance、TestDurablePreview、TestPackProof、TestSidebarPage。
