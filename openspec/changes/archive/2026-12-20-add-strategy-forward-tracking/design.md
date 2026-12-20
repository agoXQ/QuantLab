# 策略模拟盘技术方案 v1.2

## 背景

QuantLab-FE/src/pages/StrategyDetail.tsx 已有 selectedVersionId。现有 backtests.go 提交固定日期范围。QuantLab/app/backtest/application/backtest/runner.go 的 runJob 新建组合，在日循环里维护 pendingOrders、closePrices 和决策状态。直接每天启动新任务会丢失上日计划，延长历史区间重算又可能因历史修订改变已发生的交易。

## 目标

依据 PRD v1.2。G1（AC-1～4）保证预约时锁版、离线运行、补齐后按日核算、跨日账实一致，用换版、缺数、重启与成交对账验证。G2（AC-5～7）保证本人权限、统一起跑及同日排名，用跨用户请求和缺席结算验证。排除券商下单、盘中信号、跟单及改变旧回测结果。

## 技术方案

### A · 在 backtest 内增加独立模拟账户（推荐）

1. 前端明确选择版本，gateway 传递登录身份至 backtest 新增的 ForwardService。服务解析指定版本，预览后提交，一次写入不可变执行快照、初始账户和首个到期事件。报名同时占用赛季名额记录。
2. 原 worker 分开提交开盘和收盘，可能在补数前展示部分交易。改为收盘后检查目标日批次，按原计划模拟开盘成交，按收盘价结算，再生成下一开市日计划。共用一次账户事务，榜单随后按共同日发布。
3. 本人通过账户接口查明细。赛季结算器读取已提交日结，整批发布脱敏榜单。退出或停止时关闭后续事件。行情缺失、版本不兼容分别显示等待和阻塞，禁止切到最新版本。

### B · 定时延长历史回测区间

以相同快照每日重算并截取增量，另建持仓投影和历史差异对账。可以少拆日循环，但要保留所有历史修订版本，且仍需独立记录当时是否已产生订单。A 的成本是提取可恢复的决策状态与额外存储，能直接验证 AC-4 的禁止事后补单，故选 A。保留 B 作为固定数据集上的离线对照。

## 统一语言与上下文

|模块|职责与边界|
|---|---|
|strategy 与 backtest/domain/strategysync.Resolver|上游提供指定策略版本及作者。模拟盘持有创建时的执行副本，不订阅最新版覆盖|
|market 与交易日历|internal/svc/forward.go 检查 market_ingest 中目标日 daily、stk_limit 完成和 suspend_d 完成或确认为空。核实预热和个股输入，去掉分钟行情回退|
|backtest/domain/forward 与 application/forward（新增）|账户是现金、持仓、计划、成交与决策进度的一致性边界。计划是意图，只有成交改变数量。赛季单独负责准入、规则和名次|
|gateway 和 QuantLab-FE|StrategyDetail 发起，新增我的模拟盘和详情，Rankings.tsx 增加赛季入口。私有数据与公开成绩独立查询，旧 ranking 不接收账户明细|

## 领域规则与不变量

### D1 · AC-1 锁定起点和版本

- 今天开启。服务从认证上下文取作者，拒绝空或零版本。按 strategy_id、version_id 调用 Resolve，核实返回两个 ID 与 AuthorID。将 StrategySnapshot 的版本号、公式文本与 profile、买卖、风控、仓位、调仓、排名规则、TradingPlan 深拷贝，展开引用和隐式默认值，连同标的池规则、资金、费用、执行器语义版本和快照格式版本规范化保存。无法固定的引用拒绝创建。预览摘要与提交重算不符返回 409，要求重新预览。创建成功后执行只读本地快照，启动、重试和恢复前校验摘要及执行器兼容性。V1 后发布 V2、删除原策略或变更默认值均不得改变原账户。损坏或旧执行器不可用则阻塞并告警，恢复原副本或兼容执行器后继续。无换版接口，换版需新建。
- 预约或错过收盘。以 Asia/Shanghai 交易日历和数据库受理时刻为准，取不早于所选日且收盘严格晚于受理时刻的首个交易日。恰在收盘、节假日顺延。预约提交即锁版。首次收盘前空仓，历史仅预热，首笔只能来自首次收盘后的下一交易日。提交跨过预览截止点要求重看。
- 拒绝追溯。过去日期、非本人、版本不匹配或预热依赖不支持均不写账户。快照摘要只用于一致性，权限仍由服务校验。

### D2 · AC-2 日线决策与开盘执行

- 补齐后生成计划。提取 runner.go 的日线评估与 decision.go 的结算逻辑供两条路径调用。D 日收盘只加载截至 D 已可见的完整输入及预热窗口，记录数据版本、决策时间与理由。分配稳定订单号，写入方向、数量或目标仓位、下个交易日开盘时间。现金、股数保持原值。
- 无操作。写入已检查时间和空计划结果，区别于数据未齐。安排下一次收盘。赛季最后一日只结算，不生成跨期委托。
- 盘后核算开盘成交。取前一日已提交的整批计划，检查开盘价、停牌、当时涨跌停状态和交易时间。禁止使用当日收盘或全日最高最低价推断。已证实停牌按拒单处理，未知行情走 D4，在调用 infrastructure/matching/next_open.go 前拦截，避免缺行情被解释为拒单。复用 NextOpenEngine、资金约束、费用滑点、settle 与 ApplyTrade 的顺序。A 停牌拒卖保留原因，B 只按可用资金成交，记录价格、数量、费用、成交及入账时刻。未成交不自动滚单。

### D3 · AC-3 收盘资产视图

- 盘后更新。仅返回已提交检查点，as_of 表示交易日收盘，checked_at 是实际处理时间。取消实时刷新。现金 90000 加 1000 股乘 11 得 101000，成本 10 时浮盈 1000。
- 收盘结算。先核对当日开盘阶段完成，再以现金加逐股收盘市值计算权益 E，已确认停牌沿用最近有效收盘并标注。日盈亏为 E 减前日权益，首日以初资代替前值。净值 E/初资，收益率为净值减一，最大回撤为历日 1−净值/截至该日最高净值 的最大值，初始净值 1。金额以定点存储，沿用撮合费用精度，显示时才舍入收益率。日结和下一计划在同一提交中生效。

### D4 · AC-4 持久化和恢复

PostgreSQL 新增 forward_accounts（owner、状态、现金、持仓成本与可卖量、revision、下一阶段、决策检查点）、forward_snapshots（account 唯一，执行角色只读）、forward_events（account/day/phase 唯一）、forward_orders（account/day/序号唯一）、forward_fills（order/成交序号唯一）、forward_daily（account/day 唯一）。检查点含 decisionRun 的 book、peak、rotation、retiring、caps、分阶段标记、调仓周期游标及最近有效价格。将 scheduled 闭包改为可由游标恢复的等价判定。预热数据按固定版本重载，禁止把进程内对象当作恢复依据。

- 等待补数。必需批次或个股输入缺失保留上次检查点，blocked_reason 提示等待，自动重试。开盘只作为定价时刻，旧 open 事件也须等到收盘。检查批次能覆盖定时启动后迟到和失败重跑，代价是额外数据库读取。
- 恢复与去重。worker 短事务用 SKIP LOCKED 领租约，事务外取证和计算。提交时锁账户并复核租约代次、revision、前置阶段、状态及快照摘要，原子写订单、成交、账户、日结及下一事件中的适用项。失败整体回滚，过期租约可重领，已提交事件直接返回。按日顺序恢复，只有在目标开盘前已经持久化的计划才能凭原时点证据补记。收盘计算提交时若已到下次开盘则只补日结并写 skipped，不补造委托。历史更正保留差异告警，不静默改写。
- 停止私密跟踪。锁账户，取消未成交计划、失效租约、冻结最后可信估值和历史。若成交先提交则保留；停止先提交则旧 worker 写入失败。scheduled → active → stopped，等待原因独立记录。参赛走 D7。

### D5 · AC-5 权限

私密访问。列表和明细都在服务端按 owner 过滤，未登录 401，跨用户与不存在均 404。本人空列表返回 200。禁用共享缓存，前端查询键含用户 ID，切换用户清除。公开查看。只读独立成绩投影，使用独立 entry_id，不连接策略详情，不返回账户 ID、源码、规则、订单、持仓或成交。报名不修改原策略可见性。

### D6 · AC-6 赛季报名

赛前报名。新增 forward_seasons 与 forward_entries。运营预置赛期、资金、池、费用、执行规则和统一语义版本，开放报名后冻结。事务锁赛季，校验未到首日开盘、规则摘要及明确同意公开，执行 D1，新建空仓账户和参赛记录。唯一键为赛季、作者、策略，退出保留占位。拒绝带成绩入场。拒收存量账户、资金覆盖和迟到参数，提示下期，私密历史不变。

### D7 · AC-7 榜单发布

同场排名。按赛季和日期汇总有效成员日结，使用同初资未格式化权益排序等价于累计净收益率排序。SQL RANK 降序，同分只按 entry_id 稳定展示，11 万、11 万、10.5 万对应 1、1、3。forward_boards 以赛季、日期、发布代次保存，锁赛季复核成员修订号后单事务切换可见批次，末日冻结。
结算不齐。按交易日连续推进，缺一人则返回上一共同日及等待标记，首次为空。补齐再发布，不能混用盘中估值。中途退出。按赛季再账户顺序加锁，按 D4 停止，递增成员修订号，保留截至退出的已结算曲线并标记退出，名次置空，同事务更新当前榜有效排名。并发旧批次必须重算，已结束赛季拒绝退出。

## 方案权衡与接口契约

### D8 · HTTP 与前端

沿用 /api/v1 和现有响应封装。gateway 到 ForwardService 的 RPC 按下列操作一一映射，认证身份从可信上下文传递。示例为业务载荷。ID 为正整数十进制字符串，日期为 YYYY-MM-DD，时刻为含时区 RFC3339，金额、比率为十进制字符串，数量为整数。除 ? 可选与 nullable 外均必填。写操作带 Idempotency-Key，按作者、操作、键唯一保存请求摘要和结果，与业务写同事务，重试先查历史结果，同键异参 409。

|入口|请求|结果与限制|
|---|---|---|
|POST /forward/preview|strategy_id、version_id，mode? 默认 private。私密需 start_date、capital 正值，公开 mode=contest 需 season_id，不收私密参数|version_no 文本、first_close 和 earliest_open 时刻、capital、rules 文本（池、费用、滑点、赛期、公开范围）、digest 字符串。预览无写入，无需幂等键|
|POST /forward/accounts|同预览加 digest，参赛另传 public_consent=true、nickname 和 display_name 非空文本|201 返回 account_id、status、version_id、first_close。无账户导入或版本更新操作|
|GET /forward/accounts 与 /forward/accounts/{id}|本人，列表无筛选|列表 items 含创建结果和 mode，详情另含 version_no、as_of 时刻可空、stale 布尔、blocked_reason 可空文本、cash、equity、daily_pnl、return_rate、max_drawdown、checked_at 可空时刻、positions 数组（code 文本、qty、cost、price、value、pnl，未估值项可空）|
|GET /forward/accounts/{id}/orders 或 /daily|本人，cursor? 不透明字符串，默认首页，按日倒序及唯一键分页|items 与 next_cursor 可空游标。订单含 code、side 买卖、qty 或 target_weight、reason 文本、planned_at、status 和 fills 数组（qty、price、fee、filled_at 模拟时间、booked_at 入账时间）。日结含 date、equity、nav、daily_pnl、return_rate、max_drawdown|
|POST /forward/accounts/{id}/stop|本人，无正文，界面按模式提示停止或退赛后果|返回 account_id 和 status，重复停止不新增事件|
|GET /forward/seasons、/forward/seasons/{id}/board、/forward/seasons/{id}/entries/{entry_id}|公开，只接受路径 ID|赛季 items 含 season_id、start_date、end_date、capital、rules、status。榜单含 date 可空、waiting 布尔和 items。每项仅 entry_id、nickname、display_name、status、rank 可空整数、return_rate、max_drawdown。成绩页另含 curve 数组（date、nav）|

创建示例 {"account_id":"81","status":"scheduled","version_id":"12","first_close":"2026-12-21T15:00:00+08:00"}。冲突示例 HTTP 409 {"code":"PREVIEW_CHANGED","message":"请重新预览生效时间与规则"}。无效输入 400，依赖不可用 503。保留表单，网络失败复用原键，修改后新键提交。页面分别处理加载、暂无、无权或不存在、延迟和可重试错误。本人详情突出锁定版本、预计执行与实际成交，公开页只使用公开接口。

## 兼容性

只增路由、RPC、表和独立 worker 开关，默认关闭。旧回测及在途任务仍用原配置和历史数据。以固定行情比较提取前后订单、拒单、持仓、费用和曲线，覆盖有无 TradingPlan 的两条路径。原策略的编辑、删除和发布权限、旧组合和排行榜不迁移，前端关闭开关时隐藏新入口。不得将新明细混入旧接口。

## 数据迁移与回滚

先建空表、唯一约束和到期索引，部署兼容读端，离线验证后依次启用私密写入、worker、公开报名与榜单。出现重复成交、越权或跨版执行立即停写、撤公开入口、作废租约并核查账本。保留已确认数据和执行器，禁止删表或回放新信号。回退旧应用后新事件保持暂停，修复后按 D4 对账恢复，核对每笔成交及冻结榜。已公开内容无法保证撤回，开放前必须完成脱敏测试。

## 测试计划及性能预算

按 tasks.md 验证盘中无成交、缺数无部分写入、恢复后模拟交易时刻与入账时刻、重复成交为零、结算与计划一致、同日榜单及历史回测。隔离库回放多账户，实际补数耗时待授权环境测量。
