# 首轮五项功能修复 · Coding 记录

## 实现版本与范围

2026-12-30（上海）按已确认的 [TD v2](design.md) 和 [10 项任务](tasks.md) 实现。需求、协议和验收场景沿用本次评审稿。开发验证使用本地隔离账号及临时数据库。未使用报告中的凭据，未发布，未变更生产数据。

| 仓库 | 第 1 代开发基线 | 本地候选提交 | 差异范围 |
| --- | --- | --- | --- |
| QuantLab | `b8af50d192fc98d56ace75e11f5aaf3951988ad0` | `d6fe46c78845f964f252b2305978d3b06daacee7` | 21 个文件，网关、组合测试、公式解析、社区协议及实现 |
| QuantLab-FE | `bef2999a20b5646ee35e5cf50785052e6db23e89` | `9df763bdd741e179789706ef8e3b8dadd821f581` | 37 个文件，五组页面、状态逻辑及测试 |

两仓均在 `codex/fix-core-web-workflows-1` 专属工作树中提交。`candidate --action inspect` 各返回 1 个提交。父提交与绑定基线一致，完整差异与 `git diff --full-index --binary` 逐字相同，已核对文件清单和提交来源。没有合并提交、外部代码复制、新依赖、数据库迁移或本地凭据。社区协议附带 Go 生成文件。原工作区的并行改动未带入候选。

## 任务、AC、测试路径与 Red / Green / Refactor 证据

下表按任务记录首次失败行为、最小修改和整理后的复测结果。命令代号见后文。回归结论仅适用于列出的行为。行情扩展套件另有一项基线失败，见「独立发现」。

| 任务与验收点 | Red · 修改前的行为断言 | Green · 最小实现 | Refactor · 整理与复跑 |
| --- | --- | --- | --- |
| 1.1 · AC-09 | P、S 的 picker 期望两路首游标均为 `0`，实际为空串。浏览器通过真实网关返回 400。 | PortfolioEditor 从 0 分别翻页，检查递增游标、策略及版本警告。失败只重取候选。 | 复用查询键与选择器，筛掉不可选版本并按策略去重。P 复测 mine、square 首次均为 200，广场继续请求 100，能找到第 101 条 C。S 覆盖重合 B、空、筛选、重试保留权重、登录返回。 |
| 1.2 · AC-10 | P 在保存前撤销 C v2 可见性，400 返回通用错误，未指出第 2 个成员。 | 仅给网关 checkMembers 的原拒绝分支增加从 1 开始的序号和重选提示。 | 复用原事务和鉴权。P、B 通过。无效成员、权重、失权均未写版本。均衡组合按 A v1、C v2 各 50% 回读，月度调仓、10% 回撤、私有草稿一致。同号重试只存一版，同号异参冲突，公开组合含私有成员时拒绝发布。 |
| 2.1 · AC-07、AC-08 | S 空选股槽缺少使用按钮，空白回测提前打开配置。研究页 2.3 在草稿决定前出现了 1 个本应隐藏的编辑器。 | useDraft 等待恢复决定。仅空选股槽允许主动套用示例，走既有 onChange。空规则在 launch 返回选股步骤。 | 沿用原校验、草稿和运行流程。S、R 复测恢复、取消、手填、带入、编辑 20→30、清空及无效公式。套用不写版本，确认运行不重复提交。 |
| 3.1 · AC-3.5 | F 中 `CLOSE > MA(CLOSE,)` 仅报英文意外符号。浏览器缺少第 1 行第 18 列，503 被误作公式问题。 | 仅在 MA 第一参数后逗号紧接右括号时提示缺失周期及示例。保留原错误码及 `pos:17`。 | 诊断统一换算 UTF-8 偏移和原文行列，区分服务失败。F、S 核对校验逻辑与选股 HTTP 400，正确公式 200，多行中文、嵌套、前导空白、无位置、超时、503 通过。 |
| 3.2 · AC-3.2、AC-3.5 | S 编辑后旧错误仍有 1 条，A→B→A 能重新操作旧结果，上一请求还占用执行状态。 | 复用请求序号，编辑即清错误并使旧请求失效。保存不改变执行结果，成功前只读。 | 由同一阶段判断选股、勾选、添加及返回恢复。S、R 覆盖条件变更、迟到成功及失败、旧请求不能释放新锁、零结果、保存和重新成功。 |
| 4.1 · AC-4.1、AC-4.3 | L 延迟入口时根区域为空。延迟策略分块时地址已切换，社区「发布内容」仍可见。 | index 保留初始站点文字。路由接受导航后立即展示带目标名称的 Suspense，保留离开确认和错误边界。 | 无全局导航状态。L 冷开、切页、取消离开、分块失败重试与查询和锚点保留通过。重试未重放 POST。 |
| 4.2 · AC-4.2、AC-4.3 | L 返回曾为空的列表过早出现「暂无匹配的策略」。旧行刷新无提示，自选报价等待无标识，成交额榜未返回就显示无交易日。 | 提取 queryDisplay、LoadState，区分等待、刷新、上次结果、失败和空。保留各自查询键和日期，区分分时加载失败与确无交易日。 | L、U 复测空缓存、刷新失败重试、广场先返回、换号、移动端原条件重试通过。M 暴露空自选日期丢失，修正后账户快照日期、各行情区的加载及切换用例通过。M 总结果另列。 |
| 5.1 · AC-5.2、AC-5.3 | C 的 TestReactionAtomicPostgres 注入计数更新失败，预期 `[0 0 1 0 0]`，实际 `[0 0 1 0 1]`，多留一条收藏关系。 | 四种操作共用 SetReaction。事务内锁帖并复查公开状态，按实际关系增删更新计数，异常回滚。 | PostgreSQL 和内存实现语义对齐。C 复测回滚、双用户并发、重复操作、撤帖和计数非负，核对关系实数、评论及贡献统计。 |
| 5.2 · AC-5.1、AC-5.3 | C 的 TestCommunityReactionsHTTP 对 `GET /api/v1/community/reactions?ids=1` 期望 200，实际 404。 | 追加 BatchGetReactions，身份来自登录上下文。一次 SQL 返回当前用户关系与计数，不为读取加行锁。 | 共用 ID 校验，隐藏帖仅给不可用标识。C 覆盖 1 和 100 帖、重复、越界、匿名、撤帖、false 与 0。并发读只看到已提交快照。 |
| 5.3 · AC-5.1、AC-5.2、AC-5.3 | C 的 TestCommunityReactionsBrowser 从列表收藏后，详情再点预期 DELETE，实际 POST。补查空列表时多发 1 次空 ID 请求。 | 列表和详情共用按钮及按页查询，过滤空批次。按用户和帖子防重，提交后核对，状态未知禁止写，换号取消原请求。 | C 经浏览器、登录网关、gRPC 和隔离库验证收藏 1→2→1、点赞 0→1→0。覆盖键盘、连点、草稿、滚动、丢请求及响应、重查失败、换号与撤帖。 |

## 复现入口与实际结果

开发机为 darwin/arm64，Go 1.25.0、Node 26.9.0、Vite 7.3.5。前端用锁文件离线安装，浏览器为 Playwright Chromium。下列命令在对应绑定仓库执行。开发站使用 `QUANTLAB_BROWSER_URL=http://127.0.0.1:5193`，生产构建预览用本地 5194 端口。PostgreSQL 在临时容器内，凭据未写入文档。

### 后端及联调

- **P · 组合**　`go test -tags integration -count=1 -v ./app/gateway/interfaces/handler -run '^TestPortfolioWorkflow$'`。`QL_RESEARCH_TEST_DSN` 指向本机隔离库，`QL_PORTFOLIO_FE` 指向前端工作树。`scripts/portfolio-gateway.browser.mjs` 将候选请求交给真实 Gin 处理器。测试注入用户 71，进程内 gRPC 连接策略及组合服务。临时 schema 有 102 条策略。成员失权、保存、冲突、回读及发布拒绝由 Go 直接调用同一网关验证。未操作站点。
- **B · 组合回归**　配置隔离的 `QL_RESEARCH_TEST_DSN` 与 `QL_STRATEGY_TEST_DSN` 后执行 `go test -count=1 ./app/portfolio/...` 通过，包括历史版本、跨所有者编辑、冲突及引用保护。
- **F · 公式**　先跑 `go test -count=1 ./app/formula/tests -run TestMissingMAPeriod`，再跑 `go test -count=1 ./app/formula/tests ./app/formula/interfaces/http ./app/formula/internal/logic ./app/formula/application/formula`。校验走真实 ValidateLogic，选股走 HTTP 处理器和内存行情样本。有关测试包均通过。
- **C · 社区**　设置 `COMMUNITY_TEST_DSN` 为独立的 community_test 库，`COMMUNITY_TEST_FE` 为前端工作树，`COMMUNITY_BASE_URL` 为开发站。真实 JWT、网关、gRPC、PostgreSQL 和浏览器使用合成用户。两仓提交后合跑 `go test -tags integration -count=1 -v ./app/community/... ./app/gateway/interfaces/handler -run 'Community|Reaction|^TestPortfolioWorkflow$'`，社区 11 组和组合 1 组通过。另用 `go test -overlay` 临时新增 TestCoreAuthorSet 核对库中公开作者和有效评论用户的并集，添加互动前、添加后、撤销后三次均为 `{8,9}`。此附加核查未替换仓库测试，未引入并行需求的统计接口。
- 网关处理器、社区与公式相关包常规回归通过。`go vet -tags integration ./app/gateway/interfaces/handler ./app/portfolio/... ./app/community/... ./app/formula/infrastructure/parser ./app/formula/tests` 通过。全量网关集成首次因缺少监控端点中止，单独执行 `OPS_FE=<前端工作树> sh app/ops/isolated.sh` 首轮监控压力测试超时，重跑 TestLive、TestOpsBrowser 通过。环境问题均未计入 Red。

### 前端

- **S · 创建和选股**　`node --test --test-concurrency=1 scripts/{strategy-entry,screen-feedback,screen-date,screen-return}.browser.mjs` 在提交后通过 29/29。除 P 和 C 明确所列联调外，浏览器使用路由夹具验证页面行为。
- **R · 既有流程**　在 `scripts/` 下执行 `node research.browser.mjs 2.1 2.2 2.3 2.4 3.1 3.6 3.7 conflict`、`node research.browser.mjs 1.2 1.3 1.4 1.5 1.6 3.7 mobile inflight`、`node research-acceptance.browser.mjs poolLimit emptyRun foreign zeroAndDate slowStorage`、`node workbench.browser.mjs new-strategy mobile-library formula-create modal-run missing-selection 1.2 1.3 1.4`、`node studio.browser.mjs` 和 `node http-local.browser.mjs 2.3` 均通过。`TEST_URL=http://127.0.0.1:5193 node unified.browser.mjs` 五种宽度通过，热更新中断后完整重跑。既有 Ant Design 警告仍可见。
- **L · 加载**　以 `VITE_FORWARD_ENABLED=true` 构建并预览，`QUANTLAB_BROWSER_URL=http://127.0.0.1:5194 node scripts/loading.browser.mjs` 通过 13/13。`SHOTS` 可指定证据目录。按请求开始、观察等待内容、放行、核对最终页面的顺序验证。留存[入口未执行](evidence/welcome.png)、[目标分块等待](evidence/navigation.png)、[上次为空](evidence/empty-return.png)、[已有数据刷新](evidence/refresh.png)四张画面。
- **U · 单测与构建**　`npm run lint`、`node_modules/.bin/tsc --noEmit -p tsconfig.json` 通过。`VITE_FORWARD_ENABLED=true npm run build` 含 4 项 dist 浏览器检查，均通过。首次在 dist 缺失时运行网页校验得到 404，完成构建后 `node --test scripts/*.test.mjs` 通过 105/105，包含展示判断和选股状态测试。构建缓存未纳入提交。

## 独立发现和交接

**M · 行情扩展回归为 49/50，有 1 项失败。** `node --test --test-concurrency=1 scripts/{market-overview-date,fund-rankings,stock-sidebar,quote-workspace}.browser.mjs` 首次 48/50。已修复本轮导致的空自选日期缺失，复跑该项通过。余下 `stock-sidebar.browser.mjs:365` 在 1366×768 的四副图中失败。在基线 `bef2999` 和候选均可复现。滚到底后光标经过历史数据不足的 K 线，ChartWorkspace 动态插入约 25px 提示行，页脚越出可视区约 20px。该用例检查图表高度，独立于 AC-4.2 的交易日与加载反馈。保留原断言，未修改图表布局。建议另行跟踪，正式测试仍应报告此项。

本记录只覆盖 Coding。下一阶段按 [测试计划](design.md#测试计划) 从同一提交分别导出测试和构建目录，逐项核对 42 个场景，补齐时延分段、锁等待和终端验收记录。未经产品验收及生产授权，未推送、合并、部署或修补历史计数。

## 任务 4.2 复修

2026-12-30 · 前端补充提交 `926455abf8874c4606466f4b774c7cb6608ce57d`，取代上表初次送测的前端候选。后端仍为原提交。复修范围沿用 AC-4.2。

- **Red**　正式验收第 28 项在 [ETF 雷达](evidence/test/dashboard-2.log) 观察到加载和无日期同时出现。在绑定工作树补入 `scripts/loading.browser.mjs etf-date`，对旧生产包运行，等待时的空日期标识期望 0 个，实际 1 个，见[失败断言](evidence/test/etf-red.log)。
- **Green**　MarketCenter 的 ETF 页头位于列表加载组件外侧。已有日期可继续展示，空日期结论只在查询成功且空闲时展示。没有新增状态或改变查询、筛选、缓存键。
- **回归**　类型、ESLint、构建通过。修复包预览端口 5295，`node scripts/loading.browser.mjs` 14/14，`node dashboard-3.mjs` 7/7。等待及 503 时没有空日期，原条件重试成功且确无日期后显示空状态。[复测记录](evidence/test/etf-green.log)保留六个行情分区和首页结果。
