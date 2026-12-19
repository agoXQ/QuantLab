## 环境与版本

2026-12-19 本地隔离验收候选。Go 1.25.0、Node 24.11.1、Playwright Chromium、Docker arm64、Nginx Alpine、Grafana 13.4.0、Loki 3.7.0、Prometheus 3.13.7。两仓 retained-v1 第一代，各自测试 run 1、构建 run 2，提交、树与候选差异摘要逐仓一致。目录见 isolation.json，日志和额外用例保留在 /private/tmp/ql-integrate-admin-grafana-1219-0344。前端构建产物用于真实 HTTPS 双域联调。Linux amd64 网关包仅为本地构建，运行联调用 Linux arm64 测试程序。

### QuantLab
- 提交 90a856d13fc3d4492ec328e430f36034840605f5，树 cda21eb1d75faffb4425d54bf2f1be8310a82647
- go.sum SHA-256 a4a05f77d4f65d917b8f7bc4c426392f9c6b74a3048982dce7ddd875add72c44
- 构建 `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o gateway ./app/gateway && tar czf gateway.tgz gateway deploy/production/logging/grafana-admin`
- gateway.tgz SHA-256 88e72428bcf1e492242d5b18d8cd0bc6888410f92052f43aa03a49e9ae85204b

### QuantLab-FE
- 提交 fb1c35c42feaa26a52ed229d7e3c0ae823994ecc，树 4c43b90425000409bb6fff60c62772e90ef3471f
- package-lock.json SHA-256 173bcd11e021d50047453bcd367aaa139318c7e7010df8119b99bb2a1066f1f6
- 构建 `npm ci --offline --ignore-scripts && npm run build && tar czf web.tgz dist`
- web.tgz SHA-256 59d61ed3d53501bb635412ff8a933a872b2d2904b2c232d4c1feda2241a5b85b

## AC、场景、命令、预期、实测、结论与证据

- 后端 bt.log、bp.log。GIN_MODE=release go test -race ./app/gateway/... 及代理目录 python3 check.py 均通过。CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go test -c -tags grafana_stack 生成夹具，使用测试账号和模拟 User 服务。前端 ft.log、fp.log。npm ci --offline --ignore-scripts，tsc --noEmit、变更源码 ESLint、node scripts/grafana.browser.mjs、node scripts/ops.browser.mjs、node --test --test-name-pattern="admin finds" scripts/mcp.browser.mjs 均通过。
- stack.log 来自 bash stack.sh，使用临时 TLS、独立网络、回环随机端口和合成数据。extra.sh、extra.mjs、interval.mjs 为额外独立断言，无候选源码改动。

|AC|预期|实测与证据|结果|
|---|---|---|---|
|01|导航权限独立，保留旧入口|四种权限、关键词、移动端额度查询与确认重置，ft.log|通过|
|03|默认 30 秒，切换后保留时段，关闭仍能手动刷新|ft.log 验证 5 秒档 60 秒 12 次，interval.log 验证 1 小时视图 60 秒刷新、关闭后两分钟零轮询、手动重查仍为 1 小时|通过|
|08|内嵌和独立窗口免二次登录，撤销后拒绝|专属组织 2，ql-ops-7，旧窗口注销后 401，独立名单、重放、换号、过期、服务重启见 bt.log 及 stack.log|通过|
|09|保护预置，自定义可保存重开，双源查询|预置覆盖 400，创建、复制、两种 ds/query 成功。extra.log 证实副本编辑后重启仍渲染新增面板，独立 1 分钟刷新配置保留，原版不变|通过|
|10|慢请求不堆积，隐藏停刷、故障保留快照、拒绝清屏|ft.log 可控时钟、恢复、退避、下钻和回退固定时段均通过|通过|
|11|拒绝伪造、跨域写和越界，原通道可回退|伪造拒绝，CSP 限定父页面，组织切换、管理、生产告警路径与 Live 被拒，停用路由后子域 503、回环管理员仍可读原版。原生签票故障显示重试，ft.log、stack.log|通过|

连续 100 次状态校验均成功，每次一次模拟 User 调用。浏览器耗时 p50 0.7 ms、p95 1.5 ms。单次 docker stats 采样，代理含夹具 68.45 MiB、CPU 0.12%，Grafana 354.2 MiB、CPU 1.60%。不外推生产性能。

## 遗留风险及复验

首次联调遇到夹具重复路由、测试域解析与端口变化，修正后复验。主站 no-referrer 导致交接 Origin 为空，限制到 Grafana 页面使用 strict-origin 后复验通过。文件预置保护、修改和查询使用浏览器内原生 API 并检查实际渲染，未逐项点选编辑器与 Explore。新组织首次页面历史读取返回 404，未阻断面板渲染。仅演练路由回退，未执行生产数据恢复。生产仍需核对独立授权名单、单实例、真实代理 IP、DNS、证书、备份、来源及资源预算。当前未发布。
