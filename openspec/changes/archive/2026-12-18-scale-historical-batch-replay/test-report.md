# 隔离验收
2026-12-18 候选 e609c38bea133e5cc9b1cafd0edf51acd98f212c，独立导出 test 1 与 build 2。go.sum a4a05f77d4f65d917b8f7bc4c426392f9c6b74a3048982dce7ddd875add72c44，Python requirements cbbb6864690e01f5d906b2180c0ebbd50820c763f792ac1012b45c0141882e41。
go test -p 4 -count=1 ./... && go vet -p 4 ./... && sh app/mcp/test-postgres.sh && MCP_HOLD_PROBE=1 sh app/mcp/test-postgres.sh && MCP_RESEARCH_PROBE=1 sh app/mcp/test-postgres.sh && (cd scripts/market-data && sh test_reconcile.sh)
AC-01、05 两种日历和缺净值、风险提示通过。AC-02 只读 BaoStock 十只获取 63 条，旧版回归通过。AC-03 2020 至 2025 预检实测临时不可用，SQL 约 60 秒取消，性能问题保留。AC-04 三轮 MCP PG16 十万本金回归及四包 race 通过，正式任务见回执。
风险包括盘后重建和不完整样本偏差。历史全市场预检只测不提交。
