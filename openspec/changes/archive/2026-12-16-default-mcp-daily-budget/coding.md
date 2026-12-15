## 第一批

1.1 TestResearchDailyBalance 首次无记录返回 sql: no rows，预期 20。按有效授权关联可选额度行，缺省 20，显式 0 暂停，42 仍受授权 30 限制。
1.2 TestResearchDailyShared 首次提交 compute budget exhausted。按账号加事务锁并锁定存在的配置行。重放首笔后提交到第十九次，两份授权争末次仅一笔成功。将账本移至前日，余额恢复 20。原 TestResearchBudget 仍验证过期、返还、授权不重置。
定向失败用例与实现后回归使用一次性 PostgreSQL 16。go test ./app/mcp/... ./app/backtest/tests && go vet -tags integration ./app/mcp/... ./app/backtest/tests && GIN_MODE=release sh app/mcp/test-postgres.sh 全通过，未用生产账户。版本 d0a7f208bbbd860528b0bf116bea1f66f50233ec。
