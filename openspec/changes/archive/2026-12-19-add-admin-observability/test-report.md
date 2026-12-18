## 环境与版本

2026-12-19。本机隔离候选，账户与日志使用合成数据。版本与目录以 isolation.json 为准。

Go 1.25.0 darwin/arm64、Node 24.11.1、npm 11.6.2、Chromium、Docker。两仓均使用保留版本 v1.0.0、devflow-test。执行目录父级 /private/tmp/ql-admin-1219-ops，运行 1 用于测试，运行 2 单独构建。每仓两次导出 commit、tree、diff digest 一致。日志为 go.log、browser.log、joint.log、vite.log、docker.log。

- B 执行 go test -count=1 -race ./app/ops/... ./app/gateway/...、go vet ./app/ops/... ./app/gateway/interfaces/handler、Compose 叠加配置校验，均通过。有测试的包为 ops 和 handler。B2 按 coding.md 在运行 1 设置 OPS_FE 指向前端测试目录，PLAYWRIGHT_PATH 为本机缓存的 Playwright index.mjs。sh app/ops/isolated.sh 完成查询及浏览器联调。
- F 两次均 npm ci --ignore-scripts --offline。测试执行 npx --no-install eslint src/features/ops src/pages/Admin.tsx scripts/ops*.mjs 和 node scripts/ops.browser.mjs。5 个场景均通过。构建使用 npm run build，Vite 7.3.5 完成。本机构建另用模拟响应检查页面。

## AC、场景、命令、预期、实测、结论与证据

|编号|独立验收场景与预期|实测|
|---|---|---|
|AC-01|运维、额度、两者、无权限四类用户只能看到对应入口，旧端可进入额度页|F roles 及 B TestOpsAccess 通过，额度权限独立|
|AC-02|匿名和撤权请求被拒，换权限后不残留正文，Cookie 与关键字不可泄露|B TestOpsSocketRollback、F 撤权、B2 合成词检查通过。Nginx 单独日志检查见 coding.md|
|AC-03|同一批 10 万条 502 的访问量和 5xx 均为 10 万，服务与资源有采样才显示|B2 TestLive 两项均为 100000，Prometheus 固定模板可执行，数值样本和缺测用 B1、F 验证|
|AC-04|从错误卡片进入搜索保留时间与状态，返回可继续看板操作|F drill and revoke 及 B2 TestOpsBrowser 通过|
|AC-05|英文忽略大小写、中文和标点按字面，非法条件拒绝，整分钟时间合法|B TestValidation、TestPagination、F 自定义时间及 B2 混合大小写通过|
|AC-06|100+1 条同时间记录完整，后续不同时间页无重项，旧响应不得覆盖新词|B TestPagination、B2 300 条唯一与浏览器续页、F 迟到结果通过|
|AC-07|单源失败不伪造零值，超时和并发超限可恢复，空结果与错误分开|B TestDashboard、TestConcurrentLimitAndTimeout、F panels 和 B2 无匹配通过|

B2 的查询服务两路并发，每类预热后 100 次，10 万行 24h 样例。首批、续页、看板 p50 为 15.2、14.0、659.4 ms，p95 为 20.4、20.5、908.5 ms，分别低于 2、2、4 秒预算。无匹配用 5 批共 1.65 秒。测试未报告请求失败。性能计时不含浏览器和外网。

## 本机构建记录


- QuantLab 80666718edb0013e6d27f524095cf15c561a9c55，tree 1b337e1d08b349de806d4ad98f8eea7d89c1ebc0。go build -trimpath -o gateway ./app/gateway + docker build -f deploy/production/logging/ops.Dockerfile -t scratch-local/quantlab-ops:8066671 . + docker save，连同 compose.ops.yaml 打包。backend.tar SHA-256 24b53678ac0ceeb4912286645fd5b2e4746bcef7593aecd0719c7e7f115a18e6。依赖摘要 go.mod a89e380ce25c63ab5051539c6039df1a0403e2b985849c52aee62924f77e8110 go.sum a4a05f77d4f65d917b8f7bc4c426392f9c6b74a3048982dce7ddd875add72c44。

- QuantLab-FE 8516a1606b5404503cf7f732976c1d110ba9585e，tree 3309ab298e60df88d5932eb4e013015c44603896。npm run build + tar -cf frontend.tar dist。frontend.tar SHA-256 084a0c684c0e65627d5d8fb2df937ed1f6aae13b2f3acc3ce878e4338e516c47。依赖摘要 package-lock.json 173bcd11e021d50047453bcd367aaa139318c7e7010df8119b99bb2a1066f1f6。

## 遗留风险及复验

开发期首次历史注入可见性和自定义时间缺秒问题见 coding.md，独立复验均通过。浏览器登录和 User 状态为替身，Loki 使用隔离写入和 flush，未接入生产主机指标或生产身份。未独立采集峰值内存，未执行生产回滚。日志只覆盖已采集内容，延迟到达需刷新。构建为本机验证制品，不能直接用于生产发布。后续按授权另核对目标平台、账号名单、组权限、实际采样及目标版本。待产品验收。
