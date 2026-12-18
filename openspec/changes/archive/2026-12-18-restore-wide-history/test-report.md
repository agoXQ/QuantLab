# 历史行情恢复
df6c758fe741d5c52be2671700bf8f1f5e6a5616 运行 3/4，树 500cc337692c016099338aedaec056807823f2a4，依赖锁 a4a05f77d4f65d917b8f7bc4c426392f9c6b74a3048982dce7ddd875add72c44。运行1/2对应文件解码未通过的旧候选，禁止发布。
- AC-01 1401 行，359 只北交所核对 stock_basic，1042 沪深核对 BaoStock。原始空行294266位于区间外。7901 双源和1878 单源补充候选，尚有105待核验。物理行情和已核验数据库停牌优先，候选数不等于实际补入数。
- AC-02 复用旧206，验证旧文件及新版 SHA，TestDatedPool、退市日清算、TestActualRetired、竞态、全仓、vet、MCP 隔离库和构建通过。
- AC-03 日期传输压缩，TestColdWide 指纹等价。因子冲突4次，600321、600837、600898 重取一致，分红记录不足以裁定。按原价和零回收压力假设，不推定实际清算。样本比例与补充数据双源率分列。
- AC-04 上线后独立执行，结果见 release.md。
go test -p 4 -count=1 ./... && go vet -p 4 ./... && sh app/mcp/test-postgres.sh && MCP_HOLD_PROBE=1 sh app/mcp/test-postgres.sh && MCP_RESEARCH_PROBE=1 sh app/mcp/test-postgres.sh && (cd scripts/market-data && sh test_reconcile.sh) && (cd scripts/market-data && python3 -B -m unittest test_stages test_pack_limits test_compare_years test_retired test_wide) && go test -race -p 3 -count=1 ./pkg/replaydata ./app/backtest/application/backtest ./app/backtest/internal/server ./app/backtest/internal/svc ./app/market/infrastructure/postgres && QL_VERIFY_BOOK=/private/tmp/ql-wide.cGKvCtMt/retired.gz go test -count=1 ./pkg/replaydata && sh /private/tmp/ql-wide.cGKvCtMt/pg.sh
