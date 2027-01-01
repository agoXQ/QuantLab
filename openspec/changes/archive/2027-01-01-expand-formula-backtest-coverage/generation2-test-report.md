# PRD v2.7 · TD v1.7 第二代整合复验

2026-12-30，技术回归通过，待用户验收新候选。沿用[第一代报告](generation1-test-report.md) AC-01 至 AC-22 场景和 D14、D15 范围。[旧审批及交付对象](generation1-gates.json)保留。未重新执行全市场多年逐日复算或并发吞吐验收，历史缺口和专项采集仍延期。

## 第二代复验 QuantLab

测试导出 9、构建导出 10 均为 2c78b479aaa4f19661dda2593d0f913de95d8d8a，树 860876c10608abccb6c2a3b7e968e6f249e8102d。macOS arm64、Go 1.25、隔离 PostgreSQL 16、模拟身份与合成行情。按[分包统计](release-evidence-g2/tests.json)计入子测试，不合并不同轮次的重复项。

- 常规 36 包、1,644 项通过，191 项跳过，另有 57 个包级 skip。market_ingest 专项 13 项通过。目录逐项复核为 94 静态、28 需状态、6 需快照、40 调用暂缓。缺证、固定配置、快照变化、卖出约束、资金缩量及报告投影纳入复验。
- 六包竞态复验 495 项通过、63 项跳过，无报告竞态。TestWindowBoundToVerifiedUniverse 新规则证明补齐 RuleProof 标记后通过。TestDurablePreview 使用 scripts/market-data/years.sql 触发器及旧表专库，与 TestVerifiedHistorySQL 需预置 visible_at 的库分开后通过。前一轮另验 TestDashboardTradingDates 与 TestPreviewActivation 通过，最终提交仅改 window_test.go 一行。
- 集成 TestDelistingHTTP、TestResearchRun、TestResearchContracts 全部通过，71.374 秒。真实本地 SQL、队列、gRPC、网关和浏览器覆盖预检与受理、重复提交、撤权、普通退市中断、研究零回收及旧任务回读。跳过用例不计入通过。
- 模拟库从 0006 升级，测试事务撤销、重复执行和旧值，见[演练结果](release-evidence-g2/rehearsal)。Linux amd64 静态编译七个程序，逐文件与上轮一致。仅五服务及两份 SQL 进入候选包，见[程序摘要](release-evidence-g2/linux.sha)。

QL_TEST_PG、QL41_PG、MARKET_INGEST_TEST_DSN、MCP_TEST_DSN、COVERAGE_SCAN_TEST_DSN 和两组 REPLAY_TEST_DSN 分别使用专库。GOMAXPROCS=4，QL_REPORT_BROWSER 指向前端运行 5。测试命令如下。

```sh
go test -json -p 1 -count=1 -timeout 10m ./app/backtest/... ./app/formula/... ./app/gateway/interfaces/handler ./app/mcp/interfaces/transport ./app/market/infrastructure/postgres ./cmd/market-backfill ./cmd/market-sync
go test -json -count=1 ./app/market/infrastructure/postgres/market_ingest -run 'TestConcurrentDistributionBatch|TestDatedName|TestAdmission|TestV15History|TestUnboundReport|TestEvidenceBatch|TestPublicationGuard|TestConflictingArchive|TestCloseProjection'
go test -p 1 -race -count=1 -timeout 240s -json ./app/backtest/internal/svc ./app/backtest/internal/server ./app/backtest/infrastructure/frozen ./app/mcp/interfaces/transport ./pkg/replaymetrics
go test -race -count=1 -timeout 240s -json ./app/market/infrastructure/postgres
go test -tags integration -p 2 -count=1 -timeout 7m ./app/backtest/tests -run '^Test(DelistingHTTP|ResearchRun|ResearchContracts)$' -v
```

## 第二代复验 QuantLab-FE

测试导出 5、构建导出 6 均为 8e681d520fb7eb67683b49efe21cedf486a86bfd，树 0d090f7e5573e6bbe1913afadf3a4967907477e1。两目录各自 npm ci --offline --no-audit --no-fund。Node 24、npm 11、Playwright Chromium。

- npm run lint 通过。首次运行 forward-web 时测试导出缺 dist，预览返回 404。在测试目录单独执行 vite build 后重跑 node --test scripts/*.test.mjs，88 项通过，含 npm run test:formula 的 5 项。退市处理共用安全提示，页面不暴露内部错误码。
- scripts/settlement.browser.mjs 3 项、scripts/market-overview-date.browser.mjs 18 项通过，含手机和桌面。真实网关联验另使用 settlement.live.mjs。npm run build 通过，含 4 项构建后浏览器检查。两目录 114 个静态文件摘要一致，入口资源完整，API 使用 /api/v1。[静态文件清单](release-evidence-g2/dist.sha)。
- 临时数据库容器已停止并自动移除，临时凭据已清空。未提取生产用户数据，未执行生产迁移或上线后冒烟。生产清单见[发布预案](release.md)。
