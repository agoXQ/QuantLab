# 隔离验收
2026-12-18 候选 25e3034aee7f2d86fcc3664af1aa4084076d9260，独立导出 test 1 与 build 2。go.sum a4a05f77d4f65d917b8f7bc4c426392f9c6b74a3048982dce7ddd875add72c44，Python requirements cbbb6864690e01f5d906b2180c0ebbd50820c763f792ac1012b45c0141882e41。
go test -p 4 -count=1 ./... && go vet -p 4 ./... && sh app/mcp/test-postgres.sh && MCP_HOLD_PROBE=1 sh app/mcp/test-postgres.sh && MCP_RESEARCH_PROBE=1 sh app/mcp/test-postgres.sh && (cd scripts/market-data && sh test_reconcile.sh)
AC-01、05 两种日历和缺净值、风险提示通过。AC-02 只读 BaoStock 十只获取 63 条，旧版回归通过。AC-03 2020 至 2025 预检实测临时不可用，SQL 约 60 秒取消，性能问题保留。AC-04 三轮 MCP PG16 十万本金回归及四包 race 通过，正式任务见回执。
风险包括历史限价可用期和无同日事件，全市场预检超时。
AC-03 仅验收测量与阻断。异步返回 PENDING 后 TEMPORARY_UNAVAILABLE，耗时日志 60051.8ms，旧任务数 14 未增加，活动预检 0，未提交任务。全市场性能仍失败。
