# 候选验证
2026-12-18 51a29f1a81fa22ee0aa75ff07acb4c9129fd588c。独立 test 1 与 build 2，go.sum a4a05f77d4f65d917b8f7bc4c426392f9c6b74a3048982dce7ddd875add72c44。
go test -p 4 -count=1 ./... && go vet -p 4 ./... && sh app/mcp/test-postgres.sh && MCP_HOLD_PROBE=1 sh app/mcp/test-postgres.sh && MCP_RESEARCH_PROBE=1 sh app/mcp/test-postgres.sh && (cd scripts/market-data && sh test_reconcile.sh) && (cd scripts/market-data && python3 -B -m unittest test_stages)
AC-01/02 行情校验和历史冻结回归。AC-03 覆盖同快照、撤销失效。AC-04 双策略签名任务配对边界及 MCP 真实 PostgreSQL 集成。AC-05 分年计算及日历验证。以上隔离回归通过。五包竞态与 TestSupplement、TestFrozenHalt、TestVerifiedHistorySQL 通过。恢复原程序演练散列与线上两服务一致。真实数据质量、预检延迟及实际任务待生产核验。
