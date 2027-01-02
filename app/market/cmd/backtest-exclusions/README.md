# 回测异常证券维护

由行情库维护人员执行。在目标环境核实服务版本、数据库和当前用户，使用受控连接配置 QL_EXCLUSION_DSN，限定 search_path 为 public。不要在命令行、日志或版本库中存放口令。只有维护角色需要更新权限，回测服务只需读权限。服务启动和行情同步均不会执行 init。

## 上线前核对

1. 在隔离库重演 app/market/migrations/0002_backtest_exclusion.sql。检查 security.stock_code 唯一索引、已有列类型和冲突记录。初始清单在 app/market/exclusionseed/candidates.tsv，包含 259 条缺限价记录和 600145.SH 的开盘冲突。首批仅适用于该清单。
2. 记录旧镜像、数据库备份及恢复验证结果。生产切换须另获授权，暂停新建和提交。迁移脚本会在事务中增加默认 false 的布尔列与批次登记，锁等待上限 5 秒。等待超时则停止切换。
3. 在维护窗口串行执行。使用下列只读查询将操作前后结果分别存入受控变更记录。新增列首次建立时，原始值为 false。确认身份、不涉及人工变更后再执行初始化。

```sql
SELECT current_database(), current_user, current_schema();
SELECT stock_code, exchange, market, asset_type, status, backtest_excluded
FROM public.security ORDER BY stock_code;
SELECT batch, digest, applied_at FROM public.backtest_exclusion_seed;
```

## 命令

在仓库根构建 `go build -o backtest-exclusions ./app/market/cmd/backtest-exclusions`。按实际目的选择一个命令。

| 操作 | 调用示例 | 预期结果 |
| --- | --- | --- |
| 首次初始化 | `./backtest-exclusions init` | 开盘证据批次 opening-v1 匹配 260 只。若已有标记，实际变更数可小于 260 |
| 人工解除 | `./backtest-exclusions release 000792.SZ` | 仅当该证券仍为已标记时将 true 改成 false |
| 人工标记 | `./backtest-exclusions mark 000792.SZ` | 仅当该证券仍为未标记时将 false 改成 true |

命令校验 CN、STOCK、代码及交易所。身份冲突、错误旧值、文件摘要变化或 SQL 异常会导致事务回滚。提交回执不明时先查询批次和实际值。init 对已完成的批次只列出已解除代码，不会重新标记。手动变更需要记录操作人、依据、时间和前后值，不得通过删除批次来复位。

名单对所有新回测区间生效。先验证普通股票、混合池、全部命中和保留股缺证据，再开放请求。已有预览若本次命中发生变化，须重新预检。旧任务和原版重试仍用冻结样本。

## 回滚

停止新建与提交。未提交的维护事务整体回滚。对已提交操作，逐行比较操作前、操作后和当前身份、标记及后续维护记录。仅对仍可归属于本次变更的行用相反命令恢复，状态有分歧时停下复核，保留批次和新增列。保持能读取新快照的执行器可用，处理完新版本在途任务后再回切服务。最后复查清单、行情同步及旧报告。

## 只读复核

`go run ./app/backtest/cmd/exclusion-audit` 使用 QL_AUDIT_DSN 指向只读行情副本，要求已挂载与 QL_HISTORY_SHA、QL_RETIRED_SHA 一致的历史及退市数据。该工具在内存模拟初始清单，不读取人工调整后的名单。按研究、严格两种模式复核四个窗口，参数 strict 可单独复核严格模式。严格模式若在日线检查被拦截，开盘证据应标为未评估。输出仅用于行情核验，不会提交回测。
