## 实现版本与范围

2026-12-19。QuantLab 90a856d、QuantLab-FE fb1c35c。仅开发及隔离验证，不操作真实域名、生产身份或数据。两仓第一代工作树和候选见 review.md。Gateway 单进程，重启需重新进入。原生 Editor 独立授权。

## 任务、AC、测试路径与 Red / Green / Refactor 证据

前端 F 使用 Playwright 与 Vite。后端 B 使用 app/gateway/interfaces/handler/grafana_test.go，代理目录 P 为 deploy/production/logging/grafana-admin。以下均是行为断言，夹具、DNS 及环境错误未用作 Red。

|任务|AC|Red|Green 和重构后回归|
|---|---|---|---|
|1.1|03、10|F node scripts/grafana.browser.mjs，30 秒后 1 次而非 2 次|useOverview 调度及可见性清理，慢请求不重叠、后台恢复、退避及关闭通过，5 秒档 60 秒 12 次|
|1.2|01、03、10|同上，返回缺少已固定时间|快照保留和固定时间，保留手动重查并分开恢复实时，node scripts/ops.browser.mjs 五组通过|
|2.1|01、08|B go test . -run TestGrafana，匿名请求未被 401 拒绝|独立名单复用严格解析，未授权、停用、错误来源通过|
|2.2|08、11|同上，签票得到 404|摘要索引配合锁内二次检查，8 路兑换、过期、上限、换号、退出和重启，go test -race ./app/gateway/... 通过|
|2.3|08、11|P python3 check.py 缺 auth_request 规则|来源限制、清除头和逐次鉴权，bash stack.sh 拒绝伪造、跨站写、Live、管理和告警接口|
|2.4|09、11|同上，缺禁止代理注册和组织设置|专属组织预建，真实 13.4.0 预置拒写、复制、新建、双源 ds/query、重启重读通过|
|3.1|01、08、11|F Grafana 链接不存在|独立路由、受控表单、弹窗及故障提示，修复跨域 Origin 为 null，Chromium 内嵌与独立窗口通过|
|3.2|08、11|F 换号场景无法进入且无撤销路径|订阅身份变更并清屏，浏览器 storage 退出后独立窗口请求 401，Go 旧主体撤销通过|
|3.3|01、03、08 至 11|P 缺兑换及状态路由，浏览器初次交接被拒|全链路回归与路由回退通过。100 次本机模拟 User 鉴权 p50 0.6 ms、p95 1 ms。旧移动端额度脚本更新既有导航定位后查询及确认重置通过|

F tsc --noEmit、变更源码 ESLint、npm run build 通过。未修改预置 JSON。原生保存、查询通过浏览器内原生 API 测试，未逐个点击 Grafana 编辑控件。生产性能、DNS、证书、代理真实 IP 与名单待另行验证。
