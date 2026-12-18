# 管理后台监控与日志查询 · TD v1

## 统一语言与上下文

按前端 origin/dev 3f8b9b6 的 AppLayout、Admin、useAdminAccess，后端 origin/dev 9731c28 的 app/gateway/interfaces/handler/quota.go 和主仓 deploy/production/logging 设计。引用为本地查阅版本，不代表实时生产基线。开发前分别确认包含后台及监控配置的提交。

|术语|规则所有者|对下游的承诺|
|---|---|---|
|运维查看者|Gateway 会话、User 服务和独立配置|仅有效且明确指定的账号可读，两项权限互不推导|
|监控区间|Gateway 查询用例|以服务端时间为准，UTC 半开区间 [start,end)，前端以北京时间标明起止|
|快照与趋势|Prometheus、Loki 及只读适配器|快照显示实际采样时间，趋势有时间轴，缺测留空|
|可搜索日志|Alloy 采集，适配器负责二次脱敏及匹配|仅查 production 的已留存正文，来源决定可用标签|
|查询页|只读适配器|固定条件，按纳秒时间倒序，游标仅用于同一账号和查询|

不建立业务写模型，无新表、跨服务写事务、事件或补偿。Gateway 的管理查询用例依赖账号核验及只读查询接口，Gin 和传输层只转换参数。查询适配器独立于额度领域，不依赖 MCP 服务。时间、筛选和值校验使用共享 Go 类型，数据源实现依赖查询接口。

## 领域规则与不变量

1. 新配 QUANTLAB_OPS_VIEWER_IDS，逗号分隔正整数账号 ID。空、解析失败或开关关闭均拒绝全部运维读取。每次请求由 requireLogin 取得主体，核对名单并用 User.GetUser 复核 ID 和 status=1。禁止采信客户端主体。额度仍走 MCP_QUOTA_ADMIN_ID 与旧接口。配置变更经受控重载或重启生效。
2. 查看者搜索的是最终可展示正文。沿用 alloy.config，service 主要保留错误，access 只有方法、路径、状态、字节数。适配器再清除 URL 查询串、敏感路径片段、认证头、Cookie、令牌和密码值。疑似凭据无法安全解析则整行遮蔽，不返回原始标签集合。脱敏后去掉搜索词首尾空白，以 ASCII 大小写折叠做连续字面匹配，空词不限制。仅输出文本，高亮用文本节点。例「同步.A+」可匹配「同步.a+」，不能匹配「同步Xaa」。
3. 关键词仅进 POST 请求体和短期内存，禁入 URL、浏览器持久化、请求日志、追踪、错误信息、上游表达式及指标标签。审计仅记主体、动作、耗时、结果码及数量。禁用请求体采样，响应一律 no-store。所有上游查询由固定模板构造，环境固定，标签枚举或严格校验并转义。
4. 来源与筛选取交集。access 支持 status（三位 HTTP 码或 5xx），nginx_error 支持 level，service 和 task 支持 unit、level。unit 必须符合 Alloy 对应的 quantlab@ 或 quantlab- 服务名及 .service 后缀，level 仅允许采集级别。全部来源仅允许时间和关键词。切换来源清除不适用条件，服务端拒绝矛盾组合。

## 方案权衡与接口契约

### 数据路径

浏览器 → 同源 Gateway → 宿主机 Unix 套接字 → Compose 内只读查询适配器 → Loki / Prometheus。新增小型 Go 查询进程，只加入 logging 的 internal 网络，仅挂载专用运行目录，套接字 0660、专属组仅授权 Gateway 及适配器，进程非特权，不挂载 Docker socket、日志卷或 Grafana 凭据。内部仅接受下列两类结构化读请求和 Gateway 注入的主体，固定上游地址，禁重定向。独立设置各源超时、并发和响应大小限制。适配器中断只影响运维数据。

备选为宿主机 Gateway 直接调用绑定回环的两个数据源，少一个进程，但会让宿主机其他进程也能直接提交任意查询。当前 compose.yaml 未发布这两个端口，选套接字方案以保留隔离。Grafana 继续原有运维用途，站内无需第二次登录。

### 对外 API

前缀 /api/v1/admin/observability，成功沿用 code=0 和 data，失败返回 HTTP 状态、同值 code、稳定 reason 和安全文案 message。POST 要求唯一且匹配站点的 Origin、X-QuantLab-Control 为 1、application/json、请求体最多 16 KiB，拒绝未知字段。全为幂等读，重复调用可能观察到新采样，无自动无限重试。

|方法及路径|输入|data|
|---|---|---|
|GET /access|仅会话|enabled 布尔值，已登录无资格为 false，无账号列表|
|POST /dashboard|window 为 15m、1h、24h，默认 15m，可带原 end 恢复区间|start、end、updatedAt、sections，各区含 state、sampledAt、值或时间点数组及可用跳转条件|
|POST /logs/search|start、end 同时提供或同时省略，默认最近 15 分钟。可选 kind、unit、level、status、keyword、cursor|start、end、items、nextCursor、hasMore。每项含页内可区分的 id、time、kind、适用标签及 text|

时间用 RFC3339Nano 字符串，前端传回原串，不经毫秒截断。拒绝未来结束、倒置和超过 24h 的区间。401 未登录，403 无权限或来源不合法，503 AUTH_UNAVAILABLE 表示身份不可核实，三者都清空运维数据。400 非法筛选或游标不匹配，410 游标过期需按原条件重查，413 请求过大，429 并发超限，502 上游失败，503 QUERY_LIMIT 表示无法保证完整结果，504 超时。数据故障保留条件并允许手动重试。部分看板失败仍返回 200，各区区分 ok、empty、error，全部失败返回对应故障。权限失败优先于数据处理。

前端 src/api/client.ts 的 ApiError 增加可选 reason，兼容旧响应。sections 固定键 traffic、host、api、tasks。每区形如 {state, sampledAt, values, series, rows, reason}，无值用 null，集合缺省为空。values 按区分别提供 requests、http5xx，cpuPct、memoryPct、rootDiskPct，qps、successPct。series 为相同指标名到 [时间,数值或 null] 数组的映射。rows 按 type 区分 service(name,active)、error(route,status,count)、progress(dataset,completePct)、task(unit,lastAt,outcome)。outcome 取 success、failed 或 unknown。日志 status 用字符串，末页 nextCursor 为 null。前后端共用成功、部分失败、权限失败及分页样例做契约测试。

### 看板与跳转

|区域|查询口径|交互|
|---|---|---|
|生产日志|Loki access 区间总量和 status 为 500–599 的数量|5xx 带 kind=access 和 status=5xx|
|主机|沿用 quantlab-host.json 的 CPU、内存、根盘使用率表达式|显示百分比及趋势|
|服务与接口|沿用 quantlab-apis.json 的 /api/v1 请求速率、2xx/3xx 成功占比、错误排行与 quantlab_service_active|无请求时成功率为空，错误排行仅返回规范化路由|
|同步任务|quantlab_market_sessions 按 dataset 计算完成率，按 quantlab-tasks.json 的任务 unit 取区间最近事件，明确成功或失败才标终态|按 unit 跳转 kind=task，数据集无法对应单元时仅按任务来源筛选|

按原看板固定速率窗口，趋势步长向上取整至每序列最多 300 点。用 quantlab_snapshot_timestamp_seconds 和 quantlab_snapshot_success 校验采集，失效标明缺测，不能用零填充。对数值聚合和日志查询做区间边界对照测试。仅在确认有访问样本时把无 5xx 记作零。

前端在 AppLayout 分开探测两项资格，任一通过显示后台，保留 /admin/mcp 的独立守卫。新增 /admin/monitor、/admin/logs 和返回入口。按路由懒加载。看板手动刷新滚动到现在，跳转时仅带原始起止与白名单筛选，返回用原 end 重建。日志单独提交，清空词保留筛选。页面内存按会话隔离，条件变化重置分页，AbortController 取消旧请求并核对请求序号。退出、换号、拒绝或身份核验失败时清理结果、游标及在途请求，重新聚焦复核资格。额度与运维故障互不阻塞。

### 可重复分页

向 Loki query_range 按时间倒序分块取候选，固定 end，服务端脱敏后匹配，收集 101 条以判断下一页，最多返回 100 条。块满时对最旧纳秒单独补查完整桶，按时间降序、规范化流标签、原文摘要及相同记录的出现序号稳定排序，处理完桶后才移至更早时间。禁止仅用最后时间减一翻页。单桶触及上游上限时按互斥标签拆分，仍无法证实完整则明确 QUERY_LIMIT，不返回伪完整页。

游标以服务端密钥认证加密，绑定账号、规范化条件摘要、区间、最后排序位置及 10 分钟有效期。续页重新核权并重取边界桶，跳过已读位置。相同内容多次出现仍保留次数。完整性基于固定留存记录集，Loki 无跨请求快照，延迟写入需刷新重查。大范围稀疏搜索按扫描预算返回可继续的扫描位置，hasMore 表示仍可继续，空批次带游标显示「继续搜索」，仅扫描结束无结果时显示无匹配。超时不推进游标。

## 数据迁移与回滚

无数据库迁移、采集或保留策略变更。按授权先核对实际 Compose 网络、宿主机组权限、标签和版本，部署适配器并验证无新增监听端口，再上 Gateway（默认关闭），配置指定测试身份及密钥验证拒绝和可读路径，最后发布前端。先验证旧前端配新后端和新前端配旧后端（探测 404 隐藏新入口）。AC-02 泄露或错误授权即时关闭查看权限并撤销游标密钥。AC-01/04/06 前端异常回切静态版本，AC-03/05/07 数据异常关闭新入口、回退 Gateway 和适配器。保留原额度、Grafana 和全部采集数据。生产操作需另行授权。

## 测试计划及性能预算

任务按 AC 关联单测、契约、隔离集成与浏览器测试。用合成日志及仓库对应版本 Loki、Prometheus 对照原看板，覆盖时区、边界同纳秒、脱敏、超时、撤权和旧版兼容。验证 Nginx、Gateway、适配器及上游日志均无测试密文。测试用独立环境，不读取真实用户日志。

初始预算待实测：每账号最多 2 个在途数据请求，全局 8 个，单次搜索扫描上限 2 万条或 16 MiB，分块先到先停并保留续查点。看板每请求上游并发最多 3。模拟 24h 10 万条、2 个并发用户，预热后每场景 100 次，记录首批、续页、看板 p50/p95、错误率、扫描量和峰值内存。目标首批与续页 p95 ≤ 2s，看板 ≤ 4s，总截止 6s。另测无匹配全程耗时与批数，不能以空批次算作搜索完成。未达标先定位瓶颈再评审调整。
