# 实现版本与范围

2026-12-25，第一代隔离工作树，QuantLab 1112ebf → c7249f5，QuantLab-FE 5df1e93 → b1ed809。两仓均在 codex/add-research-deletion-1，本地提交。主仓只更新交接材料。绑定树选择 v1.0.0 aec43e9 的默认 devflow-coding。模拟盘实际基线用锁定快照，不需新增实时依赖。

## 任务、AC、测试路径与 Red / Green / Refactor 证据

|任务|首次行为断言失败|最小实现及验证|重构回归|
|---|---|---|---|
|1.1 AC-1|TestDeletionReferenceLock 持锁时保存返回 nil|成员写入与引用扫描共享事务锁，策略以令牌预留|TestDeletionAcrossStores 双库验证草稿、当前发布、旧版本、检查不可用后重试、归档后拒绝新增引用|
|1.2 AC-1/3|TestDeletionOwnerAndIdempotence 允许调用方 0，重复归档再次发布|统一归档和删除，校验归属、状态及令牌，过滤已归档|两账号、子策略保留、TestEndToEnd 与模拟盘 TestRestart 通过|
|1.3 AC-2/3|TestDeletionTerminalOnly 仓储缺少隐藏能力|增加 Hide 与可空时间，锁源任务及重算目标|内存终态、非法状态、权限、重复操作、TestDeletionPostgres 实查源任务和重算关系|
|1.4 AC-2/4|TestDeletionRequiresLogin 返回 404，预期 401|增加独立隐藏路由及可见查询|TestDeletionRoutes 验证取消不隐藏，TestDeletionPagination 及数据库测试覆盖 21 条过滤后满页，旧查询不变|
|2.1 AC-1/3|浏览器 2.1 在趋势策略行找不到更多|共用确认弹窗与类型分流|取消零写入、下架说明、同号组合、广场及 409 冲突通过|
|2.2 AC-2/3|浏览器 2.2 在任务1行找不到更多|终态显示删除记录，未知与在途禁用|窄屏、重算、失败和已取消回测、网络中断无重发通过|
|2.3 AC-4|浏览器 2.3 无法在已选 #12 打开菜单|按账号取消旧查询并刷新，同步 URL|末页移除、保留 #13、刷新和实际 HTTP 联调通过|

## 复现与异常

- 首轮 go test -count=1 ./app/portfolio/internal/logic ./app/strategy/tests ./app/backtest/infrastructure/repository/memory ./app/gateway/interfaces/handler -run TestDeletion，设置 QL_RESEARCH_TEST_DSN。前端从 Vite 运行 node scripts/deletion.browser.mjs，设置 PLAYWRIGHT_MODULE 与 QUANTLAB_BROWSER_URL。
- 复测设 QL_RESEARCH_TEST_DSN、QL_STRATEGY_TEST_DSN，go test -count=1 -v ./app/portfolio/internal/logic -run TestDeletion。设置 FORWARD_TEST_DSN、QL_DELETE_TEST_DSN，go test -count=1 和 go vet 覆盖 ./app/strategy/... ./app/portfolio/... ./app/backtest/... ./app/gateway/... ./pkg/researchref。均通过。前端变动文件 ESLint、研究模块两项 Node 测试、五项 Chromium 测试、tsc --noEmit、vite build 通过。
- 本机 protoc 动态库缺失，改用临时 grpcio-tools 及已有 Go 插件。测试替身补齐 Hide。初始双库夹具与旧组合编号冲突，改为独立库和独立 schema。浏览器测试在菜单动画期间同时匹配两个菜单，改为等待上个菜单关闭。以上均未算作行为失败。
- 临时测试网关首次重复注册 research/assets，移除测试夹具冗余路由。使用固定登录身份 71，前端真实页面连接网关处理器与三个本地 RPC 服务，隔离样本 7871 依次返回策略删除 409、组合删除 204、策略删除 204、隐藏回测 204，重载为空。未接生产登录或生产数据。
- 大量隐藏记录夹具首次与 7871 重号，改用独立编号范围后在临时库事务中插入 10000 隐藏、21 可见，EXPLAIN ANALYZE 可见 ID 查询命中 idx_backtest_visible_user_id，返回 20 行后回滚。
第二代两仓 range-diff 仅多 cherry-pick 来源说明，代码补丁与第一代完全一致，回归记录见 test-report.md。
