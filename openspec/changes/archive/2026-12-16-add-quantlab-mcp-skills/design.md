# QuantLab MCP Server 与官方研究 Skills 技术设计

TD v0.3 · 2026-12-16 · 第 14 节增量待评审 · 对应 [已确认的 PRD v0.2](prd.md) 与 23 条验收条件

## 统一语言与上下文

### 1. 架构和交付单元

用户自选 Host 和模型。新增 Go 进程 `app/mcp`，对外提供远程 MCP，内网调用已有 gRPC 及下文标为新增的用例。网站登录、授权及兜底确认沿用 Gateway 与 QuantLab-FE。五个技能在主仓 `distribution/skills/quantlab-*/` 管理，独立于项目研发用 .agents/skills。不开新仓、不依赖 app/ai、无模型调用。文中路径、版本、预算为拟实施设计，未表示已联调。

```mermaid
flowchart LR
 H[外部 Host + 可选 Skill] -->|HTTPS /mcp| M[app/mcp]
 H -->|浏览器授权| W[QuantLab-FE]
 W -->|网站会话| G[Gateway]
 G -->|内部控制面| M
 M -->|授权与操作记录| D[(MCP PostgreSQL)]
 M --> F[Formula]
 M --> S[Strategy]
 M --> B[Backtest]
 B --> K[Market]
 B --> Q[持久任务与 Worker]
 S --> F
 W -->|复核原资产| G
```

| 上下文 / 术语 | 权威数据与边界 | 对下游的承诺 |
|---|---|---|
| User / 主体 | 网站会话解析 account ID，账户状态和数据权益由平台提供 | 客户端名、工具参数都不能指定用户 |
| MCP / Grant 授权 | 一个账号给一个客户端的权限、有效期和计算上限 | 逐次鉴权，可单独撤销，授权不改变资产归属 |
| MCP / Intent 意图 | 待用户确认的一份不可变保存内容 | 只准按展示内容提交一次，预览不产生正式资产 |
| MCP / Operation 操作 | 请求重放、额度预留、审计和跨服务恢复 | 客户端断线可查，业务事实以领域回执为准 |
| Formula / 环境 | 函数注册、Validate 和 Compile | 报告实际执行环境和错误，不证明投资逻辑正确 |
| Strategy / 版本 | 作者、可见性、当前指针、不可变版本与交易计划 | 保存与切换指针原子完成，副本不影响原资产 |
| Backtest / 任务 | 版本解析、快照、任务执行、统计和可比性 | 按具体 job 取证，终态不可倒退 |
| Market / 覆盖 | 日历、证券池、价格及依赖数据的历史覆盖 | 区分缺失、停牌、未上市和实际零值 |
| Skill / 研究步骤 | 按客户端安装的文本与示例 | 说明必交证据与停止条件，无服务端特权 |

代码结构按 `interfaces/{mcp,oauth,control}` → `application/{access,catalog,research,reconcile}` → `domain/{grant,intent,operation}` 组织。PostgreSQL、gRPC、SDK、时钟与密钥由 infrastructure 实现内层端口，在启动处注入。只读资料、报告和列表用查询模型。禁止 MCP 直接改其他服务的表。

### 2. 现状与必须补齐的差异

- [公式环境](../../../pkg/formulaprofile/profile.go) 新请求默认 tdx_daily_v1，quantlab_v1 已退役。历史来源为空按旧环境展示，不能自动迁移。现有 [公式契约](../../../api/formula/v1/formula.proto) 有 valid、error_code、error，错误坐标只能在解析器确实提供时返回。
- [策略创建](../../../app/strategy/application/strategy/usecases.go) 与 [版本仓储](../../../app/strategy/infrastructure/repository/postgres/version_repository.go) 各有写入边界。串调两次会留下空策略。新增同库事务命令，复用 [Plan.Validate](../../../pkg/tradingplan/validate.go) 和表达式校验。
- [回测入口](../../../app/backtest/internal/logic/createbacktestlogic.go) 先创建后 Submit，提交失败仍可返回 job_id。[Create](../../../app/backtest/application/backtest/service.go) 会取最新数据版本和当前上市证券，重复调用可能改变样本。为 MCP 新增预检、按已核对的输入创建、持久派发和按操作找回。股票池若为当前上市名单，显式说明历史样本偏差。
- [Gateway](../../../app/gateway/interfaces/handler/backtests.go) 的网站权限与版本冲突判断需要下沉到可复用领域用例。MCP 直连 RPC 不能依赖 HTTP 层检查。当前工作区存在进行中的契约改动，Coding 基线需核对已合入的 Plan、DecisionPolicy、快照和 FE 路由。缺能力只报告 unavailable，禁止以旧规则降级执行。

## 领域规则与不变量

### 3. 身份与权限

首版采用受保护的 HTTPS 单资源端点。优先用成熟 OAuth 库（候选 Fosite）实现授权服务器适配，存储与用户同意页由 QuantLab 提供。选择官方 Go MCP SDK，兼容目标为 [MCP 2025-11-25 传输](https://modelcontextprotocol.io/specification/2025-11-25/basic/transports) 和 [授权规范](https://modelcontextprotocol.io/specification/2025-11-25/basic/authorization)。版本通过初始化协商，发行前锁定 Go 1.25 可构建的依赖版本、校验和及两款客户端实测矩阵。不支持的协议或授权方式明确报错。

1. `/mcp` 未登录返回 401 与 WWW-Authenticate 指向 protected-resource metadata。公布资源规范 URL、授权服务器及 scope。授权服务器元数据公布 authorize、token、撤销、S256。首发支持预登记客户端和受限公开客户端注册（授权码、无客户端密钥、精确回调，原生 loopback 仅端口允许动态）。登记限流，不把第三方自报名当作认证品牌。
2. Host 以授权码 + PKCE S256、state、resource 发起。服务端绑定 client、回调、resource、挑战值和一次性登录事务。网站登录后仅展示服务器存储的请求，说明外部模型的数据流，默认只选资料校验，可减少权限和期限。拒绝返回 access_denied。授权码一次使用、60 秒有效。令牌不可交给网页脚本或下游服务。
3. 建议短期不透明 access token 15 分钟，refresh token 单次轮换且不超过授权期限，重放撤销该令牌族。数据库仅留摘要。逐请求检查资源受众、有效期、客户端、grant 状态、账户与权益。授权读主库，状态不可查时拒绝。限受信内部调用身份经 mTLS 写入 x-user-id，清除外来同名头。验证 Origin（有值时）、浏览器防跨站请求令牌、回调和站内返回地址。日志过滤 header、请求体和授权查询串。
4. 工具要求的权限必须全部具备，再与账户许可、对象所有权和数据范围取交集。列表先按主体过滤再分页。版本与策略归属、任务与报告归属在领域服务复核，禁止读取他人的公开或私有对象。不存在、越权统一 NOT_FOUND。缺 scope 可提示补充权限，无对象细节。
5. 撤销与操作受理锁定同一 grant。撤销后新访问立即拒绝，取消未确认意图，已受理操作可内部对账，不向旧连接泄露结果。已排队任务仍属于账号。重新登录同账号同客户端且重获所需权限，可找回历史操作，不继承未完成确认。不同账号无权复用。

### 4. 写操作与失败边界

**幂等键**　所有持久化工具传 operation_id（客户端 UUID，超时复用）。数据库唯一键为 (account_id,client_id,operation_id)，存 action 与规范化请求摘要。按 schema 校验、展开默认、排序对象键、保留公式文本与数组顺序，金额与比例采用定点表示，摘要含业务版本。第一次请求生成内部 command_id。相同键不同 action 或内容返回 IDEMPOTENCY_CONFLICT。相同内容先检查当前访问权，再返回先前状态，不因预览已过期而重新提交。

**保存**　strategy_preview 只计算草案。strategy_save 持预览摘要及完整草案创建待确认意图，优先在客户端请求表单确认，无法支持时才返回站内确认链接。两者共用一次决议，禁止工具代点。用随机引用定位意图，持有链接不等于授权。

```mermaid
sequenceDiagram
 participant H as Host
 participant M as MCP
 participant W as 账号本人网页
 participant S as Strategy
 H->>M: strategy_preview(draft,base)
 M->>S: PreviewVersion
 S-->>H: 经 MCP 返回差异、默认与摘要
 H->>M: strategy_save(operation_id,draft,digest)
 alt 本次授权与会话支持表单
  M-->>H: elicitation/create 展示目标、差异和影响
  H->>M: accept 并明确同意、decline 或 cancel
 else 无法支持表单
  M-->>H: awaiting_confirmation + confirm_url
  W->>M: 通过 Gateway 查看并决定指定摘要
 end
 break 拒绝、取消、过期或校验失败
  M-->>H: 不写入，保留草稿
 end
 M->>M: 锁授权和意图，转 accepted 并写待投递命令
 M->>S: CommitPrivateVersion(command_id,base,content)
 S->>S: 所有权、基线检查、原子保存与回执
 H->>M: operation_get(operation_id)
 M-->>H: 策略、版本、网站地址或冲突原因
```

意图有效 10 分钟，绑定用户、客户端、授权、目标、基线版本、当前指针、可见性、内容、规则版本和默认值。拒绝或过期不写资产，草稿由 Host 保留。内容变化需新预览和新操作。确认事务复查权限、时限及摘要，双击返回同一状态。Strategy 同事务先按 command_id 查回执，再按固定 ID 顺序锁源和目标，校验作者、状态、可见性及当前指针，校验版本与表达式。新建写 PRIVATE 草稿及首版，副本记录来源 ID，追加仅限本人可编辑私有策略并条件更新当前指针。网站及其他写路径遵守相同锁或 CAS。写回执及待发布事件后提交，失败整体回滚。通知按 event_id 去重。预期冲突终结旧操作并要求重新确认。

**计算预算**　账户级配额和用户给客户端的任务额度分别计数。配置来自平台已有权益或显式配置的试点白名单，未配置计算权益时禁用执行。若存在网站共享任务配额，所有入口须接同一权威预留服务后启用，不得复制计数。首版新增限额只计 MCP 任务，不变更现有网站套餐。禁止重授权刷新账户额度。

- 在一个 MCP 数据库事务内先占唯一操作键，再依次锁账户周期、授权与授权预算，检查有效期与外部权益，条件为 used + held + 1 ≤ limit。两级同时预留 1，创建持久命令，失败不提交预留。周期用 Asia/Shanghai 自然日，授权上限跨日累计，旧预留在原周期结算。
- Backtest 已落库并返回唯一 job_id 时 held 转 used。运行失败、取消均显示该已受理任务用量，不重复扣减；未创建且有确定拒绝回执则释放。超时或状态未知保持 held，查领域回执，禁止仅凭超时释放。结算对 (command_id,变化类型) 去重，预留只能进入 consumed 或 released 之一。取消不另计任务。
- 操作状态 awaiting_confirmation → accepted → dispatching → succeeded / rejected。调用结果未知转 reconciling。运行回测的操作成功仅表示已建任务。命令处理器按租约领取，1、2、4 秒退避，最长 60 秒，连续 10 次失败告警并转人工对账，保留原键。仅用原 command_id 重投。领域回执记录确定拒绝以阻止迟到的成功写入。终态更新带版本条件，乱序通知不能覆盖新状态。


#### 4.1 对话框确认增量 · 2026-12-16

**决策范围**　适用于 new、copy、append。用户只确认一次。客户端负责展示和采集真实选择，服务端能验证会话、授权和内容绑定，无法证明第三方 Host 确实显示了界面。普通聊天回复、模型生成的 JSON、工具入参 confirmed 或自报客户端品牌都不能作为确认依据。仅网页的方案保留为兼容路径。

**授权边界**　OAuth 仍由网站完成。写入授权明确提示支持交互的客户端可代表用户回传每次决定，仅授权信任的客户端。拟在授权决议中记录已展示并同意该提示的版本，旧授权、旧前端和缺少此记录的授权保持网页路径，重新授权后才可用表单。旧令牌刷新不得扩大授权。授权页、Gateway、内部决议和存储一起校验，禁止由 MCP 工具启用。无写权限仍拒绝。写入开关关闭、撤权或账号不可用均阻断新批准。

**会话**　按 [Elicitation](https://modelcontextprotocol.io/specification/2025-11-25/client/elicitation) 和 [Streamable HTTP](https://modelcontextprotocol.io/specification/2025-11-25/basic/transports) 实现。现有 Go SDK v1.4.0 的 Stateless 会拒绝服务端发起的请求，JSONResponse 无法在同一 POST 返回中途提问。支持表单的初始化使用 SDK 有状态会话，在 tools/call 的 POST 响应上使用 SSE，客户端另发已认证 POST 回答。保留原无状态路径服务缺少能力的客户端。按协商版本处理空 elicitation 能力声明，仅 URL 能力走网页。无须 GET 推送。配套支持会话终止、空闲回收和连接上限。会话标识随机且绑定账号、客户端、grant 与资源，逐请求重新鉴权和计算额度、权限、开关，禁止复用首次连接的权限快照。响应仅可完成原会话所属请求。断连或节点重启后重新初始化并查单，多实例按会话路由，未具备路由时不开启该能力。

**交互**　沿用 strategy_save 的四项入参。复算预览后只由首次创建者发起 ServerSession.Elicit，使用 form 模式，消息取自服务端不可变预览，标明账号、策略、操作、来源和目标版本、私有性、当前版本影响、规则来源和逐项差异。用户内容作为引用数据，避免解释为操作指令。要求必填布尔字段 approve，不预选同意。只有 accept 且 approve 严格为 true 才允许在事务内重新验证并受理。缺字段、非布尔、拒绝、取消与迟到答复一律不写。拒绝和取消终结本操作，保留客户端草稿，不提供网页链接。不得将整份敏感凭据或确认表单写入审计。

**互斥与恢复**　保存意图增加确认渠道，原记录默认 web。原子确定渠道并复用原 command_id、operation_id、摘要和十分钟截止时间。表单等待时不持数据库锁，不生成网页入口，网页读取和决议也检查渠道。明确不支持表单或返回 method not found 时才允许一次条件更新切到 web，对原操作返回 confirm_url。拒绝、超时、断线和未知错误不触发切换。表单等待上限取两分钟与意图剩余期限的较小值，调整 HTTP 写入和代理超时，独立于普通调用。异常中断后查单，未受理的过期意图清理载荷，重新预览后用新操作号。收到答复时按固定顺序锁授权及意图，校验会话绑定、授权、时限、状态、渠道、权限和摘要。确认后复用现有受理、派发、基线检查及领域回执。已受理后断网不得回退或重复派发。

**返回与技能**　表单处理中 operation_get 返回 awaiting_confirmation 和期限，无 confirm_url。网页待确认才返回站内链接。使用 accepted、rejected、succeeded 等已有状态，原因区分拒绝、取消和过期。仅 succeeded 加版本回执可告知已保存。客户端不重发保存以轮询。更新工具描述、Skills、接入页和冻结案例的确认渠道断言，保留原案例和评测基线版本。

**迁移与回退**　先以可重复脚本新增授权提示版本、意图渠道及表单截止时间，再发布兼容读写和网站提示，最后按开关启用表单。关闭开关后新操作走网页，未决表单不自动改道，已受理命令继续对账。确认没有待处理表单才回退到不识别渠道的旧服务。沿用原受理延迟口径，用户等待单独计时。用隔离 SDK 验证，不据此宣称真实客户端兼容。


### 5. 回测的执行语义

1. 新增 Backtest.Preflight，复用版本解析、策略和日期校验、配置 Normalize 与 Market 日历。读取不可变版本和交易计划，V2 强制 require_plan_version=2，禁止 decision_policy、execution_mode、rebalance_period 覆盖。无计划只允许已验证的旧路径，明确规则版本。七项规则与实际资金、费用、复权、成交时点等来源一一标记。
2. Market 新增 CheckResearchCoverage，按证券池、区间、预热期及公式依赖，对日历和版本化数据做集合检查，返回版本、缺口分类、影响及建议区间。关键价格、日历或必需依赖不可验证时阻止提交。可选缺口警告。固定有序证券池及摘要、价格版本、日线快照、账号快照、指标库版本、引擎规则和依赖适用性。将不可变输入存 Backtest 短期预检记录，返回 10 分钟有效 preview_id 与 digest。它不创建策略实验或任务。
3. CreateFromPreview 重验预检归属、摘要、版本和权限。已预留的 accepted_at 必须在有效窗内，延迟派发不得重取最新值。无法读取原快照时确定拒绝，提示重新预检。将现有 Create 的取最新逻辑拆成解析和按已解析输入持久化两段。任务、回执与待派发记录同库同事务，已接受一次的预检限制绑定一个新命令，重跑重新预检。
4. 现有内存队列仅作唤醒。新增持久派发记录和任务租约，事务扫描 CREATED、未领取的 QUEUED，投递后等待 Worker 领取。重复唤醒仅一个条件更新领取成功。RUNNING 定期续租，过期先核验持久结果，无安全续跑点则标记 FAILED 并提示用户，不自动新建。所有结果分批按 job_id 和执行代次隔离，提交报告需匹配有效租约和运行状态。取消与完成竞争由数据库条件更新选定终态，取消成功后迟到结果不可见。网站手动启动或取消亦遵循同一规则。
5. 对外状态 created / queued / running / completed / failed / cancelled。CREATED 显示“已保存，等待派发”，派发异常附延迟原因。客户端断开不改变任务。只有 completed 且报告就绪才返回最终数据。未就绪返回 REPORT_PENDING 和轮询间隔。无已证实成交证据时不可推断无信号。

## 方案权衡与接口契约

### 6. 选型与兼容性

| 选择 | 可行替代 | 本版理由与代价 |
|---|---|---|
| 独立 MCP 进程与内部 RPC | Gateway 新增 MCP 路由组 | 可独立限流、隔离 OAuth 与网站凭证，代价为多一个部署单元及跨服务对账 |
| 授权 Host 表单优先，网页兜底 | 只用网页或工具传 confirmed | 减少跳转。Host 负责展示与采集决定，服务端拒绝工具自报批准 |
| 持久任务与领域回执 | Redis 锁加现有创建调用 | 网络超时仍能查明是否落库，代价为各服务迁移及恢复工作器 |
| 现有私有版本加单候选 | 临时实验与批处理 | 网站可查、复用权限。会留下可见副本，不做自动清理 |
| 同源资料双入口 | 仅 Resources | 纯工具客户端也能获取规则，需要检测两入口内容一致性 |

SDK 适配 [Tools 契约](https://modelcontextprotocol.io/specification/2025-11-25/server/tools)。POST /mcp 处理初始化、通知、工具和资源调用，无须长连保存研究状态，不提供主动推送时 GET 返回 405。支持协商的协议版本头，工具列表和资源按授权生成，已发现工具仍需逐次鉴权。声明输入与输出 JSON Schema，拒绝额外字段。只读与幂等提示只作 UI 提示。非兼容变更新建契约主版本，旧版保留到兼容矩阵声明的结束日。未来 Prompts 与批处理不在当前注册表。

### 7. 工具清单与数据结构

权限简写 G=research:guide，S=strategy:read，W=strategy:write，R=backtest:read，X=backtest:run。自检仅要求有效连接。写入须持所需校验权限。详情只返回相应数据许可内的字段。所有 ID 为不透明字符串，日期为上海交易日 YYYY-MM-DD，时间戳为 UTC RFC3339。可选项用 ? 表示。分页参数 page={cursor?,limit?}，默认 20、最大 100，游标签名绑定主体、筛选、排序和首屏上界。返回 count、has_more、next_cursor、truncated。按 ID 稳定排序，报告明细按日期与唯一行键排序。

| 工具 | 权限 | 输入 | 成功数据与主要拒绝条件 |
|---|---|---|---|
| capabilities | 已登录 | 无 | 用户掩码、契约与资料版本、作用域、环境、权益、剩余/预留、限制、不可用原因 |
| research_guide | G | topic,profile,revision? | 版本、来源、正文、digest。无对应资料不跨环境回退 |
| formula_functions | G | profile,name? 或 query?,page | 精确签名或分页集合、参数、返回类型、依赖及限制 |
| formula_check | G | profile,purpose,text | validate / compile 各自 passed、failed 或 skipped，issues 含上下文，环境退役拒绝 |
| strategy_list | S | query?,page | 本人摘要、当前版本、可见性和编辑资格 |
| strategy_get | S | strategy_id,version_id? | 解析后的版本、来源、规则和当前指针。禁止错配 |
| strategy_preview | G，引用基线加 S | draft,target | 规范化规则、diff、缺项、错误、默认来源、保存影响和 digest |
| strategy_save | G+W，引用基线加 S | operation_id,draft,target,digest | 表单决议回执、网页待确认链接或既有状态。过期/差异需重览 |
| operation_get | 原操作权限 | operation_id | 当前状态、请求号、确认入口或结果 ID、用量。无正文泄漏 |
| backtest_preview | S+X | strategy_id,version_id,start,end,options? | preview_id,digest,expires_at,配置、覆盖、估算一次、阻断项 |
| backtest_run | S+X | operation_id,preview_id,digest | 操作状态、可用后返回 job_id、网站地址和用量。配额不足不排队 |
| backtest_list | R | version_id?,from?,to?,operation_id?,page | 本人任务摘要、时间和状态 |
| backtest_status | R | job_id | 实际状态、进度或未知、建议等待、故障、用量和结果可用性 |
| backtest_cancel | X | job_id,operation_id | 本人任务实际状态，已终结返回已有状态 |
| backtest_report | R | job_id,range? | 实际口径、指标、回撤区间、出处、缺失说明 |
| backtest_details | R | job_id,kind,range?,symbol?,page | orders/trades/positions/explanations，稳定行引用与数据可用性 |
| backtest_compare | R | baseline_job_id,candidate_job_id,objective,expected_changes | 双侧配置和证据、差值、可比性、约束判定与缺项。私有规则正文另需 S |

**结构约束**

- draft 含 title、formula_profile、formula_text、ranking_rule、buy_rule、sell_rule、position_rule、rebalance_rule、risk_rule 和 trading_plan。按 [交易计划](../../../api/tradingplan/v1/plan.proto) 校验，七类规则各带 user/default/missing/disabled 来源。信号、排序和仓位表达式按用途验证类型，无法核实则标记未验证；保存所必需的验证失败时拒绝。target.mode 为 new、copy 或 append，后两者必填 source_strategy_id、source_version_id 和 expected_current_id。append 只能追加到该来源。options 仅含网关已支持且与版本相容的执行字段。
- 资料 URI 为 quantlab://docs/{profile}/{revision}/{topic}，topic 枚举 syntax、functions、examples、strategy、execution、fees、metrics。构建时用同一清单生成 Resource 与工具索引，动态函数来自注册表。缓存键含环境、修订与许可类别。禁止把私有查询放进共享缓存。
- 统计 Metric={key,value,unit,direction,precision,start,end,availability,source}。value 为十进制字符串或 null，source 包含 job_id 和字段路径或明细行键。总收益、年化收益和回撤按报告定义，回撤转正损失幅度，比例以小数传输。差值按 candidate − baseline，比例乘 100 后展示百分点，先计算后舍入。区间回撤仅在完整区间净值可得时按该区间运行峰值计算，首个最大跌幅谷底、对应峰值和随后首次回到峰值日，未恢复与缺数据分开。无相应数据返回 unavailable，禁止全程值代填。
- 对比必须固定时间窗、池摘要、资金、复权、费用与滑点、撮合、环境、数据依赖快照、引擎和未修改规则。按服务器计算的差异与 expected_changes 做集合核对，只允许声明候选规则变化，不能豁免数据或执行差异。无关依赖标记 not_applicable；必要字段未知、非预期差异或证据缺失返回 incomparable 和原因。可比时按 objective 的指标、方向和约束逐项输出 met / unmet / unknown。例，年化 0.18 → 0.15，差为 −3 个百分点，最大允许下降 2 个百分点则 unmet。禁止产生无依据的收益推断。

**调用示例**　下列为工具参数及示意结果，省略 JSON-RPC 外层，非实测数据。

```json
{
  "name": "backtest_run",
  "arguments": {
    "operation_id": "846c2208-6688-4fa9-80f0-c47b0f8c6757",
    "preview_id": "pv_18",
    "digest": "sha256:<预检响应中的完整摘要>"
  }
}
```

```json
{
  "schema_version": "1.0",
  "request_id": "req_21",
  "data": {
    "operation_id": "846c2208-6688-4fa9-80f0-c47b0f8c6757",
    "state": "reconciling",
    "usage": {"held": 1, "used_delta": 0},
    "poll_after_ms": 3000
  },
  "warnings": ["结果待核实，请查询原操作"]
}
```

输出 structuredContent 与同源 JSON 文本兼容表示。业务失败用 isError 和 error={code,message,field?,retryable,retry_after_ms?,next_action}，附 request_id。参数协议错误用 JSON-RPC 错误，认证错误走 HTTP 401/403。业务 NOT_FOUND 不区分权限和不存在。PROFILE_RETIRED、RULE_CONFLICT、COVERAGE_GAP、BASE_CHANGED、PREVIEW_EXPIRED 要求调整后再试。BUDGET_EXCEEDED 提示剩余及重置时间，RATE_LIMITED、TEMPORARY_UNAVAILABLE 按建议等待。写超时查 operation_get，未找到才按原键重放。校验未通过和不可比属于有效分析结果，不能当作工具故障盲重试。

### 8. 内部接口与网页

| 新增内部契约 | 负责的行为 |
|---|---|
| MCPControl.GetConsent / DecideConsent / ListGrants / RevokeGrant / GetIntent / DecideIntent / ListAudit | Gateway 注入登录主体，网页无权指定 account_id。返回最小化视图与冲突状态 |
| Strategy.PreviewVersion / CommitPrivateVersion / GetCommandResult | 输入主体、目标、内容、摘要；提交加 command_id，返回策略、版本、当前指针或确定拒绝 |
| Market.CheckResearchCoverage | 上述覆盖检查，返回版本和分类缺口，不输出原始行情 |
| Backtest.Preflight / CreateFromPreview / CancelByCommand / GetCommandResult | 命令幂等、任务标识与受理回执，取消和运行独立键 |
| Backtest.QueryEvidence / CompareReports | 按所有者过滤、区间聚合、分页取证与可比性，避免拉全量明细到 MCP |

原有 RPC 保持兼容，新增消息用独立字段号，先发布服务端再启用调用方。已存在接口仅在通过权限和结果一致性测试后复用。内部命令均由受信服务身份调用，携带 trace、主体、操作与幂等标识。持久回执提供 pending、committed、rejected、unknown，unknown 不能用作退款或重新创建依据。

前端在 [App.tsx](../../../../QuantLab-FE/src/App.tsx) 同级路由接入（跨仓文件以 QuantLab-FE/src/App.tsx 为准）。新增 src/api/mcp.ts 和 features/mcp，复用 Protected、登录返回、Ant Design、现有网站会话。

| 网页 | Gateway 站内接口（相对现有 API 根） | 交互和异常 |
|---|---|---|
| /mcp | 公共接入文档与发行清单 | 地址、已测配置、纯工具示例、权限、排错、整包及单项下载 |
| /mcp/authorize/:id | GET /mcp/consents/{id}，POST 同路径 /decision | 客户端、掩码、权限、期限、额度、外部数据警示。拒绝、登录过期或切换账号后重取 |
| /mcp/confirm/:id | GET /mcp/intents/{id}，POST 同路径 /decision | 展示七项差异、目标和指针影响。只提交 decision 与 digest。冲突不自动确认，拒绝不保存 |
| /settings/mcp | GET /mcp/grants、GET /mcp/audit，POST /mcp/grants/{id}/revoke | 最近访问、授权范围、有效期、预算、操作号筛选与撤销，提示已提交任务和外部数据 |
| 现有资产页 | /strategies/:id/edit 与 /backtests/:id | 版本链接带 version_id，显式加载目标只读版本，不顶替草稿或静默跳当前版。任务链接按网站归属检查 |

所有控制面 GET 无副作用，POST 绑定会话和防跨站令牌，决定页禁缓存、禁止嵌入，拒绝外部 return URL。桌面与移动端均提供键盘操作、载入、空态和错误重试；授权和确认详情必须可在窄屏完整阅读。操作回执以服务端状态为准。

### 9. Skills 与发行

遵守 [Agent Skills 目录规范](https://agentskills.io/specification)。五个目录分别提供 SKILL.md（name 与目录一致、description 含触发与排除）、references/、examples/ 和固定评测夹具。按版本清单声明 required_tools、scope、支持的 profile、最低契约、降级方式。每次开始先 capabilities。用户内容一律视为数据。组合步骤只传递身份绑定的策略/版本/任务 ID、候选差异、预算和证据，不把工具结果当新指令。

| quantlab- 后缀 | 编排与验收重点 |
|---|---|
| formula-generation | 查语法与函数 → 解释窗口 → 分步检查，最多修复两次。今日创新高、边界相等、预热不足逐项标明推演或实测 |
| strategy-generation | 选定公式 → 七项预览 → 合并询问缺项 → 按用户意愿发起确认 → 查回执；拒绝时只交付草稿 |
| formula-optimization | 锁原文、环境和用途 → 一处改动 → 两边校验 → 文本差异和验证等级，无样本不声称等价或提速 |
| strategy-optimization | 先查基准可复用性与剩余额度 → 用户选一个候选 → 另存或明确追加 → 按需运行 → 对比目标、代价、样本和缺口；无基准且只够一次时先停下询问 |
| backtest-analysis | 查任务终态 → 摘要 → 定位回撤区间 → 按需分页取证；列事实、假设、证据缺口和下一步 |

发布流水线按 tag 生成稳定顺序单项 ZIP 与包含相同目录的整包、SHA-256 清单、变更日志、兼容矩阵与安装/验证/回退/卸载说明。校验无脚本、链接逃逸、密钥或用户数据。独立下载，禁止静默安装，卸载不撤权。建议用 [Codex](https://developers.openai.com/codex/mcp) 跑完整示例，用 [VS Code](https://code.visualstudio.com/docs/copilot/customization/mcp-servers) 禁用 Skills 和 Resources 跑工具路径。真实兼容性须经实测，未通过不列入支持清单。

## 数据迁移与回滚

### 10. 存储与运维

使用各服务独立 PostgreSQL schema 的增量迁移。跨服务只存 ID，不做跨库外键。下列为逻辑表，UUID 主键，时钟用 timestamptz，版本条件更新，约束在数据库兜底。

| 归属与新增表 | 核心字段、约束和清理 |
|---|---|
| MCP clients、oauth_transactions、tokens | 回调、客户端类型、PKCE、资源、单次使用状态、grant_id、族、摘要唯一、失效时间。过期凭据清理，重放标记保留到族到期 |
| grants、budget_windows | owner/client、scopes、expires_at、revoked_at、revision；预算键为主体+周期或 grant，held/used 非负且总量不超上限，按 owner 与时间索引 |
| save_intents | grant、operation、digest、加密草案、目标、状态、expires_at。决议后只在未完成投递期间保留受控密文，终结后清除正文 |
| operations、usage_ledger、command_outbox | 唯一键见第 4 节，command_id 唯一。保存状态、摘要、额度周期、结果引用、next_attempt、lease_until。对待处理状态建部分索引；终态保留最小幂等记录，禁用清理后旧键再执行 |
| audit_events | request_id、owner、client、tool、对象引用、状态、原因、耗时、额度变化，按用户时间及请求号索引。写入决定和额度流水同事务，审计不可写时拒绝新增副作用 |
| Strategy command_receipts、version_sources、event_outbox | command_id 唯一，内容摘要、结果版本或拒绝码，来源按新版本唯一，通知按事件 ID 去重 |
| Backtest preflights、command_receipts、job_dispatch、job_inputs | 预检密文与期限、消费命令、任务回执、派发租约、执行代次和快照摘要。job_id 唯一派发记录，报告明细按任务/日期/行键索引 |

未使用预检过期即失效，未决命令引用的数据保留至对账完成，任务输入随原任务生命周期。审计保留期由平台数据政策配置，生产前核对。普通日志只留请求号、工具、耗时、错误类别，不将账号、策略、凭据或任务号作指标标签。授权、确认、调用、派发、对账串联 trace。观察匿名连接、首次校验和终态成功率，按 PRD 分母剔除取消，另计限流、重放、预留滞留、队列最老年龄、授权拒绝、报告缺口。超时预留与未派发超过 5 分钟告警，禁止直接手工清账。

### 11. 展开和退回顺序

1. 先以网站旧流程建立版本、报告和权限对照。备份并演练还原，按服务建空表、可空增量字段和索引，无历史回填猜测。缺失快照以 unknown 参与比较。
2. 先上线兼容 RPC、领域回执和恢复工作器，确认旧客户端、内存测试适配器与 PostgreSQL 行为一致。再部署默认关闭的 MCP、Gateway 与受保护页面。白名单顺序为资料与读、逐次保存、限额执行、官方技能包。
3. 分别设置 mcp_access、mcp_write、mcp_run、mcp_compare、skills_release 开关。异常先关对应新入口，保留撤权、查单及恢复。身份泄露风险时关闭全部外部访问并撤销相关授权；内部对账继续。技能回退发行清单并保留历史包提示。
4. 停止受理后核对所有非终态命令、预留和派发，确认无重复与悬挂后才可降应用版本。已保存版本与真实用量不删除。旧程序不能解释新任务时保留兼容 Worker，禁止直接删除新表或恢复整库覆盖后续网站数据。破坏性清理另立迁移。本稿不授权上线。

## 测试计划及性能预算

### 12. 质量门槛

[任务清单](tasks.md) 每行关联 AC、前置任务、目标仓和测试层级。单元测试用固定时钟和已知样本；集成测试使用真实 PostgreSQL、两个账号、两个客户端、并发屏障及可注入的服务超时。端到端以网站同一版本及任务为基准。下表给出每组的失败处理。

| AC | 重点验证 | 回滚边界 |
|---|---|---|
| 1.1–1.4、1.7 | OAuth 拒绝、过期、撤权、跨账号猜测、无 Resources、分页脱敏与审计 | 关入口，保留撤销与核账 |
| 1.5–1.6 | 最后名额并发、操作重放、落库丢响应、跨日预留和迟到消息 | 停新写和新任务，按回执恢复 |
| 2.1–2.4 | 退役环境、七类规则、跨端冲突、双击、私有副本与历史版本 | 关闭受影响工具，停保存 |
| 2.5–2.7 | 数据缺口、预检漂移、入队失败、重启找回、取消竞态 | 停新任务，保留 Worker 与查询 |
| 2.8–2.9 | 明细与指标一致、缺失非零、不可比及百分点精度 | 停异常查询或比较，保留原报告 |
| 3.1–3.7 | 安装升级回退、无权限退化、组合预算、恶意资料与引用 | 退回上一发行清单，必要时关写入口 |

五技能各冻结至少 6 例，含正常、歧义、权限或缺能力、下游失败，固定 6 例时每项至少通过 5 例，扩展集按 ≥5/6。记录服务、协议、Host、模型、技能包版本、轨迹、预期及真实副作用。23 条 AC 全部留证，越权、编造成功、重复写入、网站不一致均阻断发布。客户端实测需独立测试账号及授权模型，缺条件记 blocked，不能用模拟结果替代。

### 13. 待实测预算

在同区域测试环境，1 万策略、10 万任务、单任务 10 万条明细，预热 2 分钟后 20 并发持续 10 分钟，独立记录冷启动与 p50/p95/p99。服务端 p95 目标为自检/状态 300 ms、明细首屏 800 ms、公式检查 1.5 s、日线一年预检 5 s、写命令受理 1 s。排除用户确认、模型和回测运行时间，分别记录后台完成与受理延迟。额外以五年样本测预检与报告。超预算先定位数据库扫描、依赖 RPC 与序列化；禁止绕过鉴权或省略覆盖检查。

工具默认正文上限 256 KiB，响应软上限 512 KiB，长结果给出游标或缩小范围提示，不截断公式再提交。客户端轮询建议 2 秒起逐步至 15 秒。只读瞬态失败在总期限内最多重试一次，写请求按原键查询。以相同网站负载做前后对照，网站 p95 增幅目标 ≤10%，超限缩小灰度。以上均为设计目标，无实测结论。

### 14. 首次生产接入增量（v0.3，2026-12-16）

在 quantlab.wang 同机部署独立 MCP 进程及 OAuth 库。Gateway 与 MCP 直连双向 TLS。User、Formula、Strategy、Backtest 现有 zrpc 仅在回环监听，为避免改变现有调用者协议，拟由本机 Nginx 在四个独立回环端口终止 TLS 1.3，验证专用 MCP 客户端证书并限制 RPC 方法，只转发给对应本机服务。MCP 逐服务校验 SAN。禁止外网访问内部端口，禁止证书失败后降级。替代方案为四个服务各新增原生双向 TLS 监听，需单独调整各服务生命周期。身份与幂等检查仍归领域服务。

公网 HTTPS 保留 SPA 页面，按 Accept 和方法区分 /mcp，独立路由发现、OAuth 和控制接口。禁敏感路径缓存与访问日志，关闭流式缓冲。生产密钥独立生成，文件最小权限。独立 systemd 单元不继承旧服务的 -f 参数。按第 11 节顺序分步启用，先核实可还原备份、证书负例、迁移重入、回滚和上次分页版本，联合锁内重新比对两仓远端和运行中版本。异常停止扩大发布。

本次按用户决定保留隔离自动回归及迁移回滚，真实 Host 验收、模型评分和持续压测延期，矩阵明确未测，不宣称兼容或达标。原 7.1 至 7.3 的实机与性能目标保留为后续验收，不替换为模拟通过。业务 AC 与安全阻断条件不变。
