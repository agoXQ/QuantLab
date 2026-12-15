# 默认额度独立验收

QuantLab d0a7f208bbbd860528b0bf116bea1f66f50233ec，树 9bc8917a8d15e731d061a3f0a611472b13f432b8。测试 1 和构建 2 从同一候选导出。Go 1.25.0、一次性 PostgreSQL 16。记录 /private/tmp/ql-default-mcp-daily-budget-d0a7f20/test.log。

- AC-4.1 通过。TestResearchDailyBalance 缺省 20，显式 0 禁止，42 受授权 30 限制。TestResearchDailyShared 将 20 笔记录移至前日，今日恢复 20。未修改网站或账号注册逻辑。
- AC-4.2 通过。新用例验证两个客户端合计 20、首笔重试、并发最后一笔。TestResearchBudget 覆盖过期、释放和跨日授权预算。TestResearchRun 与 TestResearchUpgrade 通过。未用真实账号执行或消耗额度，生产仅检查服务及读取、认证边界。

测试命令 go test ./app/mcp/... ./app/backtest/tests && go vet -tags integration ./app/mcp/... ./app/backtest/tests && GIN_MODE=release sh app/mcp/test-postgres.sh
构建命令 CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o mcp-linux-amd64 ./app/mcp
go.sum a4a05f77d4f65d917b8f7bc4c426392f9c6b74a3048982dce7ddd875add72c44
SHA-256 01ab67d8d86e6ff6b478dee089c3dbf63b94dbb4f533e3b6e0aa1dd674c1715f
