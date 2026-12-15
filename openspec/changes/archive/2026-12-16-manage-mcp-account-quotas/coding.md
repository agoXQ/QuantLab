# 邮箱额度管理 v1.1

1.1 TestQuotaAuditSchema 初次断言 missing quota audit table。增加审计、读写事务，提取账号锁。TestQuotaEdit 验证并发两笔仅一笔成功、暂停、恢复、审计失败后回滚。隔离 PostgreSQL 16 通过。
1.2 TestQuotaAdminLogin 初始 404，要求 401。增加受限精确查询及 mTLS 控制 RPC、网关同源检查，生成双方协议。TestQuotaAdminBoundaries 验证跨站、非管理员、停用、绑定变化和恢复。TestQuotaTargetEmail 使用临时表检验匹配、非模糊与权限。GIN_MODE=release go test ./app/user/... ./app/mcp/... ./app/gateway/... && go vet -tags integration ./app/mcp/... ./app/user/internal/server ./app/gateway/interfaces/handler && GIN_MODE=release sh app/mcp/test-postgres.sh 通过。
1.3 浏览器用例 admin finds 初始缺注册邮箱输入，等待 5 秒超时。增加按权限加载的额度卡片、二次确认和错误提示。独立 tsc、lint、公式、基础及 8 项 Chromium 用例通过，覆盖 360px、非管理员、精确目标 ID 和提交前零写入。
