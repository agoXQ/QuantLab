# 隔离验证
2026-12-18 候选 b17627997430da56378319411433db4b5fbd99bb。独立 test 1 与 build 2，go.sum a4a05f77d4f65d917b8f7bc4c426392f9c6b74a3048982dce7ddd875add72c44。
go test -p 4 -count=1 ./... && go vet -p 4 ./... && sh app/mcp/test-postgres.sh && MCP_HOLD_PROBE=1 sh app/mcp/test-postgres.sh && MCP_RESEARCH_PROBE=1 sh app/mcp/test-postgres.sh && (cd scripts/market-data && sh test_reconcile.sh) && (cd scripts/market-data && python3 -B -m unittest test_stages)
AC-01 日期重复与文件不可覆盖；AC-02 TestDurablePreview 及 test_years.sql 测关联表写入、无关写入、回滚、删除及截断；AC-03 预热工具编译、MCP 任务额度和冻结回归；AC-04 上市与退市边界。五包竞态、历史三探针、全仓与 PostgreSQL 隔离验证通过。原程序恢复后散列一致。真实账户仅余一次，V2 季度 #33 已完成，其他正式结果不属于通过项。
