# 第二轮验证入口

2027-01-01，所有时刻按本地 Asia/Shanghai。从 [独立预期](../test-01/expected.md) 和原始 23 个场景推导。使用一次性 Docker PostgreSQL 16.16、Chromium、Go 1.25.0、Node 24.11.1、npm 11.6.2。复现须改用全新导出路径及空的专用容器。所有测试创建合成用户，禁止复用业务库。以下记录本次已经执行的操作，省略凭据。保留的原始输出目录为 `/Users/agoxq/.devflow/test-runs/admin-reset-0101-02-output`，文档目录仅保存已检查的摘要和无凭据日志。

## 来源与构建

- 独立启动器使用 retained-v2，动作输入见本目录的 b- 和 f- JSON。先核对 status、plan。变更后的后端重新 stage，逐字节比较 git diff --no-ext-diff --no-textconv --binary --full-index --cached 与已评审的来源差异，复核 dev、版本回执和运行文件后 freeze。前端计划摘要与首轮相同，保留原冻结清单，重新执行两次 export。按导出回执核对 tree、commit、purpose 和 run。
- 两仓根路径前缀 ROOT 为 `/Users/agoxq/.devflow/test-runs/admin-reset-0101-02`。测试使用 -b-test 和 -f-test，构建使用 -b-build 和 -f-build。前端两目录均执行 `npm ci --offline --no-audit --no-fund`、`VITE_FORWARD_ENABLED=true npm run build`，构建含模拟盘浏览器回归。对 dist 所有文件按名称排序生成 SHA-256 清单并 cmp。两份 package-lock.json 摘要相同。
- 后端在 -b-build 以 `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o release/$name ./app/$name` 分别构建 user、gateway。-output 下的同名文件为这两份制品的硬链接。迁移、最小授权、启用、清理、清单脚本、Nginx 及说明一并封装。两包分别留在各自构建目录。包及解包内容检查记录见 [output-verification.log](output-verification.log)、[b-release.sha256](b-release.sha256)、[f-build.sha256](f-build.sha256)、[packages.sha256](packages.sha256)。
- 后端依赖使用 [b-lock.txt](b-lock.txt)，前端见 [f-lock-build.txt](f-lock-build.txt) 与 [f-lock-test.txt](f-lock-test.txt)。没有把测试夹具、临时证书、测试账号或 DSN 打入包。

## 命令与证据

| 编号 | 位置和测试命令 | 记录 |
| --- | --- | --- |
| W 补测 | 设置 ROOT 后在报告证据目录运行 `node admin_negative.mjs`。对前端测试目录的生产构建注入延迟、复核失败、撤销响应丢失和会话过期响应 | [反例](admin-negative.log) |
| G | 后端导出。USER_TEST_DSN、USER_STATS_TEST_DSN 指向 reset_test，RESET_TEST_DSN 指向 reset_flows。运行 `go vet ./app/user/... ./app/gateway/... ./pkg/resetwire` 和 `go test -count=1 -v ./app/user/... ./app/gateway/... ./pkg/resetwire` | [回归](go-all.log)，[静态检查](vet.log) 退出 0 |
| R | 同上。对 ./app/gateway ./app/user/tests ./app/user/domain/passwordreset ./pkg/resetwire 运行 `go test -count=1 -race -v`，-run 模式 `Test(Reset\|Revoked\|StaleProfile\|PairVersions\|Boundaries\|PolicyDrift)` | [竞态检测](race.log) |
| P | deploy/production 执行 `python3 -B -m unittest -v test_reset_policy`，用 nginx:1.28-alpine 加载原 nginx.conf 执行 nginx -t。app/sqlconsole 配置独立 QL_SQL_TEST_DSN 后执行 `GOWORK=off go test -count=1 ./...` | [清单](policy.log)、[代理](nginx.log)、[SQL](sqlconsole.log) |
| W | 前端测试目录对变更页面、重置模块与脚本执行 ESLint，执行 `node scripts/password-reset.browser.mjs`。Vite preview 在 127.0.0.1:52873 服务测试构建，QUANTLAB_BROWSER_URL 指向它，执行 `node scripts/panel-alignment.browser.mjs`，另执行 `SQL_TEST_DIST=1 node scripts/sql-console.browser.mjs`、`node scripts/ops.browser.mjs` | [表单](browser.log)、[工作台布局](panel.log)、[SQL 页面](admin-sql.log)、[运维](admin-ops.log)，[ESLint](lint.log) 退出 0 |
| X | RESET_BROWSER_TEST 为前端测试导出的 scripts/password-reset-live.browser.mjs 绝对路径。后端执行 `go test -count=1 -tags resetbrowser ./app/gateway -run TestResetBrowser -v` | [浏览器联调](live.log)，使用合成域名和初始身份，真实重置处理器，网络丢包由浏览器模拟 |
| Y | 单独注入 COMMUNITY_TEST_DSN、SIDEBAR_TEST_DSN、FORWARD_TEST_DSN、MARKET_INGEST_TEST_DSN，分别为 community_test、sidebar_temp、forward_temp、ql_funds_test。前端测试 dist 在回环 52879 端口预览。COMMUNITY_TEST_FE、FUND_RANKINGS_FE 取前端测试目录。按日志列出的 4 个用例执行 `go test -count=1 -v ./app/gateway/interfaces/handler -run ...`，再执行 `go test -count=1 -v ./app/market/internal/server -run '^TestFundRankingsBrowserRPC$'` | [网关补测](extra.log)、[排名](rank.log)，后者内部调用 TestFundRankingsBrowser |
| L | 新旧各执行 `go test -timeout 25m -tags resetload -run '^TestSessionLoad$' -count=1 -v ./app/user/internal/server`。独立 reset_load 库迁移后写合成用户 42，池上限 8。旧版本从 6cb652c9 导出，复制相同驱动并仅移除 BEGIN VERSION CHECK 至 END VERSION CHECK 回调。每组独立池、同机定速并行。 | [旧](load-old.log)、[新](load-new.log) |

## 真实 HTTPS 路径

使用 Docker 回环端口和隔离网络命名空间。测试进程使用 Linux amd64 制品，经本机 Rosetta 运行。只把 Nginx 监听改成隔离 TLS 端口并加临时自签名证书，应用与 PostgreSQL 不暴露到外部。测试客户端仅对本地固定回环地址忽略测试证书校验。密钥、应用日志和数据库在短期夹具内。服务以受限 qauser 连接，bcrypt 成本 10。测试容器进程使用相同的隔离用户，未模拟线上操作系统用户隔离。

1. T 组在本目录以 ROOT 环境变量指定本轮前缀。运行 `python3 -B tls_fixture.py`、`python3 -Bu tls_accept.py`、`python3 -Bu tls_edges.py`。仅在专用夹具上重置数据，组间避开一分钟的网关窗口。[启动](tls-setup.log)、[完整凭据链](tls_accept-02.log)、[边界和故障](tls_edges-01.log)。脚本调用 [tls_api.py](tls_api.py)，生成随机合成口令，不保留明文或可用链接。
2. W2 组将该一次性库的用户、链接、限流和审计夹具重新初始化，运行 `node tls_browser.mjs`。通过真实注册和登录接口获得身份，浏览器经 Nginx 访问实际管理页、公开页及 API。剪贴板替换为内存接收器，未更改系统剪贴板。[实测结果](tls-browser.log)。
3. U 组在新的临时栈执行 `python3 -Bu tls_upgrade.py`。旧版由归档交付源码 e675dc23 导出，同上交叉编译，保存为 -output/previous-user 和 previous-gateway。[旧二进制](legacy-build.log) 的 Gateway 摘要与生产一致，User 是源码重编，摘要与在运行的版本不同。验证旧 schema、无 sv 令牌、备份回读、锁超时、增量迁移、混合进程与禁用开关。[升级回退记录](tls_upgrade-03.log)。
4. H 组在新的空栈运行 `python3 -Bu tls_perf.py`，记录真实登录、恢复及控制请求的耗时和拒绝结果。与 L 组共享主机，数据库独立，数据不混入 L 组分位数。[完整请求](tls_perf.log)。

首轮原始问题在 [test-01](../test-01/tls_accept-01.log)，复现和修复过程见 [Coding](../../coding.md)。第二轮夹具也记录三次启动问题，不计为产品判定。tls_accept-01 的隔离校验仍指向首轮容器，在访问账号前停止。tls_upgrade-01 的 PID 判断未识别 Rosetta，-02 中 docker cp 至 tmpfs 后旧进程未启动。保留精确容器与进程检查，改用专用二进制目录并重建空栈后执行 -03。只使用成功完成的实测项作为通过依据。
