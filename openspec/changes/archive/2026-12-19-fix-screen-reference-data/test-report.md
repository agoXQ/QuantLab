# 2026-12-19 验收报告
第 2 代 ce81bf1482aaad09c897e0a94e9b3946e84508a1，隔离 test-3、build-4（完整路径见 isolation.json），树 d7f14b2708b44c1a36aca209a08883f194ff38b2 与第一代一致。Go 1.25.0，PostgreSQL 16 单独空库 second，FORMULA_PUBLICATION_TEST_DSN 指向该库。go test -json -count=1 ./app/formula/... ./app/backtest/... 退出 0，含子测试通过 873、跳过 26、失败 0。日志 /private/tmp/ql-ref-1219-test2.jsonl。跳过的是其他需专项数据或连接的集成用例，包括账户、历史回放与任务库，不作通过计。工作树静态检查通过。
- AC-1.1 TestScreenReferenceHTTP 真实解析、求值与选股处理器，10 间隔超额大于 5% 入选 600519，返回固定快照。
- AC-1.2 同测试区分同码指数股票，拒绝歧义代码。TestScreenReferencePublication 验证数据库两类价格。
- AC-1.3 后者断言确认停牌、缺口、晚发布，前者断言缺数据执行失败。
- AC-1.4 普通 CLOSE>0 选出 600519，引用读取为零。
构建 CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags='-s -w' -o dist/formula ./app/formula，制品 0d1d89e5f17048b1ec5f7a1fe1c99c6c39ac293079cb82a822e5f9bbc8840e2e，与第 1 代一致。未取得用户原策略全文，以等价公式验证。
