# 限价接入
候选 b8da72991b36c29459a04120eb9fa2280d19d70b，独立 test 1 和 build 2。AC-01 Python 日期与精确价格边界；AC-02 旧版与补充来源切换，停牌及历史冻结回归，撤销、价格无效、主来源优先、缓存隔离。五包竞态和独立 PostgreSQL 探针通过。Linux 制品恢复演练原始程序散列相同。
go test -p 4 -count=1 ./... && go vet -p 4 ./... && sh app/mcp/test-postgres.sh && MCP_HOLD_PROBE=1 sh app/mcp/test-postgres.sh && MCP_RESEARCH_PROBE=1 sh app/mcp/test-postgres.sh && (cd scripts/market-data && sh test_reconcile.sh) && (cd scripts/market-data && python3 -B -m unittest test_stages test_pack_limits)
