# G5 本地验收记录

## 范围与前提

2026-12-30，第 1 代工作树，后端 `d6fe46c788` 和前端 `9df763bdd7`，两仓均取 testRun 1。主仓严格校验和两仓 Test 准入通过。测试程序未改动导出源码。Go 1.25.0、Node 26.9.0、Chromium 149.0.7827.55，Vite 回环端口 5293，独立 PostgreSQL 16.16 容器 `ql-g5-accept-1230` 回环端口 55493。每组用独立临时 schema 并在退出时清理。

依据[事先约定的预期](checks.md)和[总清单 34–42](../plan.md)验收。甲乙为测试账号，登录表单使用合成资料，用户登录及续期响应由夹具提供。社区请求由 Playwright 转发至真实本地网关，经过 JWT 校验、社区 gRPC 和 PostgreSQL。登录失效时发送无效测试令牌以取得实际 401，另模拟续期被拒。其他业务服务未纳入本组。390px 使用触摸模拟，未在实体手机上验证。

## 验收结果

| 序号 | 结论 | 实测与证据 |
| --- | --- | --- |
| 34 | 通过 | [登录回跳](04-browser.log)覆盖列表回目标详情、详情保留查询参数和评论锚点、取消登录与完成登录均未自动写入。 |
| 35 | 通过 | [账号身份](04-browser.log)先乙后甲，同帖总数 1，仅乙选中。切换并延迟响应时旧选中消失。[851px](35-switch-851.png) |
| 36 | 通过 | [等待画面](34-login-wait-390.png)保留总数并禁用操作。缺项、读取断线时只允许重新核对，成功后恢复。[集成日志](01-integration.log) |
| 37 | 通过 | [跨页收藏](06-actions.log)在 1366、851、390px 上从列表加、详情撤、返回并刷新，1→2→1。另核验翻页批读及乙仍收藏。 |
| 38 | 通过 | [反向点赞](06-actions.log)从详情到列表再开详情 0→1→0，草稿内容和滚动位置保留，收藏保持。 |
| 39 | 通过 | [等待时连点](39-inflight-390.png)仅一次 POST。数据库两用户六个并发请求，最终仅两条点赞，反复取消不出负值。[锁与计数](03-perf.log) |
| 40 | 通过 | [原集成](01-integration.log)与[独立补测](06-actions.log)分别在添加、取消前注入 400，图标和计数维持，允许重试。另给真实库施加计数约束，增删均回滚。 |
| 41 | 通过 | [请求顺序](06-actions.log)包含提交前断开、提交后丢响应及再次断网。未提交可同向重试，已提交读回实际结果，未知时两按钮禁用，[仅可重新核对](41-recheck-390.png)。 |
| 42 | 通过 | [失权和撤帖](04-browser.log)三种宽度登录失效后均转为[登录后操作](42-logged-out-390.png)。390px 下详情打开后实际将第 98 帖设为私有，写请求返回 404，按钮撤下，再读详情返回 404，回列表无旧帖。对账显示零次新增。 |

## 性能与边界

[性能记录与执行计划](03-perf.log)测量本机网关处理器内部的请求总耗时，含真实 gRPC 和数据库调用，不含浏览器和公网。每种规模预热 1 次后各 9 次。1 帖中位数 0.674 ms，100 帖 0.914 ms。两组均由 `pg_stat_statements` 记录 9 条批读 SQL。每个处理器调用一遍 BatchGetReactions，由网关代码核对，未独立埋点统计 RPC。

三轮分别在同帖持有行锁，两个用户各重复添加三次。每轮均观察到 6 个等待写入的会话，普通读先返回，再人为多持锁 80 ms。读耗时依次为 5.147、5.308、4.423 ms，写请求总耗时中位数依次为 109.087、113.113、109.297 ms。每轮计数和实际关系均为两赞一藏。该数字包含排队和人为持锁，无线上提速结论。

[首次 EXPLAIN](02-perf.log)使用统计视图中的归一化语句，额外占位导致参数数目不匹配。改从同一导出仓储读取原语句后重测通过。[首次扩展交互](05-actions.log)按完整辅助名匹配带图标的返回按钮超时，改为与原测试相同的包含式匹配，三种宽度均通过。两次均为辅助程序问题，首次输出保留，候选未修改。

## 复测入口

在后端测试导出目录运行。设置 `COMMUNITY_TEST_DSN` 为独立数据库 community_test 的连接串，并启用 pg_stat_statements。设置 `COMMUNITY_TEST_FE` 为前端测试导出路径、`COMMUNITY_BASE_URL` 为本机 Vite 回环地址、`EVIDENCE` 为本目录绝对路径。下列 overlay 仅添加外部测试文件，无已存在的源文件被覆盖。每次复测另存证据。

```sh
export GIN_MODE=release
go test -count=1 -v ./app/community/... ./app/gateway/interfaces/handler -run 'Community|Reaction'
printf '{"Replace":{"%s/app/gateway/interfaces/handler/zz_external_community_test.go":"%s/supplemental_test.go.txt"}}' "$PWD" "$EVIDENCE" > /private/tmp/ql-g5-community-overlay.json
go test -overlay /private/tmp/ql-g5-community-overlay.json -count=1 -v -timeout 50s ./app/gateway/interfaces/handler -run '^TestExternalCommunityPerf$'
go test -overlay /private/tmp/ql-g5-community-overlay.json -count=1 -v -timeout 90s ./app/gateway/interfaces/handler -run '^TestExternalCommunityBrowser$'
COMMUNITY_EXERCISE=1 go test -overlay /private/tmp/ql-g5-community-overlay.json -count=1 -v -timeout 90s ./app/gateway/interfaces/handler -run '^TestExternalCommunityBrowser$'
```

