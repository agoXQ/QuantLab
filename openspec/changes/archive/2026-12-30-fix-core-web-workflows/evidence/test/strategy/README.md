# 组合与单策略验收记录

2026-12-30 · 第 1 代工作树 · [预先确定的场景 1–15](../plan.md)。补测脚本输出中的 AC01 至 AC15 对应场景序号，规格编号见下表。测试、构建导出记录见 [isolation.json](../../../isolation.json)。

## 最终复测

后端沿用 d6fe46c788 的 testRun 1。ETF 修复后，前端 926455abf8 的 testRun 3 在 127.0.0.1:5296 完整复测以下 15 项。两仓第 1 代工作树的 Test 准入重新核验通过，锁文件不变。各项实测和结论与首轮相同。

- [gateway](gateway-run3.log) 运行 TestPortfolioWorkflow，包含候选请求经过真实网关的浏览器检查，1/1 通过。
- [extra](extra-run3b.log) 的补充浏览器联调及数据库直接断言 1/1 通过。初载请求数 3，总计 32.3 毫秒。搜索公开 C 请求数 2，总计 6.1 毫秒。与首轮计时口径相同。
- [entry](entry-run3.log) 的候选浏览器脚本 7/7 通过。[frontend](frontend-run3.log) 的补充场景 7/7 通过。
- 后端代码与导出目录未变，沿用组合包 [6 组结果](portfolio.log)。

## 首轮

后端 d6fe46c788、前端 9df763bdd7，均使用 testRun 1。后端组合包 [6 组](portfolio.log)及 [TestPortfolioWorkflow](gateway.log) 通过。入口浏览器 [7 组](entry.log)、[补充 7 组](frontend-2.log)及 [浏览器联调](extra-5.log) 通过。组合包中的 PostgreSQL 57014 来自引用锁超时测试，测试按预期核对了超时。此结果仅覆盖场景 1–15。

| # | 规格 | 实测与结论 | 证据 |
| --- | --- | --- | --- |
| 1 | AC-09 | 通过。延迟时显示加载提示。本人 A、两源重叠 B、公开第 101 条 C 可选，B 只显示一次。已归档、他人私有、无有效版本、组合、已选成员不可选。 | gateway、extra、frontend、entry picker |
| 2 | AC-09 | 通过。两个来源均成功且无可选版本时引导先保存单策略或选择公开策略，已填名称不变。 | frontend 01/02、entry picker |
| 3 | AC-09 | 通过。无匹配后清空可恢复其他候选，已选 A 仍保留且不可重复添加。 | frontend 03/04 |
| 4 | AC-09 | 通过。单源 503、后页 503、异常游标和版本告警均显示加载不完整。重试保留搜索词、名称、A v1、37% 权重，即使新列表已返回 v3，仍可继续选 C v2。 | frontend 03/04、entry picker |
| 5 | AC-09 | 通过。访客跳至登录且没有请求候选或写入组合。填写登录表单后按 next 返回创建页。 | entry picker-login |
| 6 | AC-10 | 通过。重选后保存均衡组合，真实回读 A v1、C v2 各 50%，每月调仓、最大回撤 10%。数据库仅一条本人的私有草稿版本，未发布、未请求回测。编辑及复制页均可加 B。 | extra、gateway |
| 7 | AC-10 | 通过。0、1 项和同策略两版本提示成员错误。0+100、49+50、51+50 均保留输入，提示权重错误，未发保存请求。网关直接提交不合规组合均拒绝且无新版本。 | extra、frontend 07、gateway |
| 8 | AC-10 | 通过。临时撤销 C 可见性，保存返回 400 并指出第 2 项应重选。未自动换版，其他配置保留。恢复权限、移除并重新选择 C 后保存成功。 | extra、gateway、entry picker |
| 9 | AC-07 | 通过。空白选股有未应用标记及总览提示。从买入点击回测返回选股，引导手写、引用或应用示例，无版本或任务写入。 | frontend 09/10/12/13、entry empty-rule |
| 10 | AC-07 | 通过。点击应用后缺失提示消失，周期 20 改 30，切换步骤后正文和总览保留，其他 6 项总览不变。草稿提示、恢复与键盘应用正常。 | entry example、draft-decision、frontend 09/10/12/13 |
| 11 | AC-07 | 通过。进入回测配置后取消，无创建、保存、发布或任务请求。再次进入并确认，生成一版周期 30 的公式，唯一任务引用此版本。 | entry example |
| 12 | AC-07 | 通过。清空和仅输入空格都恢复示例入口与总览必填提示，无法进入回测配置。 | frontend 09/10/12/13 |
| 13 | AC-07 | 通过。验证请求包含 MA(CLOSE,)，前端按模拟的无效响应定位选股、保留输入，不保存或回测。 | frontend 09/10/12/13、entry example |
| 14 | AC-08 | 通过。手写、已存版本、恢复中的草稿、公式库引用、选股结果带入均未被替换。等待读取版本和恢复选择时不可应用。选股结果保存的正文与口径一致。 | frontend 14、entry draft-decision、seed-stock_select |
| 15 | AC-08 | 通过。仅带排序时选股为占位符，主动应用后保存示例和原排序正文，口径一致。 | frontend 15、entry seed-ranking_rule |

[真实组合联调](extra-5.log)在 101 条公开策略和 3 条可见本人记录下，首轮获取候选共 3 次请求，mine 起始页和 square 的第 1、2 页游标分别为 0、0、100，总计 39.4 毫秒。搜索“公开C”另发 2 次请求，共 9.4 毫秒。计时为浏览器测试路由捕获第一个请求至收到最后一个网关响应之间的墙钟时间，包含本机 HTTP 和服务耗时，不含前端渲染。单次本机观测无法推断线上性能。

## 环境及重跑方式

Go 1.25.0、Node v26.9.0、Playwright 1.61.0 Chromium、PostgreSQL 16.16。使用临时容器，只映射 127.0.0.1:55492，两个全新的测试库。复测结束后核对 ID 并已关停本组临时容器。导出校验所用锁文件摘要如下。

- go.sum `a4a05f77d4f65d917b8f7bc4c426392f9c6b74a3048982dce7ddd875add72c44`
- package-lock.json `5dd20627e415b9f4afd6d4607321c54995f281bb6ff84400a1e5a67a2f7b831c`

下列命令从各自测试导出目录执行。环境变量 E 指向本证据目录，QL_PORTFOLIO_FE 指向对应的前端测试导出目录，PGPASSWORD 由临时容器提供。重跑组合包前需要空库。前端测试站先使用对应同一份导出和锁定依赖启动。

```sh
export QUANTLAB_BROWSER_URL=http://127.0.0.1:5296  # 首轮用 5293
export GIN_MODE=release
export QL_RESEARCH_TEST_DSN='postgres://postgres@127.0.0.1:55492/ql_research_ac?sslmode=disable'
export QL_STRATEGY_TEST_DSN='postgres://postgres@127.0.0.1:55492/ql_strategy_ac?sslmode=disable'
go test -count=1 -v ./app/portfolio/...
go test -tags integration -count=1 -v ./app/gateway/interfaces/handler -run '^TestPortfolioWorkflow$'
python3 "$E/extend.py"
cd "$QL_PORTFOLIO_FE"
node --test --test-concurrency=1 scripts/strategy-entry.browser.mjs
node "$E/frontend-extra.mjs"
```

[临时测试生成器](extend.py)复用候选集成测试的初始化部分，在 Go overlay 中新增一个测试，未替换候选文件。[浏览器联调脚本](gateway-extra.mjs)将组合、策略和候选请求发往本机真实网关，使用进程内 gRPC、临时 PostgreSQL 模式及合成用户 71。登录、故障注入、示例、单策略保存及回测流程另用路由夹具，见 [前端补测](frontend-extra.mjs) 和候选 scripts/strategy-entry.browser.mjs。未使用真实用户账号、在线行情或真实回测执行器。

## 保留的诊断记录

- [extra-1](extra-1.log) 中两字按钮渲染有间距，精确名称定位超时。[extra-2](extra-2.log)、[extra-3](extra-3.log) 触发下拉动画期间的定位超时。补测改用可见下拉项、匹配按钮的空格并使用键盘选择。
- [extra-4](extra-4.log) 对失权后的读取也要求成功，实际两次读取返回预期的 403。补测明确只在撤销期间、仅对 C 的详情和版本读取校验 403，其他异常仍失败。
- [frontend-1](frontend-1.log) 读取 CodeMirror 的 innerText 把提示文字当成了编辑正文。改为检查占位元素和总览缺失提示，另加两版本重复策略回读场景。

- [extra-run3](extra-run3.log) 在最后选择新成员后立即关闭浏览器页，采集刷新请求耗时的测试代码访问了已释放的响应，导致命令失败。等待该页网络空闲后退出，[复跑](extra-run3b.log) 正常完成并通过库内断言。

以上为验收脚本调整。保留首次输出，未修改导出源码。

