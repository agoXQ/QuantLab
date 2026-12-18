## 实现版本与范围

2026-12-19，TD v1 和已确认原型。双仓 codex/add-admin-observability-1，第 1 代绑定、实际基线见 isolation.json。仅改绑定目录，未动主目录业务文件或线上服务。候选引用见 review.md。门户沿用 React、Ant Design 与额度组件，新增只读 Go 进程及可选 Compose 覆盖文件。没配置运维账号时默认关闭。游标密钥在进程内生成，重启后需重新查询。

## 任务、AC、测试路径与 Red / Green / Refactor 证据

开发回归入口

- B1 在 QuantLab 运行 go test -race ./app/ops/... ./app/gateway/interfaces/handler 和 go vet ./app/ops/... ./app/gateway/interfaces/handler。测试见 app/ops/server_test.go、app/gateway/interfaces/handler/ops_test.go。
- B2 使用 sh app/ops/isolated.sh 启动本机回环端口的一次性 Loki 3.7.0、Prometheus v3.13.7。app/ops/live_test.go 装入 24h 内十万行合成日志。启用 OPS_FE 和 PLAYWRIGHT_PATH 时联调 ops_browser_test.go、scripts/ops.integration.mjs。
- F 在 QuantLab-FE 使用 npm ci --offline --ignore-scripts，PLAYWRIGHT_PATH 指向已安装 Playwright 的 index.mjs，运行 node scripts/ops.browser.mjs。npx --no-install eslint src/features/ops src/pages/Admin.tsx scripts/ops*.mjs 与 npm run build 均通过。首次编译空结果类型错误、全角空格 lint 错误均已修正，未用作失败证据。

|任务|预期失败|实现及回归|
|---|---|---|
|1.1 AC-01/02|TestOpsAccess 期望权限探测和拒绝，基线均为 404|独立名单、会话与 User 复核、同源 POST。额度与运维交叉角色、禁用、错误 Origin、旧额度测试通过，B1 通过。|
|1.2 AC-02/07|TestIsolation 对缺失身份未返回 403|套接字与固定路径、每用户及全局限流。TestOpsSocketRollback、TestConcurrentLimitAndTimeout 验证匿名拒绝、并发恢复、超时及停用，B1 通过。|
|1.3 AC-03/04/07|TestDashboard 未收到部分结果，TestHistoryUsesActualSamples 无服务序列|固定模板，按区汇总并校验快照，真实采样的状态历史与请求趋势。B1 通过，B2 检查各模板和统计总量。|
|2.1 AC-02/05|TestValidation 对非法来源未返回 400|来源限定、脱敏、ASCII 折叠及字面匹配，B1 覆盖特殊字符、凭据、错误区间和模糊测试种子。|
|2.2 AC-06/07|TestPagination 要求首批 100 条，原返回 0 条|固定纳秒边界、补查同时间桶、加密游标。B1 同时间重复正文分 100+1 及跨账号拒绝，B2 跨页比较 300 条不重复。|
|3.1 AC-01/02|F roles 仅运维账号被误拒绝|独立探测，按权限显示页签，四类角色、旧版 404 和直访回归通过。|
|3.2 AC-03/04/07|F panels 监控页 404|复用后台导航并按分区展示指标，缺测与失败分开，F 部分数据源失败仍显示正常请求数。|
|3.3 AC-02/05/06/07|F keyword 日志页 404。窄屏自定义时间得到缺秒的 08:00+08:00|字面高亮与文本节点、取消旧响应、UTC 标准化。F 390px 自定义时间、迟到响应、注入文本和 URL 检查通过。|
|4.1 AC-01 至 AC-07|F drill and revoke 入口 404|F 验证跳转保持纳秒区间、回退和撤权清空，B1 验证敏感值不返回。|
|4.2 AC-02/03/06/07|B2 初次注入 10 万条历史样例仅统计约 10767 条|隔离测试显式 flush 并将 ingester 查询窗口调至 48h，未改生产配置。保留十万条断言。B2 双并发每场景 100 次，首批、续页和看板 p95 分别为 25、155、719 ms，无匹配扫描五批 1.45 秒。旧前端权限入口与新端缺适配器回退分别由原额度测试及 B1、F 验证。|

4.1 联合复验通过。TestOpsBrowser 使用真实浏览器、测试身份、Gateway、Unix 套接字与 B2 容器验证 5xx 跳转、混合大小写、101 条以上续查及返回。Gateway 与上游日志均无合成私密词。独立 nginx:alpine 挂载仓库 nginx.conf，发送相同 POST，未连接上游按预期 502，访问和错误日志均不含关键词，仅验证日志，不算完整代理成功。第二轮 B2 首批、续页和看板 p95 为 147、603、1219 ms，均在预算内。Docker 构建及 Compose 合并校验通过。
