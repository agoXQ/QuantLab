# 回归报告
2026-12-18 后端 0b2e92ff595e12fcd91d406c62caa02844438702，导出 1 与 2 tree 829c5161f1f1280c21fd45383f73577764595df7。Go 1.25.0 darwin/arm64，go.sum a4a05f77d4f65d917b8f7bc4c426392f9c6b74a3048982dce7ddd875add72c44。一次性 PG16 无生产挂载。

- AC-01 和 AC-03 验证默认拒绝、显式排除、无完整可交易样本阻断、被排除项更新导致旧确认失效、有效池执行与报告留痕。空原因、缺少指纹、清单不符不会放行。
- AC-02 延迟九秒模拟取回和重复领取拒绝。新旧 PostgreSQL 对照以 5500 证券、242 和 1452 日生成，旧版 2.839 / 14.884 秒，新版 1.388 / 15.004 秒。独立导出并行回归中 2.085 / 18.326 秒。两组指纹分别为 85b2f8c1d1d3a2530374e87d5b09cd57 和 ee28b47c5b27bc22fe71c62cdb135ea5。单次 SQL 样本不能证明生产 P95 或端到端耗时。六年仍有成本，150 秒上限，进程重启需重新预检。
- AC-04 目录和公式依赖、引用日期、历史 SQL、旧版兼容性通过。生产只读 2025 代码顺序前 60 只无预热 14580 股票日缺 9 条涉及 2 只，不能等同原用户样本。指数修订始于 2025-06-23，未见可在当日决策时刻使用的版本。历史池和开盘证据缺失。BaoStock 日线可供交叉核验，不能据此证明开盘时可见性。本轮未放开无证据撮合、动态历史池、任意复权和费用变更。
- AC-05 全仓测试、vet、三轮数据库集成、四包 race、TestVerifiedHistorySQL、覆盖规模验证、两程序解包替换和还原逐字节比对通过。线上不创建测试任务。

```sh
go test -p 4 -count=1 ./... && go vet -p 4 ./... && sh app/mcp/test-postgres.sh && MCP_HOLD_PROBE=1 sh app/mcp/test-postgres.sh && MCP_RESEARCH_PROBE=1 sh app/mcp/test-postgres.sh
go test -race -count=1 -p 3 ./app/market/infrastructure/postgres ./app/backtest/internal/svc ./app/backtest/internal/server ./app/mcp/interfaces/transport
CHECK_OLD=0 COVERAGE_SCAN_SCALE=6 sh app/market/infrastructure/postgres/coverage_scan.sh
export GOOS=linux GOARCH=amd64 CGO_ENABLED=0 COPYFILE_DISABLE=1;mkdir bin;for s in backtest mcp; do go build -trimpath -o bin/$s ./app/$s;done;tar --no-xattrs -czf coverage.tgz -C bin backtest mcp
```

