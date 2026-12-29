### 候选导出补验
目录 `/private/tmp/qlq-redesign-be-22eb83b484-test-01`，核对主仓 review 与 isolation，提交 22eb83b48411aaec0063a0fb164ec4375630e595，绑定工作树 inspect 与 check --action test --json 均通过。测试使用 qlq-1229-pg 新建的空数据库，关闭 Go 依赖网络和上游行情凭据。下方两个 DSN 为本机 127.0.0.1 连接，省略凭据。

```sh
docker exec qlq-1229-pg createdb -U postgres breadth_test
docker exec qlq-1229-pg createdb -U postgres quote_forward_http
docker exec -i qlq-1229-pg psql -U postgres -v ON_ERROR_STOP=1 -d breadth_test < app/market/infrastructure/postgres/market_ingest/schema.sql
docker exec -i qlq-1229-pg psql -U postgres -v ON_ERROR_STOP=1 -d breadth_test < app/gateway/interfaces/handler/testdata/chart_window.sql
export GOPROXY=off DAOSHARE_API_KEY='' GIN_MODE=release
FORWARD_TEST_DSN="$QUOTE_FORWARD_HTTP_DSN" go test ./app/gateway/interfaces/handler -count=1 -run '^TestForwardHTTP$' -v
go test -c -o /private/tmp/qlq-rpc-22eb83.test ./app/market/internal/server
go test -c -o /private/tmp/qlq-window-22eb83.test ./app/gateway/interfaces/handler
BREADTH_E2E=1 BREADTH_TEST_DSN="$BREADTH_TEST_DSN" /private/tmp/qlq-rpc-22eb83.test -test.v -test.run '^TestBreadthFixtureRPC$' &
serverpid=$!
# 已等待 5191 空闲及确认监听者为上行服务 PID
CHART_WINDOW_HTTP=1 /private/tmp/qlq-window-22eb83.test -test.v -test.run '^TestChartWindowHTTP$'
wait "$serverpid"
```

- TestForwardHTTP 通过，1.53 秒。实际验证预览、创建、读取版本 V3、越权访问账户、订单与停止均返回 404。日志 /private/tmp/qlq-forward-http-22eb83.log。
- 该次未运行 TestPatternHTTPFixture 和 TestBreadthBrowser。前者为 12 分钟形态接口托管器，另需专用 56550 端口形态服务。后者要求广度业务数据与配套 FE 浏览器环境，行情窗口数据无法代替广度业务夹具。
- TestChartWindowHTTP 原始夹具 5000 股 × 240 个会话，在本次新建的独立 breadth_test 库内，原版 schema.sql 及 chart_window.sql 写入后完成 ANALYZE。测试保留原有 2 秒上限及 30 次检查，不增加索引、不变更配置和源码。所有回环使用 127.0.0.1:5191，启动前检查端口空闲并在请求前核对进程归属。
- 前两轮均于 688017 首次 flow 请求失败。此前 chips 和 valuation 4 次均通过。第一次 HTTP 504、2.002644375 秒、0 行。第二次 504、2.00400975 秒、0 行。见 /private/tmp/qlq-chart-http-22eb83.log 与 /private/tmp/qlq-chart-http-22eb83-repeat.log。
- 查询版本差异 `git diff --stat 6fc66de95d705173606399f49cf39a1001117cee 22eb83b48411aaec0063a0fb164ec4375630e595 -- app/market/infrastructure/postgres/market_ingest/{chart.go,month.go,schema.sql} app/market/internal/server/dashboard.go app/gateway/interfaces/handler/{chart.go,chart_window_test.go,testdata/chart_window.sql}` 无输出。新增序列与日历均为另设路由，旧 chart-context 路由仍调用 h.chartContext。
- 单独在 `/private/tmp/qlq-legacy-chart-6fc66de-1229` 解出 `git archive 6fc66de95d705173606399f49cf39a1001117cee -- go.mod go.sum go.work go.work.sum app pkg api`，用同命令编译、运行对应 6fc66de 后缀的两个测试二进制。同一数据库的基线运行 30 次通过，8.42 秒，最慢 688017 首次 flow 1.44742325 秒。见 /private/tmp/qlq-chart-http-6fc66de.log。
- 同一独立库只读事务内按旧 chartQuery 的 flow 分支拼接查询并 EXPLAIN ANALYZE，未调整库结构或测试超时。见 /private/tmp/qlq-chart-plan-22eb83.sql 和同名 log。既有 sector_member_pkey 按 (source,trade_date,ts_code,con_code) 排序，本次 Index Only Scan 命中 12940 个共享缓冲页、Heap Fetches 为 0，耗时 697.630 ms，占全查询 782.706 ms 约 89%。已有查询中此项是明显耗时点，未据此直接归因先前两次超时。
- 保留夹具和候选测试二进制，旧版退出后启动候选回环 RPC，按同一原始命令又完整运行两轮。两轮均通过，每轮 30 次 HTTP 200 且 240 行，字段预期正确，全部短于 2 秒。首轮 7.27 秒，最慢 688017 flow 1.158221084 秒。下一轮 7.01 秒，最慢 000001 flow 716.371167 毫秒。见 /private/tmp/qlq-chart-http-22eb83-postbase.log、/private/tmp/qlq-chart-http-22eb83-postbase2.log。测试未清数据库缓存，前两轮失败保留。相同 SQL 路径没有显示候选独有的性能退化，仍有负载敏感的超时风险，不能宣称冷读稳定达标。

