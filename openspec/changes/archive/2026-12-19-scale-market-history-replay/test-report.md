# 容量、聚合与研究
候选 d30ef2c58e05fa8ffdf750cdc71d1393f7f9e03c，独立导出1/2，同提交，锁 a4a05f77d4f65d917b8f7bc4c426392f9c6b74a3048982dce7ddd875add72c44。
AC-01 PG16 专用临时容器，缺盘及错标识拒绝。三索引和 25 万行事务迁出再迁回。两次 count、哈希一致，检查路径和对象身份。非生产等量性能测试。
AC-02 TestPackProof 新旧指纹一致，历史来源变更后失效，2026插入不误伤。全仓、vet、竞态、MCP、临时库通过。
AC-03 核对105天，daily_price无可直接补入记录。920641 20251231 S 无盘中时段，前收18.34，因子均1.0944，上下限23.84和12.84，增加单源禁止交易估值；其余无可靠结果，保持排除。
AC-04 正反报告校验通过，正式运行待发布后核实。
go test -p 4 -count=1 ./... && go vet -p 4 ./... && sh app/mcp/test-postgres.sh && MCP_HOLD_PROBE=1 sh app/mcp/test-postgres.sh && MCP_RESEARCH_PROBE=1 sh app/mcp/test-postgres.sh && (cd scripts/market-data && sh test_reconcile.sh) && (cd scripts/market-data && python3 -B -m unittest test_stages test_pack_limits test_compare_years test_retired test_wide) && go test -race -p 3 -count=1 ./pkg/replaydata ./app/backtest/application/backtest ./app/backtest/internal/server ./app/backtest/internal/svc ./app/market/infrastructure/postgres && QL_VERIFY_BOOK=/private/tmp/ql-cap.BZip5VzD/retired.gz go test -count=1 ./pkg/replaydata && sh /private/tmp/ql-cap.BZip5VzD/pg.sh && python3 -B -m unittest discover -s scripts/market-data -p test_capacity.py && sh deploy/production/market-space/lab.sh
