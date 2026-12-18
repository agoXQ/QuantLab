# 2026-12-18 行情专项验收
81882fea008ed23d5a9ebbd24a52c2cd463f1282 导出 1 和 2 同树 a30faf7f7a86acd055f83ba053c63273c9c6dec8。生产已有 baostock 0.9.4 与 psycopg 3.2.13，依赖见 scripts/market-data/requirements.txt。
- AC-01 至 05 七项断言和 PG16 一次性数据库验证通过，覆盖错误代码、重复日期、空成交、价格矛盾、日内停牌、缺失参考、旧表一致、重复执行、约束回滚、历史记录保留及确认视图分离。
- 市场、回测包回归及临时库 MCP_RESEARCH_PROBE TestResearchRun 13.00 秒通过。
- 生产只读采集验证见 coding.md。2025 上海深圳当前上市池 5226 只原上市日缺失，按 BaoStock 上市区间初筛 450 只有缺口。历史股票池、北交所和其他年份的全市场补数未覆盖。指数 2020-01-01 至 2026-12-17 预期 6 × 1687。旧服务不会读取新 schema。
- 独立构建与测试源 SHA256 相同 f4708fdba029fc15042344a4e063aa22e1515f1abe4bd2c2a71beb8cc431cab4。回退停止命令，保留隔离数据，不更改旧入口。
```sh
(cd scripts/market-data && sh test_reconcile.sh) && go test -count=1 -p 4 ./app/backtest/... ./app/market/... && MCP_RESEARCH_PROBE=1 sh app/mcp/test-postgres.sh
python -B -m py_compile scripts/market-data/reconcile.py && install -m 640 scripts/market-data/reconcile.py bao-history.py
```
