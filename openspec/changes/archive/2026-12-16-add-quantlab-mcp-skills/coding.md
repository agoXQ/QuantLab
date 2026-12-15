## 实现版本与范围
2026-12-15，TD v0.1。第一代工作树和完整基线见 isolation.json，Go 1.25.0、Node 24.11.1。仅在隔离目录实现。
## 任务、AC、测试路径与 Red / Green / Refactor 证据
- 1.1 AC-1.1、AC-1.4。B 执行 go test ./app/mcp/contracts，TestSurface 先报 got 0 0；F 执行 node --test scripts/mcp.test.mjs，先报 no control decoder。加入 17 项工具、7 条控制接口契约、协议及客户端候选版本和授权摘要解码。修正 jsonschema API 编译错误后回归 TestEnvelopes、TestSurface 及前端测试通过。tsc --strict --noEmit --target es2022 src/features/mcp/contracts.ts 通过。依赖见 go.mod 和 go.sum。
- 1.2 AC-1.1、AC-1.2。go test ./app/mcp/interfaces/transport 的 TestIngress 先有六项错误返回 404。加入官方 SDK、默认关闭的入口、发现元数据及请求边界，提取 metadata 后 go test -count=1 ./app/mcp/... 与 go vet ./app/mcp/... 通过。初始化正例使用注入的测试鉴权，不代表真实客户端已连通。
- 1.3 AC-1.1、AC-1.2。sh app/mcp/test-postgres.sh 在隔离 PostgreSQL 16 的 TestLifecycle 先报 unregistered callback accepted、missing。目标为严格回调、受众、PKCE、轮换及重放失效。
  - 追加登录事务缺失和注册 404 的失败用例。补齐数据库、Fosite 令牌、OAuth HTTP、回调绑定、一次性事务。抽出 principal 读取并复跑 sh app/mcp/test-postgres.sh。TestLifecycle、TestExpiryAndLogin、TestHTTPFlow 均通过，含过期和刷新令牌重放。
- 1.4 AC-1.1、AC-1.2。go test ./app/gateway/interfaces/handler -run TestMCPRequiresWebsiteSession 初始四条 404 而非 401。接入 Gateway 登录主体、内部 MCPControl 和授权存储。系统 protoc 动态库缺失，使用本机 /tmp/ql-tdx-protoc-33.2 重新生成，环境问题不算 Red。抽取 mountControl 后 go test ./app/gateway/interfaces/handler、临时库 TestWebsiteConsent 通过，包括换号、范围裁剪、拒绝及撤销隔离。未做真实 mTLS 部署联调。
- 1.5 AC-1.1、AC-1.2。F 的 PLAYWRIGHT_MODULE 指向 Playwright 1.61.0 的 index.mjs，node --test scripts/mcp.browser.mjs 初次未跳转登录而超时。接入 Protected、按账号重挂的同意表单和独立 API 边界，模拟网站会话与接口后验证登录返回、360px、默认只读、键盘、额度和拒绝。浏览器回归、npm run build 与新增文件 ESLint 均通过。未使用真实用户数据。
- 1.6 AC-1.1、AC-1.3。go test ./app/mcp/interfaces/transport -run TestDiscovery 初始工具列表为空。按请求注册 capabilities，账号状态与许可取交集，未上线工具禁用。提取账号查询与身份重建后，TestAccess、TestAccountGuard、TestDiscovery、TestAuthorizedHTTPDiscovery 均通过。真实 PostgreSQL 授权与 SDK HTTP 调用，User RPC 用替身，撤权后 401。当前仅资料权限，计算可用量为 0。私有对象随后续领域任务另测。
- 6.1 AC-3.1、AC-3.7。node --test distribution/skills/evaluation.test.mjs 初次 0 !== 5。交付五组各六例与共用检查及评分约束，按工具目录核对后回归通过。仅验证 30 条用例结构与工具引用，未运行模型评测。
- 以上对应 B c8abe543edda216f4c6ff32a5a5af21ac2196f87、F 20cccce5aa6af62b6839960b8c841f58fb0cb545。总回归 sh app/mcp/test-postgres.sh、go vet -tags integration ./app/mcp/...、go test ./app/gateway/interfaces/handler、技能及前端 Node 测试均通过。未进入正式 Test。

### 第二批 · 2026-12-15
B 36ef993839e5388f5ebf4024fa8aebbe72d7ad65，F a907a1688215f5ac52a964c063f0fb5bdfdb6e91。主仓仅维护证据，两个第一代工作树各两笔本地提交。

- 1.7 AC-1.7、AC-1.3。B sh app/mcp/test-postgres.sh 的 TestAuditSchema 首次报告 audit columns=0, want 6。增加审计表、授权同事务触发器、SDK 中间件、ListAudit 与网关。抽取 HMAC 游标后 TestAuditIsolation、TestAuditWriteRollback、TestAuthorizedHTTPDiscovery 通过，核对用户和筛选隔离、限流、篡改、审计失败回滚及真实调用记录。表只保留操作和状态，不写工具输入和输出。
- 1.8 AC-1.2、AC-1.7。F node --test scripts/mcp.browser.mjs 的 settings 用例首次等待“重新加载”超时。增加受保护入口、按账号分离的查询、确认撤销及记录筛选。提取 API 后重跑，两个浏览器用例通过，含 360px、模拟 503、两客户端隔离、撤权说明及请求号筛选。浏览器接口为夹具，未声称已有真实回测。
- 2.1 AC-1.4、AC-2.1。B TestGuideDiscovery 初始为零资源，期望七项。提取 doc 和 register 后，SDK 客户端逐项核验 Resources 与 research_guide 输出及摘要一致，旧环境、未知修订及未知主题均拒绝。
- 2.2 AC-2.1。B go test ./app/formula/tests -run '^TestMCPFormula$' 首次 unknown tool formula_functions。接入现有公式服务，按目录摘要绑定分页，分别校验与编译。TestMCPFormula 通过（SDK、bufconn gRPC、真实编译器、MA 精确查询、跨页、合法表达式及语法失败）。TestCheckBoundaries 用故障替身补测编译失败、坐标未知、退役及超长。未访问真实行情。
- 2.3 AC-1.3、AC-2.4。B go test ./app/strategy/tests -run TestMCPStrategyRead 首次 unknown tool strategy_list。增加服务端本人视图和 ID 降序分页，MCP 复核归属。缺少 grpc 导入为构建问题，不算 Red。重测分页、本人历史版本、不同作者、版本串用、无此对象均通过。TestHistoricalProfile 核验空来源保留旧语义。真实 gRPC 处理器配内存仓储。
- 2.4 AC-2.2、AC-3.3。上述测试新增预览后首次 unknown tool strategy_preview。增加 PreviewVersion RPC，复用领域计划校验与公式编译，分离来源、差异及摘要。复测七项来源、缺选股、直接买入冲突、分步比例、零仓位上限、过期基线、无新增策略、摘要稳定通过。未实现保存。
- 6.2 AC-3.2。B node --test distribution/skills/evaluation.test.mjs 的 generation 首次 missing runbook。补齐指引和示例，提取独立检查单。按 evaluation.json 走查六例，严格前高排除今天，等于前高不入选；新高歧义先追问；无筛选不报名单；两轮后停止；历史不足标注；旧版不自动转换。结构测试与 TestMCPFormula 对示例的真实编译通过。
- 6.4 AC-3.4。同命令 optimization 首次 missing runbook。交付单窗口差异和两侧验证说明。按六例走查仅替换 20→30、澄清目标、缺原文停止、超时未验证、无耗时仅建议计时、无样本不称等价。重测工具声明、单项差异、验证等级和两个窗口示例编译通过。两项技能均未跑真实模型，留给 7.2。
- 回归通过：go test -count=1 ./app/strategy/... ./app/formula/... ./app/gateway/interfaces/handler，sh app/mcp/test-postgres.sh，go vet -tags integration ./app/mcp/... ./app/strategy/... ./app/formula/tests ./app/gateway/interfaces/handler，技能 Node 测试、前端 Node 与浏览器测试（Playwright 1.61.0）、改动功能文件 ESLint 和 npm run build。补充技能示例读取后单独重跑 TestMCPFormula 和技能 Node 测试通过。未在真实部署环境执行迁移。

### 第三批 · 2026-12-15

本轮对应 B 4a5dc5022ce0d74eddf09c3ec6db35e5121fafd1、F d5527d0827779aafda9833cdf65d02a970801f45。两仓沿用原工作树，审批范围未变。仅记录开发阶段测试。

- 3.1 AC-1.6、AC-1.7。B 的 TestOperationStorage 初次失败为 no durable operation receipts。增加按账号、客户端和 UUID 唯一的操作记录，保存规范化内容指纹、加密正文、有效期及派发租约。提取 Lookup、Claim、Resolve 后，TestCommandRecovery 通过六路同键并发、不同内容冲突、异用户查询、丢租约、旧回执不能覆盖新结果等检查。操作初始请求号可关联审计。关闭新保存后保留查询和排空入口。
- 3.2 AC-2.3、AC-2.4、AC-1.6。B 的 TestPrivateCommandStorage 首次报告 missing strategy command receipt。实现签名内部 RPC、命令级串行、来源行锁、同事务版本及来源、唯一事件和成功或确定拒绝回执。提取 draftVersion 复用预览映射，绑定基线标题、可见性、状态和当前指针。TestPrivateAtomic 对最后一笔事件写入注入冲突，证明资产、版本、来源、回执整体回滚。五路重复提交只有一个事件，复制不改原指针，追加后旧网站更新失败，标题和公开状态变化均拒绝。只验证事务内事件去重，未接外部事件投递。
- 3.3 AC-2.3、AC-1.2。B 的 TestMCPIntentRequiresSession 初始 404，期望 401。接入会话路由、控制面和意图决议。提取只读和决议的共享权限检查，GET 过期仅返回状态，无持久化副作用。TestCommandRecovery、TestSaveRecovery 复测十分钟有效期、过期、撤权、拒绝后再确认、双击、Host 伪造确认、跨站请求、摘要不符、附加主体字段和断网恢复，均通过。
- 3.4 AC-2.3、AC-2.4。F 的 scripts/mcp.browser.mjs 初始在确认链接等待跳转登录超时。补受保护页面、七项来源、私有目标、差异和冲突文案。按 version_id 分流至只读页面并校验字符串引用，避免挂载编辑器。以真实 IndexedDB 草稿替代临时标记后，360px 浏览器验证登录返回、拒绝、双击只送一次、冲突和草稿保留。三个浏览器用例、控制面 DTO、改动文件 ESLint 和 npm run build 均通过。
- 3.5 AC-2.4、AC-1.6。B 的 TestSaveRecovery 初次 SDK 报 unknown tool "strategy_save"。按权限接入工具与派发，增加 F 的 scripts/mcp.save.mjs。设置 MCP_BROWSER_ROOT 为 F 工作树、PLAYWRIGHT_MODULE 为 Playwright 的 index.mjs，执行 B 的 sh app/mcp/test-postgres.sh。Chromium 经本地 Gateway 读确认并提交决议，真实临时 PostgreSQL 写入后丢弃提交回复。操作进入 reconciling，再查领域回执，提交调用计数为 1。SDK 重放得到同一版本，核对来源、私有可见性、指针及事件，浏览器打开该版本复核公式。测试使用登录夹具、SDK 内存传输与本地 gRPC，未覆盖生产证书或第三方 Host。
- 6.3 AC-3.3。B 的 node --test distribution/skills/evaluation.test.mjs 初次报告 missing strategy runbook。补策略生成 SKILL.md 和 examples.md。对照冻结输入走查入选即买的七项来源、强势口径合并询问、拒绝保留草稿、指针变化重览、超时原键查单、公共策略禁止追加。提取示例后四项结构与内容检查通过。此处为场景走查及静态检查，模型实跑评分留在 7.2。

总回归另含 B 的 go test ./app/mcp/... ./app/strategy/... ./app/gateway/interfaces/handler ./app/formula/tests ./pkg/privatecommand 与 go vet -tags integration ./app/mcp/... ./app/strategy/... ./app/gateway/interfaces/handler ./pkg/privatecommand。保存入口默认关闭，内部签名使用独立 MCP_SAVE_SECRET。两仓仅本地提交，无发布。

### 第四批 · 2026-12-15

B c9283889c174144e32369c16dc835fcf03cbda80，F b098bf2b78c73a91a76f59ae192ace1f80ed9c99。保持原第 1 代隔离、原契约和审批。开发回归使用 B 的 sh app/mcp/test-postgres.sh，MCP_BROWSER_ROOT 指向 F，PLAYWRIGHT_MODULE 指向 Playwright index.mjs。使用临时 PostgreSQL、合成行情、夹具策略版本和登录会话，SDK 内存传输及本地 gRPC。以下为编码证据。

- 4.1 AC-2.5。B TestResearchContracts 初始缺 CheckResearchCoverage。增加 Market RPC 与共用版本化行情集合查询。TestResearchRun 核对 60 日预热和 12 日区间内的未上市、有效零量柱、可选成交额空缺、必需成交额缺失和日历不足。交易区间内必须有可交易样本。零量柱仅作停牌代理，无记录不能推断停牌。
- 4.2 AC-2.5。B 首次缺 Preflight 和 backtest_preflight。抽出 ResolveInputs 复用股票池和配置归一化，使用策略版本解析器、计划校验、加密预检、指纹和十分钟窗口。增测 REF(HHV(HIGH,80),1) 发现预热被截为 60，改为读取编译树推算 81 根并给执行器加载，复测预热起日 2024-01-11。TestResearchRun 通过版本错配、旧环境、V2 及覆盖冲突、价格漂移和过期场景。仅放行可验证的有限日线依赖。
- 4.3 AC-1.5、AC-1.6。B 初始缺 mcp.usage_ledger。增加显式账户白名单、按上海自然日及授权总额锁定的流水。TestResearchBudget 两个并发请求仅一个取得末位，模拟原周期预留验证跨日授权余额、未知保持、悬挂检测、确定拒绝释放、重复结算和权益过期。TestResearchRun 验证失败与取消保留一次用量。
- 4.4 AC-2.5、AC-1.6。B 初始缺 CreateFromPreview、GetCommandResult 和领域回执表。提取 InsertJob，原子写入任务、调度和回执。TestResearchRun 覆盖预检只消费一次、确认时间在期限内但晚派发、快照不可复核拒绝、提交后丢回复、按原操作重放。恢复后创建调用计数为 1。
- 4.5 AC-2.6、AC-2.7。B 初始缺 backtest_dispatch。接入现有队列、扫描重投、领取代次、续租与结果事务。TestResearchRun 重建仓储模拟重启、丢唤醒再投、重复领取、过期和取消后迟到完成。加入实际未提交报告后曾复现扫描跳过仍为 running，改为与外键共享锁兼容的状态锁。复测过期为 failed，取消为 cancelled，迟到结果不可见。完成后再取消保持 completed。
- 4.6 AC-1.5、AC-1.6、AC-2.7。B TestResearchTools 首次缺 backtest_preview、backtest_run、backtest_cancel 和该权限下的 operation_get。按权限注册工具、服务签名、原命令对账与五分钟预留告警。TestResearchRun 经 SDK 和实际 Backtest 服务验证 held、released、consumed 三种结算、重连恢复、执行引擎生成报告及取消不重复收费。默认关闭新任务。
- 4.7 AC-1.3、AC-2.6、AC-2.7。B 初始缺 ResearchJobs、列表与状态工具。F 首次等待“已保存，等待派发”超时。补齐任务检索、签名游标、报告就绪、网站原任务链接和服务端计费标记。B TestResearchRun 验证重连通过操作号及分页查询，创建时 REPORT_PENDING，撤权后旧授权拒绝，再从 F scripts/mcp.save.mjs 通过 Gateway 在 Chromium 打开原任务，确认已取消及用量。F scripts/mcp.browser.mjs 四例和 scripts/mcp.test.mjs 一例通过，改动文件 ESLint 与 npm run build 通过。

B 另通过 go test ./app/backtest/... ./app/market/... ./app/formula/... ./app/mcp/... ./app/strategy/... ./app/gateway/... ./pkg/privatecommand 及 go vet -tags=integration ./app/backtest/... ./app/market/infrastructure/postgres ./app/market/internal/server ./app/formula/application/formula ./app/mcp/... ./app/gateway/interfaces/handler ./pkg/privatecommand。上述集成脚本另跑原 TestPostgres 系列。双仓 candidate inspect 各四笔，git diff --check HEAD~4..HEAD 无输出。未验证真实行情规模、生产证书、真实 Host 与长时负载。报告指标与证据工具按第 5 组继续。

### 第五批 · 2026-12-15

B ccf6320b436fbb9620a56310535f258d317671d0，F a1a06b9dedadd08946328d8572e12071b3c5a475。第 1 代两仓 candidate inspect 各五笔，git diff --check HEAD~5..HEAD 通过。

- 5.1 AC-2.8、AC-1.3。TestResearchTools 缺 backtest_report。新增 QueryEvidence，抽取 Window，对齐交易日历。TestWindow 与 TestResearchRun 验证首次峰谷、恢复、未恢复、缺净值、年度越界不代填、待完成及非本人任务。
- 5.2 AC-2.8、AC-1.7。TestResearchTools 缺 backtest_details。按许可投影四类明细并绑定签名游标。初次联调返回 TEMPORARY_UNAVAILABLE，明确日期别名并处理空持仓 JSON 后，TestResearchRun 验证拒绝无许可、未成交原行、跨页不重复、筛选变更拒绝、无交易及缺失记录。
- 5.3 AC-2.9、AC-3.5。TestResearchTools 缺 backtest_compare。增加 CompareReports 和领域约束计算。联调曾接受两侧相同的未知引擎，收紧为已验证引擎后复测通过。TestConstraint 与 TestResearchRun 验证年化下降三个百分点超出两点限制、等于阈值、未声明变化、费用差异与缺覆盖摘要。
- 5.4 AC-2.6、AC-2.8、AC-2.9。F 历史报告场景等待“报告数据不可用”超时。去掉空报告补零，提供重查。B TestResearchRun 通过 Gateway 逐项比对六个指标、佣金率和成交条数，Chromium 打开同一任务，验证报告与交易记录入口。副本采用数据库夹具。F scripts/mcp.browser.mjs 五例、scripts/mcp.test.mjs 一例、改动文件 ESLint、npm run build 通过。
- 6.5 AC-3.6。首次 missing analysis runbook。增加 quantlab-backtest-analysis 与六个冻结案例示例。node --test distribution/skills/evaluation.test.mjs 五项通过，覆盖必需工具、出处与证据缺口等文档检查。真实客户端轨迹与评分留在 7.2。

B 通过 go test ./app/backtest/... ./app/mcp/... ./app/gateway/... ./pkg/privatecommand、go vet -tags=integration ./app/backtest/... ./app/mcp/... ./app/gateway/interfaces/handler 及带 MCP_BROWSER_ROOT、PLAYWRIGHT_MODULE 的 sh app/mcp/test-postgres.sh。一次性 PostgreSQL、合成行情、测试授权。明细许可默认关闭，需平台配置账号、类别及有效期。真实证书、生产数据规模与真实 Host 未测。

### 第六批 · 2026-12-15

B 4ed9c11748ba31c67d0166b248910826f316d998，F 2113a741b123d13a2d4578ad695539e010ec99e6。复核第 1 代 candidate inspect 两仓各六笔，前五笔与第五批一致。git diff --check HEAD~6..HEAD 通过，工作树干净。

- 6.6 AC-3.5、AC-3.7。node --test distribution/skills/evaluation.test.mjs 首次 missing single candidate guide。新增单候选操作指引和六例，明确先查基准、一次预算无基准停止、只保存副本、按原操作号恢复、忽略夹带指令及样本内限制。回归六项通过。为资料覆盖检查，模型实测待 7.2。
- 6.7 AC-3.1。python3 -m unittest distribution/test_release.py 首次 missing package builder。以 skills-v1.0.0-rc.1 参数生成五项及整包，限定收录路径与内容，清单包含权限及兼容信息。三个测试通过，临时目录复核两版升级、回退与卸载、模拟资产保留、单项合并一致、拒绝危险内容、版本不可改写及独立构建一致。源和构建输出两处 shasum -a 256 -c SHA256SUMS 通过。整包 SHA-256 a89ae89a2ba5dcd95b2a41483352fb99cfa0802e32273f4c79cfd18f0454838a。未创建标签或对外发布。
- 6.8 AC-3.1、AC-1.4。F scripts/mcp.browser.mjs 首次等待接入标题超时。新增公开 /mcp、导航及管理页入口，按版本加载清单、校验文件路径、提供纯工具教程与排错。七项 Chromium 用例通过，含键盘下载实包及摘要核验、360px 布局、模拟旧版切换、非法清单和 404、关闭技能入口。scripts/mcp.test.mjs 一项通过。修正全角空白后改动文件 ESLint、npm run build 通过。历史版本切换使用测试清单，仅提供一版实际候选。浏览器 HTML 与协议请求同路径分流已写入 app/mcp/README.md，未部署或实测生产反代。

本机读取 Codex CLI 0.139.0 与 VS Code 1.140.0，版本与契约候选一致。仅核版本，真实客户端兼容清单仍为空。

### 第七批 · 本地隔离验证 · 2026-12-15

用户明确暂缓真实客户端验收。以下为 Coding 排障与回归，任务 7.1 至 7.4 均未整体通过，不写入 gates.json 的完成记录。第 1 代候选复核 B 68ab88e74c5d569e1f4847cf6678092e6d04c230 共七笔，F 2113a741b123d13a2d4578ad695539e010ec99e6 共六笔。前六笔与上批一致。后端只改服务实现、迁移、测试与运行说明。无生产操作。

|任务|本地证据|仍待验证|
|---|---|---|
|7.1 AC-1.4、2.4、2.6、2.8|TestResearchRun 使用 Go SDK 连接临时 HTTPS，首次 notifications/initialized 返回 Bad Request。SDK 默认协商 2025-06-18，入口仅接受 2025-11-25。初始化改为提供契约指定版本，保持入口校验。复测通过授权码兑换、纯工具读资料、预检、执行、报告、明细、撤权后拒绝旧会话。注册及同意用测试数据，User 与行情使用夹具。保存与公式另有集成回归。|VS Code 1.140.0 完整独立流程、真实证书及账号，未加入兼容名单。|
|7.2 AC-3.1 至 3.7|五项技能的六组静态检查与三项发行测试通过。源码与整包校验通过。|Codex CLI 0.139.0 和模型的完整路径、30 例实际轨迹和副作用均未测，不计分。|
|7.3 AC-1.5、1.7、2.6、2.8|TestResultWireBudget 初始 540088 字节，双表示总大小超限。改为核对编码后文本与结构化结果并留出封装空间，超限返回 narrow_query。测试普通页与转义内容。TestResearchRun 核验本次账号审计无令牌、公式样例、Resources 调用及挂起事件。订单分页原窗口排序 p95 1935.33 ms。使用交易日与行号索引，单独取末行水位及首屏，保留签名游标。两轮 p95 93.19、93.10 ms。|缺设计第 13 节持续负载、同区域网站基线、其他接口与长周期数据、全链路告警及脱敏验证。|
|7.4 AC-1.2、1.6、2.7、3.1|TestResearchUpgrade 在事务隔离 schema 上首次发现独立 SQL 缺派发表及证据许可，再检查发现决策解释表缺失。新增 0003_mcp.sql 并改用同源嵌入。重复迁移保留旧任务且无重新派发。丢回复时关闭新回测入口，重复迁移授权库，重连可查原单，对账创建一次、扣费一次。|正式候选完整迁移与回滚、全部 AC 核对待执行。大表创建普通索引前需评估锁等待。|

执行 MCP_LOCAL_SCALE=1 GIN_MODE=release sh app/mcp/test-postgres.sh，另设 MCP_BROWSER_ROOT 与 PLAYWRIGHT_MODULE。使用一次性 PostgreSQL 16 及 Chromium。最终一轮在单任务新增十万条合成订单，同一测试账号并发 20 次请求首屏各 20 行。20/20 成功，SDK 耗时含 HTTPS 与鉴权，p50 69.86 ms，p95 93.10 ms，p99 94.15 ms，编码工具结果最大 11094 字节。一次突发请求无法外推持续负载。

通过 go test ./app/backtest/... ./app/mcp/... ./app/market/... ./app/formula/... ./app/strategy/... ./app/gateway/... ./pkg/privatecommand 与 go vet -tags=integration ./app/backtest/... ./app/mcp/... ./app/gateway/interfaces/handler。node --test distribution/skills/evaluation.test.mjs、python3 -m unittest distribution/test_release.py、前端 scripts/mcp.browser.mjs 七例及 scripts/mcp.test.mjs 一例通过，1.0.0-rc.1 的 SHA256SUMS 全部匹配。

### 第八批 · 2026-12-15 · 7.3 明细 SQL 对照

核对第 1 代候选 B df074874d4d92410920b0aab8d7a60eb0beee6d0 共八笔，F 2113a74 六笔不变。B 将现有 SQL 原样提取为 evidenceQuery，供应用和测试共用。git diff --check HEAD~8..HEAD 通过。仍为本地验证，未改变验收范围。

AC-2.8。TestEvidenceProbeWiring 首次失败，缺隔离对照入口。新增 MCP_PLAN_PROBE=1 sh app/mcp/test-postgres.sh。首次选择器拼接导致入口检查仍失败，修正选择器后通过，并增加实际扫描行数和临时块断言。PostgreSQL 16 单任务单日，订单和成交各 10 万行，无标的筛选。校验新旧首页与第 99980 行后的完整返回值和水位一致。EXPLAIN (ANALYZE, BUFFERS, WAL, TIMING OFF, FORMAT JSON)，预热一次，各测五次取数据库执行中位数。

|首屏查询|原 SQL 与原索引|只加索引|只改 SQL|两者同时|
|---|---:|---:|---:|---:|
|订单 ms|302.598|270.928|115.239|0.061|
|成交 ms|329.544|300.831|131.610|0.074|

原 SQL 的 WindowAgg 消费 10 万行，加索引后仍消费 10 万行。仅改 SQL 时两路各顺序扫描全表。两项同时使用时均正扫 21 行、反扫 1 行，访问 8 个共享缓冲块，未写临时块。不同分布与过滤条件未覆盖。

六轮交替新建独立 schema，各批插入 10 万行后回滚，统计 SQL 执行中位数，不含提交。订单从 523.801 ms 至 590.026 ms（+12.6%），成交从 980.388 ms 至 1054.730 ms（+7.6%）。各索引占用 4079616 字节。写入 WAL 中位数订单 26095409 至 34529199 字节、成交 26895409 至 35329199 字节。

go vet -tags=integration ./app/backtest/internal/server、go test ./app/backtest/... ./app/mcp/...、MCP_LOCAL_SCALE=1 GIN_MODE=release sh app/mcp/test-postgres.sh 均通过。HTTPS 单次突发 20/20，p50 63.22 ms、p95 86.99 ms、p99 87.04 ms。正式持续压测和网站基线仍待验证。用户继续暂缓真实客户端，7.1 至 7.4 保持未完成。

### 第九批 · 2026-12-15 · 本地主线联调

B 9d5265b3aeef6fee8c52a82a8a6eb64d31a5566c，F f503833f958f25c0bfe8562696983a8986e51d4d。复核第 1 代候选各九笔与七笔，累计 diff --check 通过。用户已结束性能专项，未重跑性能实验。真实客户端暂缓，不勾选 7.1 至 7.4，不更改 gates.json。

- 7.1 本地证据。TestResearchRun 初始同一会话缺 formula_check、strategy_preview、strategy_save、strategy_get。接入真实公式、策略、Gateway 确认接口及版本解析。与故障注入共用测试账号时触发 RATE_LIMITED，改为独立合成账号 914 和两份预算，保留限流。使用 HTTPS Go SDK、一次性 PostgreSQL、测试登录和合成行情。两次核对网页确认值，检查原版和副本保存、重复提交、任务及报告版本、可比但回撤未改善、原指针保留、余额归零、跨账号读取拒绝、撤权。最终两项私有策略、两个完成任务、两次扣额和四个成功操作。未调用 Resources，未接真实 Host 或模型。
- 7.2 本地证据。test_no_unearned_credit 初始 missing frozen case review tool。新增 distribution/score.py 生成 30 例人工复核空表及离线汇总，验证阈值、硬性违规、题面更改、重复记录与证据缺失。空表五组各六例未测，整体 blocked。合成单测不作为评测成绩。
- 7.4 本地证据。初始 missing verified release rollback。新增 --rollback，验证历史清单及六个包后原子切换。在临时目录损坏整包时拒绝切换，恢复后回退和重新选择新版通过。保存已确认时关闭入口，检查工具不可发现、后台完成派发及查单。23 条条件与 [证据索引](acceptance-matrix.md) 按编号核对，未作整体验收。

带和不带 MCP_BROWSER_ROOT、PLAYWRIGHT_MODULE 的 sh app/mcp/test-postgres.sh 均通过。go test ./app/mcp/... ./app/formula/... ./app/strategy/... ./app/gateway/... ./app/backtest/... ./pkg/privatecommand 与 go vet -tags=integration ./app/backtest/tests ./app/formula/testsupport ./app/gateway/interfaces/handler 通过。python3 -m unittest distribution.test_score distribution.test_release 七项、node --test distribution/skills/evaluation.test.mjs 六项、F scripts/mcp.browser.mjs 七项、scripts/mcp.test.mjs 一项和改动脚本 ESLint 通过。

### 第十批 · 2026-12-15 · 浏览器授权与服务回退

B fd8e5a8 共 10 个提交，候选摘要 7500aff6c9bedb6ef25bca7b16669adf4ff2d04b77f6f89cd9508e77d26e0a4c。F 2ab1542 共 8 个提交，候选摘要 4cd6d0737dbf3cea8ee72f7f4e029e15abe7e2637a558644e4f68e9ed1dc8c43。

- 7.1 本地证据。TestResearchRun 初始缺少先拒绝再授权记录。加上客户端注册、网页拒绝、重新申请、回环回调 state 核验和 PKCE 换码。拒绝后无授权记录或授权码。设置页撤权后核对数据库及原 SDK 会话失效。提取登录及 Gateway 辅助方法，保留无浏览器路径。使用模拟登录与合成行情，未接真实客户端和模型。
- 7.4 本地证据。初始比较工具在回退后仍暴露，TestWebsiteConsent 和 TestSaveRecovery 复现旧页面仍能批准。服务启动时读取 MCP_COMPARE_ENABLED，默认关闭比较。MCP_SAVE_ENABLED 关闭时拦截旧页批准。MCP_ENABLED=true 配合 MCP_RECOVERY_ONLY=true 时公开 HTTP 只留 POST /oauth/revoke，内部保留拒绝、撤权和已受理任务恢复。抽出路由并验证三种模式，另测独立关闭比较、拒绝待确认请求和重试已受理请求。运行条件见 app/mcp/README.md。

两轮 sh app/mcp/test-postgres.sh 均通过，分别启用 Chromium 和直接请求 Gateway。go test 覆盖 MCP、Backtest、Gateway、Strategy、Formula 与 pkg/privatecommand，go vet -tags=integration 覆盖 MCP、Backtest tests 和 Gateway handler。前端改动脚本 ESLint、mcp.test.mjs 一项、mcp.browser.mjs 七项通过。候选差异检查通过。7.1 至 7.4 仍待正式验收。

### 第十一批 · 2026-12-15 · 按操作号核对状态和扣额

B 43d404b 共 11 个提交，候选摘要 5d0b7d953ae7373bfba4c21e76f13611932d6e558325c9d3ec231018cfb3abaa。F ed943bf 共 9 个提交，候选摘要 bcb8e09112c4fb83e953bde4ba0dc12cf0d766babcd61324519123f340094113。

- 7.4 本地对账及 AC-1.7。TestCommandRecovery 成功保存后按操作号查到 0 条，settings 浏览器测试缺少操作号提示。增加可空 operation_id、操作状态触发器关联、沿用 filter 精确检索和中文状态。TestResearchRun 随后显示已受理、派发、成功但额度变化为 0，修复结算触发器，扣额随原事务写入同一操作号。未改对外请求和响应结构。先应用 app/mcp/infrastructure/oauth/schema.sql，再更新服务。历史事件仅按原命令号、账号、客户端、资源与动作回填可证明归属的首条记录。
- 回归覆盖重复执行迁移、撤权拒绝、跨账号、跨操作游标、请求号与工具名兼容、两个回测各扣一次。Chromium 通过 Gateway 输入副本操作号查看成功与扣额。两次带浏览器的 sh app/mcp/test-postgres.sh 通过。go test ./app/mcp/... ./app/backtest/... ./app/gateway/...、go vet -tags=integration ./app/mcp/... ./app/backtest/tests、前端 tsc -b、改动文件 ESLint、node --test scripts/mcp.test.mjs 和 scripts/mcp.browser.mjs 共八项通过。前后端候选差异检查通过。未进行真实客户端验收或性能测试，不变更任务勾选。

### 第十二批 · 2026-12-16 · MCP 页面可读性与移动端复核

前端候选 9c6f356 共 10 个提交，摘要 95208327b99bc2921789457d9b65cfb72859c8e311e0289898e047395c0ea9c2。后端仍为 43d404b。
- 1.5 新增浏览器断言初始未找到额度说明。授权页展示各权限用途、已选数、完整标识和返回地址。保留原始默认勾选、键盘批准与拒绝。
- 1.8 初始两个授权的中文权限计数为 0。统一深色背景和文字、缩写 UUID、展示中文状态与扣额，保留完整标识及工具名。按操作号核对一次扣额。
- 3.4 初始未找到变更数量。突出保存目标和七项规则来源。双栏对比在手机改为上下排列。保留提交锁、拒绝及版本冲突处理。

抽取 AccessPage、公共标签及日期格式。改动文件 ESLint、tsc -b、node --test scripts/mcp.test.mjs 一项和 scripts/mcp.browser.mjs 七项均通过。临时截图脚本复用 mcp.save.mjs，配合 Chromium 和一次性 PostgreSQL 运行 sh app/mcp/test-postgres.sh 通过。三页各在 1050 和 360 像素检查无横向溢出并复核六张截图。使用模拟登录和合成行情，未接真实客户端或模型。前端候选差异检查通过。

### 第十三批 · 2026-12-16 · 客户端表单优先

B cb441e1 共 12 个提交，候选摘要 428598fe4d1af6a49bd3523945cb76fdd1188f35245720167929eb96bbfe617a。F c91ddbb 共 11 个提交，候选摘要 ffd485aab58feb4d737d60c57d43b8031e7eb82245998d62892dad8cf5205992。两仓全量候选差异格式检查通过。

- 8.1 初始 Gateway 不接受新版授权字段，返回 400，浏览器缺少权限说明。增加写入授权提示及 confirmation_version，旧记录默认 0。TestFormGrantAndDeadline 复核两种授权刷新和重复迁移。系统 protoc 缺动态库，沿用本机 /private/tmp/ql-tdx-protoc-33.2 生成绑定，环境错误不计失败证据。
- 8.2 与 8.3 共用 HTTPS 失败路径。支持表单的 SDK 未收到交互请求，直接得到 awaiting_confirmation 网页链接。按能力及授权版本启用有界会话与 POST SSE，保留无状态兼容。TestDialogSession 覆盖旧授权、仅 URL、空声明、显式 form、开关关闭、跨授权和会话关闭。TestDialogChoice 验证非布尔、缺字段、取消和超时拒绝。
- 8.3 TestConfirmationSummary 初始缺少可读公式及中文来源。改用服务端预览逐项列出原值与新值。按操作号唯一创建，锁定授权与意图复核渠道、状态、期限和摘要，复用现有派发与版本回执。数据库测试覆盖迟到决议、摘要变更、撤权、网页互斥与重复获取。
- 8.4 浏览器接入指南和两项策略技能初始缺对话优先说明。同步工具、授权与说明，保存 evaluation-v1，两个题组更新为修订 2，发布目录增加 1.0.0-rc.2 本地候选，保留旧版本。7 项技能静态测试、7 项发行与离线评分测试通过。六包与清单通过 SHA256SUMS，独立目录重建差异为空。
- 8.5 TestResearchRun 初始即使支持表单也走网页。保留无表单 Chromium 逐次确认，新增 verifyForms。模拟拒绝、取消、未勾选同意、批准三种保存、原键重放、断开会话重连查单与方法不支持后网页拒绝。核对表单组新增两份策略、三个版本、无待处理命令。追加用例保留副本原名，未放宽版本约束。

执行 sh app/mcp/test-postgres.sh 及带 MCP_BROWSER_ROOT、PLAYWRIGHT_MODULE 的 Chromium 版本，最终回归通过。go test 覆盖 MCP、Backtest、Strategy、Gateway、Formula 与 pkg/privatecommand。go vet -tags=integration 覆盖 MCP、Backtest tests、Gateway handler，go test -race ./app/mcp/interfaces/transport -run 'Test(Dialog|Confirmation)' 通过。前端 tsc -b、改动文件 ESLint、mcp.test.mjs 1 项、mcp.browser.mjs 7 项通过。配套执行 node --test distribution/skills/evaluation.test.mjs 和 python3 -m unittest distribution.test_release distribution.test_score。

仅隔离 SDK 模拟表单决定。实际 Host 展示、真实模型、多实例会话路由和代理时间限制尚未验证。运行条件见 app/mcp/README.md。开启 MCP_DIALOG_ENABLED=true 前先迁移并完成代理、授权页面和服务升级。默认关闭。旧授权重新申请后才可使用客户端表单。

### 第十四批 · 2026-12-16 · 第二代合入和发布验证

对应 TD v0.3 第 14 节。以下均为隔离结果，不推断实机与持续负载结论。

- 7.1 沿用第七、九、十、十三批。SDK 初始化失败、缺少拒绝场景，锁定协商版本并补齐拒绝后重授权。Chromium + test-postgres.sh 重跑通过，完成两个任务，确认原策略未变、表单组三个版本和零待处理。
- 7.2 沿用第九批缺少评分工具的断言，补评分和冻结集证据检查。node --test distribution/skills/evaluation.test.mjs 与 python3 -m unittest distribution.test_release distribution.test_score 通过。前端浏览器下载、回退及关闭技能入口通过。
- 7.3 第七批 TestResultWireBudget 超限修复回归。旧候选缺分页，新增两仓部署脚本和临时 Git 测试，先验证缺少基线能力，后覆盖并行前进、旧复核值、整合后成功、历史改写两次拒绝、本地文件保留。按合并后 market.proto 重建生成文件，Go market 测试和前端 stock-sidebar.test.mjs 四项通过。代理敏感路径禁用日志，见 9.1。
- 7.4 第九、十批回退后仍可批准等失败已修复。重跑 TestResearchUpgrade、TestResearchRun、TestSaveRecovery、技能包回退、重复迁移及关闭写入口查单。参见 acceptance-matrix.md 和第十三批，无真实账号。
- 9.1 test_release.py 初始缺少四个内部监听、公网入口与独立单元，三项断言均失败。增加部署模板、证书和仅限首次的增量初始化，三项通过。test-bootstrap.sh 在一次性 PostgreSQL 16 验证受限角色登录、增量表及重复初始化拒绝。test-proxy.sh 在 Nginx 1.28 验证 SPA 分流、无证和错误身份 400、未许可方法 403、允许方法到达空上游 502。生产 1.18 仍需 nginx -t 和在线核验。
