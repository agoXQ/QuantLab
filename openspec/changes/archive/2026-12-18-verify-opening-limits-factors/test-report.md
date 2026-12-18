# 隔离验收
2026-12-18 候选 218bfbfbd00ae77b2a8e0ca5b2467d8cd4aa5144，独立导出 test 1 与 build 2。go.sum a4a05f77d4f65d917b8f7bc4c426392f9c6b74a3048982dce7ddd875add72c44，Python requirements cbbb6864690e01f5d906b2180c0ebbd50820c763f792ac1012b45c0141882e41。
go test -p 4 -count=1 ./... && go vet -p 4 ./... && sh app/mcp/test-postgres.sh && MCP_HOLD_PROBE=1 sh app/mcp/test-postgres.sh && MCP_RESEARCH_PROBE=1 sh app/mcp/test-postgres.sh && (cd scripts/market-data && sh test_reconcile.sh)
AC-01 触板方向及非开盘触板、PG16 修订撤回和旧版冻结，AC-02 非有限值、相邻变动与撤销，AC-03 上市日与核验重放、AC-04 MCP 研究及回退均通过。附加 PG TestSupplement、TestVerifiedHistorySQL、TestFrozenHalt 及行情、回测 svc/server/application 四包 race 通过。线上真实策略另见发布回执。
风险包括历史限价可用期和无同日事件，未验证全市场时延。
