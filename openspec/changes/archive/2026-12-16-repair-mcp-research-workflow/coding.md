# 5702596 回归记录
路径 /private/tmp/ql-workflow-1216。各项先断言后修复，最后 go test -count=1 ./app/mcp/... ./app/backtest/... ./app/market/infrastructure/postgres 及对应 go vet 通过。
## 1.1
go test ./app/backtest -run TestResearchTimeout 失败，原配置缺两项（red.log）。为 Preflight、CreateFromPreview 添加 45 秒方法时限，调用及任务保护期逐层留余，SQL 限制在预热起点到结束日。sh app/mcp/test-postgres.sh 的 more 日志中两条路径各延迟 2.1 秒，TestResearchRun 5.61 秒通过，快照、缺口及重试回归通过。
## 1.2
go test ./app/mcp/contracts -run TestResearchSchema 断言五个工具缺少内部结构。补齐共享 Schema 和 V2 示例，保留缺项预览反馈。隔离旅程直接解析示例并预览成功。
## 1.3
sh oauth.sh 在临时 PostgreSQL 执行 TestLifecycle，省略资源返回 400（redoauth.log）。仅对未出现该字段的刷新使用固定资源，保持原绑定校验。oauth-green、more 覆盖错配、过期、轮换和重放。
