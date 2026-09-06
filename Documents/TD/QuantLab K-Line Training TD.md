# QuantLab K-Line Training TD

Version: 1.0

Module: K-Line Training

Priority: P1

Status: Draft

Owner: Architecture Team

---

# 服务定位

K-Line Training Service 负责：

```Plain Text
训练样本生成
训练会话管理
K线阶段推进
模拟交易撮合
委托单管理
账户快照管理
训练结果统计
训练复盘数据存储
训练账户统计维护
```

不负责：

```Plain Text
公式编译与执行细节
市场数据采集
用户认证
排行榜最终排序
真实交易下单
```

---

# 服务边界

拥有：

```Plain Text
TrainingAccount
TrainingOpportunityBatch
TrainingOpportunity
TrainingSession
TrainingCursor
TrainingOrder
TrainingTrade
TrainingPosition
TrainingSnapshot
TrainingResult
TrainingReplay
```

只读：

```Plain Text
User
Formula
MarketData
SecurityMetadata
CorporateAction
```

依赖：

```Plain Text
Formula Service
Market Data Service
User Service
Ranking Service
```

---

# 核心目标

实现：

```Plain Text
Create Training
↓
Generate Opportunity
↓
Start Session
↓
Replay Candle Stage
↓
Execute Order
↓
Persist Snapshot
↓
Complete Session
↓
Update Account / Stats / Ranking Events
```

---

# 设计原则

## 原则1：服务端游标

训练进度由后端 `TrainingCursor` 控制。

前端只能获取当前已解锁的数据。

---

## 原则2：双盲脱敏

双盲训练未完成前，接口层不返回 `symbol`、`security_name`、`trade_date`、`raw_bar_id`。

---

## 原则3：可复盘

每次训练保存 K 线区间、交易、订单、资产快照和配置快照。

复盘不依赖外部行情重新计算核心过程。

---

## 原则4：账户长期化

训练账户是用户长期账户。

训练开始资产来自用户当前训练账户，训练完成后写回。

---

## 原则5：规则可扩展

交易规则使用 `MarketRuleEngine` 封装。

一期实现 A 股，后续扩展港股、美股或其他市场。

---

# 总体架构

```Plain Text
Gateway / BFF
    │
    ▼
K-Line Training API
    │
    ├── Training Application Service
    │       ├── Opportunity Generator
    │       ├── Session Manager
    │       ├── Cursor Manager
    │       ├── Order Service
    │       ├── Matching Engine
    │       ├── Account Engine
    │       ├── Performance Calculator
    │       └── Replay Builder
    │
    ├── Domain
    │       ├── TrainingAccount
    │       ├── TrainingSession
    │       ├── TrainingOrder
    │       ├── TrainingTrade
    │       ├── TrainingPosition
    │       └── TrainingResult
    │
    └── Infrastructure
            ├── PostgreSQL Repository
            ├── Redis Cache
            ├── Kafka Event Publisher
            ├── Formula Service Adapter
            ├── Market Data Adapter
            └── Ranking Event Adapter
```

---

# 目录结构

```Plain Text
app/training
│
├── pb
├── etc
├── trainingservice
├── internal
├── application
│   ├── command
│   ├── query
│   └── service
├── domain
│   ├── account
│   ├── opportunity
│   ├── session
│   ├── order
│   ├── matching
│   ├── rule
│   └── performance
├── infrastructure
│   ├── persistence
│   ├── marketdata
│   ├── formula
│   ├── ranking
│   └── cache
├── interfaces
└── tests
```

API 定义目录：

```Plain Text
api/training/v1
```

---

# 生命周期

## Opportunity Batch 状态

```Plain Text
Created
↓
PartiallyUsed
↓
Completed
```

状态说明：

- Created：训练机会已生成，尚未开始
- PartiallyUsed：部分训练机会已完成
- Completed：全部训练机会已完成或已过期

---

## Opportunity 状态

```Plain Text
Locked
↓
Unlocked
↓
InProgress
↓
Completed
```

规则：

- 指定日期返回多只股票时，第一个机会默认 Unlocked
- 用户完成当前机会后，解锁下一个机会
- 每个机会只能启动一个训练会话

---

## Session 状态

```Plain Text
Created
↓
Running
↓
Completing
↓
Completed
```

异常状态：

```Plain Text
Cancelled
Failed
BankruptSettled
```

---

## Cursor 状态

```Plain Text
OPEN_STAGE
↓
CLOSE_STAGE
↓
NEXT_OPEN_STAGE
```

字段：

```Plain Text
current_bar_index
current_stage
revealed_bar_count
is_finished
```

---

# DDD 聚合设计

## TrainingAccount Aggregate

聚合根：

```Plain Text
TrainingAccount
```

包含：

```Plain Text
user_id
cash
frozen_cash
total_asset
cumulative_profit
cumulative_return
training_count
win_count
loss_count
bankrupt_count
max_drawdown
total_trade_count
avg_holding_days
profit_loss_ratio
status
version
```

职责：

- 管理用户长期训练资金
- 训练完成后结算账户
- 处理破产和重置
- 提供主页统计基础数据

并发控制：

```Plain Text
user_id + version 乐观锁
```

同一用户同一时间建议只允许一个 Running 会话。

---

## TrainingOpportunityBatch Aggregate

聚合根：

```Plain Text
TrainingOpportunityBatch
```

包含：

```Plain Text
batch_id
user_id
mode
formula_id
market
exchange
selected_date
adjustment_type
bar_count
filter_config
fee_config
margin_config
order_config
status
```

职责：

- 保存一次训练创建请求
- 管理多个训练机会的解锁顺序
- 指定日期模式下返回多只股票

---

## TrainingOpportunity Entity

字段：

```Plain Text
opportunity_id
batch_id
user_id
symbol
security_name
exchange
market
start_trade_date
end_trade_date
preload_start_date
bar_count
sequence_no
blind_mode
status
session_id
```

说明：

- 数据库保存真实股票和日期
- 双盲训练 API 返回时脱敏
- `preload_start_date` 用于加载训练前 120 根 K 线

---

## TrainingSession Aggregate

聚合根：

```Plain Text
TrainingSession
```

包含：

```Plain Text
session_id
opportunity_id
user_id
status
mode
blind_mode
initial_asset
initial_cash
current_cash
frozen_cash
current_asset
cursor
position
orders
trades
snapshots
result
config_snapshot
```

职责：

- 控制训练会话生命周期
- 控制 K 线阶段推进
- 执行订单和撮合
- 保存资产快照
- 完成训练和强平

---

## TrainingOrder Aggregate

字段：

```Plain Text
order_id
session_id
user_id
symbol
side
order_type
price
quantity
hand_count
stage
bar_index
trade_date
time_in_force
status
frozen_cash
frozen_quantity
created_at
cancelled_at
filled_at
```

枚举：

```Plain Text
side: BUY / SELL
order_type: MARKET / LIMIT / TAKE_PROFIT / STOP_LOSS / MARGIN_BUY / SHORT_SELL
time_in_force: STAGE / DAY / GTC
status: PENDING / PARTIALLY_FILLED / FILLED / CANCELLED / EXPIRED / REJECTED
```

一期可不支持部分成交，数量不足或资金不足直接拒绝。

---

## TrainingTrade Entity

字段：

```Plain Text
trade_id
order_id
session_id
user_id
symbol
side
price
quantity
amount
commission
stamp_tax
transfer_fee
total_fee
stage
bar_index
trade_date
created_at
```

职责：

- 记录真实成交
- 支持复盘买卖点
- 支持收益和盈亏比统计

---

## TrainingPosition Entity

字段：

```Plain Text
session_id
symbol
total_quantity
available_quantity
frozen_quantity
today_buy_quantity
cost_amount
avg_cost_price
market_value
unrealized_pnl
realized_pnl
last_trade_date
```

T+1 处理：

```Plain Text
每进入新的交易日，将上一交易日 today_buy_quantity 转为 available_quantity
```

---

## TrainingSnapshot Entity

字段：

```Plain Text
snapshot_id
session_id
bar_index
stage
trade_date
cash
frozen_cash
position_quantity
available_quantity
frozen_quantity
market_value
total_asset
drawdown
created_at
```

职责：

- 生成资产曲线
- 计算最大回撤
- 支持训练复盘

---

## TrainingResult Entity

字段：

```Plain Text
result_id
session_id
user_id
symbol
security_name
start_trade_date
end_trade_date
initial_asset
final_asset
profit_amount
return_rate
is_win
max_drawdown
trade_count
holding_days
profit_loss_ratio
success_rate
total_fee
forced_liquidation
bankrupt_after_completed
completed_at
```

---

# 数据库设计

数据库：

```SQL
quantlab_training
```

---

## training_accounts

```SQL
CREATE TABLE training_accounts (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL UNIQUE,
    cash NUMERIC(20, 4) NOT NULL DEFAULT 100000,
    frozen_cash NUMERIC(20, 4) NOT NULL DEFAULT 0,
    total_asset NUMERIC(20, 4) NOT NULL DEFAULT 100000,
    cumulative_profit NUMERIC(20, 4) NOT NULL DEFAULT 0,
    cumulative_return NUMERIC(20, 8) NOT NULL DEFAULT 0,
    training_count BIGINT NOT NULL DEFAULT 0,
    win_count BIGINT NOT NULL DEFAULT 0,
    loss_count BIGINT NOT NULL DEFAULT 0,
    bankrupt_count BIGINT NOT NULL DEFAULT 0,
    max_drawdown NUMERIC(20, 8) NOT NULL DEFAULT 0,
    total_trade_count BIGINT NOT NULL DEFAULT 0,
    avg_holding_days NUMERIC(20, 4) NOT NULL DEFAULT 0,
    profit_loss_ratio NUMERIC(20, 8),
    status VARCHAR(32) NOT NULL DEFAULT 'ACTIVE',
    version BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

---

## training_opportunity_batches

```SQL
CREATE TABLE training_opportunity_batches (
    id BIGSERIAL PRIMARY KEY,
    batch_id VARCHAR(64) NOT NULL UNIQUE,
    user_id BIGINT NOT NULL,
    mode VARCHAR(32) NOT NULL,
    formula_id VARCHAR(64),
    market VARCHAR(32) NOT NULL DEFAULT 'CN_A',
    exchange VARCHAR(32),
    selected_date DATE,
    adjustment_type VARCHAR(32) NOT NULL,
    bar_count INT NOT NULL,
    filter_config JSONB NOT NULL DEFAULT '{}'::jsonb,
    fee_config JSONB NOT NULL DEFAULT '{}'::jsonb,
    order_config JSONB NOT NULL DEFAULT '{}'::jsonb,
    margin_config JSONB NOT NULL DEFAULT '{}'::jsonb,
    status VARCHAR(32) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_training_opportunity_batches_user_status
ON training_opportunity_batches (user_id, status);
```

---

## training_opportunities

```SQL
CREATE TABLE training_opportunities (
    id BIGSERIAL PRIMARY KEY,
    opportunity_id VARCHAR(64) NOT NULL UNIQUE,
    batch_id VARCHAR(64) NOT NULL,
    user_id BIGINT NOT NULL,
    symbol VARCHAR(32) NOT NULL,
    security_name VARCHAR(128) NOT NULL,
    exchange VARCHAR(32) NOT NULL,
    market VARCHAR(32) NOT NULL,
    start_trade_date DATE NOT NULL,
    end_trade_date DATE NOT NULL,
    preload_start_date DATE NOT NULL,
    bar_count INT NOT NULL,
    sequence_no INT NOT NULL,
    blind_mode BOOLEAN NOT NULL DEFAULT false,
    status VARCHAR(32) NOT NULL,
    session_id VARCHAR(64),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_training_opportunities_batch_seq
ON training_opportunities (batch_id, sequence_no);

CREATE INDEX idx_training_opportunities_user_symbol_date
ON training_opportunities (user_id, symbol, start_trade_date);
```

---

## training_sessions

```SQL
CREATE TABLE training_sessions (
    id BIGSERIAL PRIMARY KEY,
    session_id VARCHAR(64) NOT NULL UNIQUE,
    opportunity_id VARCHAR(64) NOT NULL UNIQUE,
    user_id BIGINT NOT NULL,
    symbol VARCHAR(32) NOT NULL,
    security_name VARCHAR(128) NOT NULL,
    market VARCHAR(32) NOT NULL,
    exchange VARCHAR(32) NOT NULL,
    mode VARCHAR(32) NOT NULL,
    blind_mode BOOLEAN NOT NULL DEFAULT false,
    status VARCHAR(32) NOT NULL,
    start_trade_date DATE NOT NULL,
    end_trade_date DATE NOT NULL,
    preload_start_date DATE NOT NULL,
    bar_count INT NOT NULL,
    current_bar_index INT NOT NULL DEFAULT 0,
    current_stage VARCHAR(32) NOT NULL DEFAULT 'OPEN_STAGE',
    initial_asset NUMERIC(20, 4) NOT NULL,
    initial_cash NUMERIC(20, 4) NOT NULL,
    current_cash NUMERIC(20, 4) NOT NULL,
    frozen_cash NUMERIC(20, 4) NOT NULL DEFAULT 0,
    current_asset NUMERIC(20, 4) NOT NULL,
    config_snapshot JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at TIMESTAMPTZ
);

CREATE INDEX idx_training_sessions_user_status
ON training_sessions (user_id, status);
```

---

## training_orders

```SQL
CREATE TABLE training_orders (
    id BIGSERIAL PRIMARY KEY,
    order_id VARCHAR(64) NOT NULL UNIQUE,
    session_id VARCHAR(64) NOT NULL,
    user_id BIGINT NOT NULL,
    symbol VARCHAR(32) NOT NULL,
    side VARCHAR(16) NOT NULL,
    order_type VARCHAR(32) NOT NULL,
    price NUMERIC(20, 4),
    quantity BIGINT NOT NULL,
    hand_count BIGINT NOT NULL,
    stage VARCHAR(32) NOT NULL,
    bar_index INT NOT NULL,
    trade_date DATE NOT NULL,
    time_in_force VARCHAR(16) NOT NULL,
    status VARCHAR(32) NOT NULL,
    frozen_cash NUMERIC(20, 4) NOT NULL DEFAULT 0,
    frozen_quantity BIGINT NOT NULL DEFAULT 0,
    reject_reason VARCHAR(512),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    cancelled_at TIMESTAMPTZ,
    filled_at TIMESTAMPTZ
);

CREATE INDEX idx_training_orders_session_status
ON training_orders (session_id, status);
```

---

## training_trades

```SQL
CREATE TABLE training_trades (
    id BIGSERIAL PRIMARY KEY,
    trade_id VARCHAR(64) NOT NULL UNIQUE,
    order_id VARCHAR(64) NOT NULL,
    session_id VARCHAR(64) NOT NULL,
    user_id BIGINT NOT NULL,
    symbol VARCHAR(32) NOT NULL,
    side VARCHAR(16) NOT NULL,
    price NUMERIC(20, 4) NOT NULL,
    quantity BIGINT NOT NULL,
    amount NUMERIC(20, 4) NOT NULL,
    commission NUMERIC(20, 4) NOT NULL DEFAULT 0,
    stamp_tax NUMERIC(20, 4) NOT NULL DEFAULT 0,
    transfer_fee NUMERIC(20, 4) NOT NULL DEFAULT 0,
    total_fee NUMERIC(20, 4) NOT NULL DEFAULT 0,
    stage VARCHAR(32) NOT NULL,
    bar_index INT NOT NULL,
    trade_date DATE NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_training_trades_session
ON training_trades (session_id, bar_index, stage);
```

---

## training_positions

```SQL
CREATE TABLE training_positions (
    id BIGSERIAL PRIMARY KEY,
    session_id VARCHAR(64) NOT NULL UNIQUE,
    user_id BIGINT NOT NULL,
    symbol VARCHAR(32) NOT NULL,
    total_quantity BIGINT NOT NULL DEFAULT 0,
    available_quantity BIGINT NOT NULL DEFAULT 0,
    frozen_quantity BIGINT NOT NULL DEFAULT 0,
    today_buy_quantity BIGINT NOT NULL DEFAULT 0,
    cost_amount NUMERIC(20, 4) NOT NULL DEFAULT 0,
    avg_cost_price NUMERIC(20, 4) NOT NULL DEFAULT 0,
    market_value NUMERIC(20, 4) NOT NULL DEFAULT 0,
    unrealized_pnl NUMERIC(20, 4) NOT NULL DEFAULT 0,
    realized_pnl NUMERIC(20, 4) NOT NULL DEFAULT 0,
    last_trade_date DATE,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

---

## training_snapshots

```SQL
CREATE TABLE training_snapshots (
    id BIGSERIAL PRIMARY KEY,
    snapshot_id VARCHAR(64) NOT NULL UNIQUE,
    session_id VARCHAR(64) NOT NULL,
    user_id BIGINT NOT NULL,
    bar_index INT NOT NULL,
    stage VARCHAR(32) NOT NULL,
    trade_date DATE NOT NULL,
    cash NUMERIC(20, 4) NOT NULL,
    frozen_cash NUMERIC(20, 4) NOT NULL,
    position_quantity BIGINT NOT NULL,
    available_quantity BIGINT NOT NULL,
    frozen_quantity BIGINT NOT NULL,
    market_value NUMERIC(20, 4) NOT NULL,
    total_asset NUMERIC(20, 4) NOT NULL,
    drawdown NUMERIC(20, 8) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_training_snapshots_session_cursor
ON training_snapshots (session_id, bar_index, stage);
```

---

## training_results

```SQL
CREATE TABLE training_results (
    id BIGSERIAL PRIMARY KEY,
    result_id VARCHAR(64) NOT NULL UNIQUE,
    session_id VARCHAR(64) NOT NULL UNIQUE,
    user_id BIGINT NOT NULL,
    symbol VARCHAR(32) NOT NULL,
    security_name VARCHAR(128) NOT NULL,
    market VARCHAR(32) NOT NULL,
    exchange VARCHAR(32) NOT NULL,
    start_trade_date DATE NOT NULL,
    end_trade_date DATE NOT NULL,
    initial_asset NUMERIC(20, 4) NOT NULL,
    final_asset NUMERIC(20, 4) NOT NULL,
    profit_amount NUMERIC(20, 4) NOT NULL,
    return_rate NUMERIC(20, 8) NOT NULL,
    is_win BOOLEAN NOT NULL,
    max_drawdown NUMERIC(20, 8) NOT NULL,
    trade_count BIGINT NOT NULL,
    holding_days BIGINT NOT NULL,
    profit_loss_ratio NUMERIC(20, 8),
    success_rate NUMERIC(20, 8),
    total_fee NUMERIC(20, 4) NOT NULL,
    forced_liquidation BOOLEAN NOT NULL DEFAULT false,
    bankrupt_after_completed BOOLEAN NOT NULL DEFAULT false,
    config_snapshot JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX uk_training_results_user_symbol_date
ON training_results (user_id, symbol, start_trade_date);

CREATE INDEX idx_training_results_user_completed
ON training_results (user_id, completed_at DESC);
```

---

## training_replay_bars

```SQL
CREATE TABLE training_replay_bars (
    id BIGSERIAL PRIMARY KEY,
    session_id VARCHAR(64) NOT NULL,
    user_id BIGINT NOT NULL,
    symbol VARCHAR(32) NOT NULL,
    bar_index INT NOT NULL,
    trade_date DATE NOT NULL,
    open NUMERIC(20, 4) NOT NULL,
    close NUMERIC(20, 4) NOT NULL,
    high NUMERIC(20, 4) NOT NULL,
    low NUMERIC(20, 4) NOT NULL,
    volume NUMERIC(30, 4),
    amount NUMERIC(30, 4),
    pct_change NUMERIC(20, 8),
    limit_up NUMERIC(20, 4),
    limit_down NUMERIC(20, 4),
    limit_status VARCHAR(32),
    tradable BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (session_id, bar_index)
);
```

说明：

- 存储训练区间 K 线快照，确保复盘一致
- API 未解锁阶段不返回未来数据
- 双盲模式未完成前不返回 `symbol` 和 `trade_date`

---

# 样本生成设计

## 输入

```Plain Text
user_id
mode
formula_id optional
market
exchange optional
selected_date optional
adjustment_type
bar_count
filter_config
fee_config
order_config
margin_config
```

---

## 数据长度校验

必须满足：

```Plain Text
start_date 前至少 120 根 K 线
start_date 后至少 N 根 K 线
```

Market Data Adapter 需要提供：

```Plain Text
HasEnoughBars(symbol, start_date, preload_count=120, forward_count=N)
ListEligibleTradeDates(market, exchange, forward_count=N, preload_count=120)
LoadBars(symbol, preload_start_date, end_date, adjustment_type)
GetSecurityMeta(symbol)
GetLimitInfo(symbol, trade_date)
```

---

## 指定日期模式

```Plain Text
Normalize Request
↓
Resolve selected_date
↓
Build Universe by market/exchange/filter_config
↓
Formula Service Screen(formula_id, selected_date, universe) or Random Universe
↓
Check 120 + N bars
↓
Filter trained keys(user_id + symbol + start_date)
↓
Create Opportunity Batch
↓
Create Opportunities sorted by symbol or screen score
↓
Unlock first opportunity
```

如果公式无结果，返回业务错误：

```Plain Text
NO_MATCHED_SECURITY
```

如果服务异常，返回系统错误：

```Plain Text
FORMULA_SERVICE_UNAVAILABLE
```

---

## 双盲随机模式

```Plain Text
Normalize Request
↓
List eligible trade dates
↓
Random pick date
↓
Screen or Random Universe
↓
Check 120 + N bars
↓
Filter trained keys
↓
Random pick one security
↓
Create Opportunity Batch
↓
Create one blind Opportunity
↓
Start or return Opportunity
```

随机策略：

- 优先从最近可用数据向前满足 `N` 根的日期池中随机
- 避免同一用户重复 `symbol + start_date`
- 最多重试固定次数，例如 20 次
- 重试失败返回 `NO_AVAILABLE_TRAINING_SAMPLE`

---

# 匿名数据设计

## Opportunity Response 脱敏

双盲未完成返回：

```Plain Text
opportunity_id
anonymous_name
sequence_no
status
bar_count
```

不返回：

```Plain Text
symbol
security_name
start_trade_date
end_trade_date
preload_start_date
```

---

## Session Response 脱敏

双盲未完成返回：

```Plain Text
session_id
anonymous_name
current_bar_index
current_stage
revealed_bars
account_snapshot
position
orders
trades
```

`revealed_bars` 中：

- 不返回真实 `trade_date`
- 可返回相对索引 `bar_index`
- 开盘阶段当前 bar 只返回 open
- 收盘阶段当前 bar 返回 OCHLVA

---

## Reveal Result

训练完成后，结果接口返回：

```Plain Text
symbol
security_name
start_trade_date
end_trade_date
```

---

# K 线阶段推进

## Load Revealed Bars

返回规则：

```Plain Text
历史 bar_index < current_bar_index：完整 OCHLVA
当前 OPEN_STAGE：只返回 open
当前 CLOSE_STAGE：返回完整 OCHLVA
未来 bar：不返回
```

---

## AdvanceStage

流程：

```Plain Text
Load Session For Update
↓
Validate Running
↓
Expire time-in-force orders if needed
↓
Match pending orders on current stage price
↓
Create Snapshot
↓
If OPEN_STAGE -> CLOSE_STAGE
↓
If CLOSE_STAGE -> next bar OPEN_STAGE
↓
If last bar completed -> Complete Session
```

进入新交易日时：

```Plain Text
today_buy_quantity -> available_quantity
expire DAY orders from previous trade_date
```

---

# 撮合引擎设计

## 阶段价格

```Plain Text
OPEN_STAGE price = current_bar.open
CLOSE_STAGE price = current_bar.close
```

---

## 市价单

买入：

```Plain Text
检查 tradable
检查非涨停
检查现金足够
检查整手
按阶段价格成交
扣减现金和费用
增加持仓
记录 trade
```

卖出：

```Plain Text
检查 tradable
检查非跌停
检查 available_quantity 足够
检查整手
按阶段价格成交
增加现金扣除费用
减少持仓
记录 trade
```

---

## 限价委托

一期成交条件：

```Plain Text
买入委托：limit_price >= stage_price
卖出委托：limit_price <= stage_price
```

说明：

日 K 不还原盘中路径，不用 high / low 触发委托。

---

## 费用计算

```Plain Text
buy_fee = max(amount * buy_commission_rate, min_commission) + transfer_fee
sell_fee = max(amount * sell_commission_rate, min_commission) + stamp_tax + transfer_fee
```

费用参数来自 `fee_config`。

所有费率允许为 0。

---

## 涨跌停和停牌

Market Data Adapter 返回：

```Plain Text
limit_up
limit_down
limit_status
tradable
```

枚举：

```Plain Text
limit_status: NONE / LIMIT_UP / LIMIT_DOWN / SUSPENDED
```

规则：

- `SUSPENDED`：禁止买卖
- `LIMIT_UP`：禁止买入，允许卖出
- `LIMIT_DOWN`：禁止卖出，允许买入

后端根据股票类型计算涨跌幅限制。

若无法识别 ST，则按交易所和板块默认规则计算。

---

## T+1

买入成交：

```Plain Text
total_quantity += quantity
today_buy_quantity += quantity
available_quantity 不变
```

进入下一交易日：

```Plain Text
available_quantity += today_buy_quantity
today_buy_quantity = 0
```

卖出成交：

```Plain Text
available_quantity -= quantity
total_quantity -= quantity
```

---

## 结束强平

训练结束时如果持仓大于 0：

```Plain Text
强平价格 = 最后一根 K 线 close
强平数量 = total_quantity
费用 = 卖出费用
forced_liquidation = true
```

强平不受 T+1 限制。

如果最后一根不可交易，仍按训练结算规则强制按 close 估值卖出，用于训练收口。

---

# 融资融券预留设计

## Margin Account Extension

新增字段可放入 `training_sessions.config_snapshot` 和后续独立表：

```Plain Text
margin_enabled
short_enabled
max_leverage
margin_interest_rate
short_fee_rate
maintenance_margin_ratio
warning_margin_ratio
margin_debt
short_market_value
interest_accrued
```

---

## 强平逻辑

维持担保比例：

```Plain Text
maintenance_ratio = total_asset / total_liability
```

触发：

```Plain Text
maintenance_ratio < configured_liquidation_ratio
```

强平顺序建议：

```Plain Text
先平融资持仓
再回补融券负债
再扣除利息费用
```

V1 可只保存配置，不完整实现融资融券交易。

---

# 绩效计算

## 单次收益

```Plain Text
profit_amount = final_asset - initial_asset
return_rate = profit_amount / initial_asset
is_win = profit_amount > 0
```

---

## 最大回撤

基于 `training_snapshots.total_asset` 计算：

```Plain Text
peak = max(total_asset[0..i])
drawdown_i = (peak - total_asset_i) / peak
max_drawdown = max(drawdown_i)
```

---

## 持仓天数

建议按自然训练交易日计算：

```Plain Text
持仓天数 = 有持仓数量 > 0 的不同 trade_date 数量
```

---

## 盈亏比

一买一卖形成一笔闭合交易。

```Plain Text
profit_loss_ratio = avg(profit_trade_pnl) / abs(avg(loss_trade_pnl))
```

如果无亏损闭合交易，返回 null。

---

## 成功率

```Plain Text
success_rate = profitable_closed_trades / closed_trades
```

如果无闭合交易，返回 null。

---

# 账户结算

## Complete Session

流程：

```Plain Text
Load Session For Update
↓
Cancel pending orders and release frozen assets
↓
Force liquidate remaining position
↓
Create final snapshot
↓
Calculate performance
↓
Insert training_result
↓
Update training_account
↓
Check bankrupt
↓
Publish events
↓
Mark session completed
↓
Unlock next opportunity if exists
```

---

## Bankrupt

判定：

```Plain Text
training_account.total_asset < 1000
```

破产后：

- 账户状态置为 `BANKRUPT`
- 用户不能创建新训练
- 用户可以调用重置接口
- 重置后现金和总资产恢复 100000
- 破产次数加一
- 历史训练记录保留

---

# API 设计

接口形式可以是 gRPC + Gateway HTTP。

以下为语义模型。

---

## CreateTraining

```Plain Text
POST /api/training/v1/trainings
```

Request：

```Plain Text
mode: BLIND_RANDOM / SPECIFIED_DATE
formula_id: optional
market: CN_A
exchange: optional
selected_date: optional
adjustment_type: FORWARD / BACKWARD / NONE
bar_count: 30 / 60 / 120 / 240 / custom
filter_config
fee_config
order_config
margin_config
```

Response：

```Plain Text
batch_id
opportunities[]
```

双盲机会不返回真实股票和日期。

---

## ListOpportunities

```Plain Text
GET /api/training/v1/batches/{batch_id}/opportunities
```

Response：

```Plain Text
opportunity_id
display_name
sequence_no
status
bar_count
session_id optional
```

---

## StartSession

```Plain Text
POST /api/training/v1/opportunities/{opportunity_id}/sessions
```

Response：

```Plain Text
session_id
current_stage
current_bar_index
revealed_bars
account_snapshot
position
orders
```

---

## GetSession

```Plain Text
GET /api/training/v1/sessions/{session_id}
```

返回当前训练状态、已揭示 K 线、账户、持仓、订单和交易记录。

---

## AdvanceStage

```Plain Text
POST /api/training/v1/sessions/{session_id}/advance
```

Response：

```Plain Text
session_status
current_stage
current_bar_index
revealed_bars
account_snapshot
position
new_trades
result optional
```

---

## PlaceOrder

```Plain Text
POST /api/training/v1/sessions/{session_id}/orders
```

Request：

```Plain Text
side: BUY / SELL
order_type: MARKET / LIMIT
price: optional
hand_count
time_in_force: STAGE / DAY / GTC
```

Response：

```Plain Text
order
trade optional
account_snapshot
position
```

---

## CancelOrder

```Plain Text
POST /api/training/v1/orders/{order_id}/cancel
```

Response：

```Plain Text
order
account_snapshot
position
```

---

## CompleteSession

```Plain Text
POST /api/training/v1/sessions/{session_id}/complete
```

用户主动结束训练。

后端执行强平和结算。

---

## GetResult

```Plain Text
GET /api/training/v1/sessions/{session_id}/result
```

Response：

```Plain Text
symbol
security_name
start_trade_date
end_trade_date
initial_asset
final_asset
profit_amount
return_rate
is_win
max_drawdown
trade_count
holding_days
profit_loss_ratio
success_rate
total_fee
forced_liquidation
bankrupt_after_completed
```

---

## GetReplay

```Plain Text
GET /api/training/v1/sessions/{session_id}/replay
```

Response：

```Plain Text
bars
orders
trades
snapshots
result
config_snapshot
```

仅允许用户查看自己的训练复盘。

---

## GetTrainingAccount

```Plain Text
GET /api/training/v1/account
```

Response：

```Plain Text
cash
frozen_cash
total_asset
cumulative_profit
cumulative_return
training_count
win_count
win_rate
bankrupt_count
max_drawdown
total_trade_count
avg_holding_days
profit_loss_ratio
status
```

---

## ResetTrainingAccount

```Plain Text
POST /api/training/v1/account/reset
```

仅 `BANKRUPT` 状态允许调用。

重置：

```Plain Text
cash = 100000
total_asset = 100000
frozen_cash = 0
status = ACTIVE
bankrupt_count += 1
```

历史记录不删除。

---

## ListTrainingRecords

```Plain Text
GET /api/training/v1/records?page=1&page_size=20
```

支持筛选：

```Plain Text
symbol
date_range
is_win
min_return
max_return
```

---

## GetTrainingHeatmap

```Plain Text
GET /api/training/v1/records/heatmap?limit=100
```

Response：

```Plain Text
items[]:
  unique_key = symbol + start_trade_date
  symbol
  security_name
  start_trade_date
  profit_amount
  return_rate
```

---

# 事件设计

## TrainingSessionCompleted

```Plain Text
event_id
event_type
user_id
session_id
symbol
start_trade_date
completed_at
profit_amount
return_rate
is_win
max_drawdown
trade_count
holding_days
total_fee
```

消费者：

- Ranking Service
- User/Profile Aggregation
- Notification Service

---

## TrainingAccountBankrupt

```Plain Text
event_id
user_id
account_id
total_asset
bankrupt_count_before_increment
created_at
```

---

# 排行榜聚合设计

排行榜不在 Training Service 内实时计算全局排名。

Training Service 负责：

- 生成训练完成事件
- 提供训练记录查询接口
- 提供个人训练排行查询基础数据

Ranking Service 负责：

- 消费训练完成事件
- 维护日榜 / 周榜 / 月榜
- 维护累计收益 / 胜率 / 单次收益 / 最大回撤 / 综合评分榜
- 缓存榜单快照

推荐聚合表：

```Plain Text
ranking_training_user_daily
ranking_training_user_weekly
ranking_training_user_monthly
ranking_training_snapshot
```

---

# 前端交互协议

## 训练页初始化

```Plain Text
CreateTraining
↓
ListOpportunities
↓
StartSession(first unlocked opportunity)
↓
Render KLine + Account + Trade Panel
```

---

## 用户操作

```Plain Text
PlaceOrder / CancelOrder
↓
Render order/trade/account update
↓
AdvanceStage
↓
Render next stage
```

---

## 训练完成

```Plain Text
AdvanceStage returns Completed
↓
GetResult reveals symbol/date
↓
Render result page
↓
If next opportunity unlocked, show Continue
```

---

# 权限和安全

## 用户隔离

所有接口必须校验：

```Plain Text
resource.user_id == current_user_id
```

---

## 幂等

建议支持：

- CreateTraining 使用 client_request_id 防重复创建
- PlaceOrder 使用 client_order_id 防重复下单
- AdvanceStage 对相同 session cursor 幂等保护

---

## 并发

关键写操作使用事务和行锁：

```Plain Text
SELECT ... FOR UPDATE training_sessions
SELECT ... FOR UPDATE training_accounts
```

同一 session 的操作串行执行。

---

# 缓存设计

可缓存：

- 训练前 120 + N 根 K 线快照
- 股票元信息
- 涨跌停规则
- 用户训练账户摘要

不可只依赖缓存：

- 订单状态
- 账户结算
- 训练结果

---

# 错误码

```Plain Text
NO_MATCHED_SECURITY
NO_AVAILABLE_TRAINING_SAMPLE
INSUFFICIENT_BARS
FORMULA_SERVICE_UNAVAILABLE
MARKET_DATA_UNAVAILABLE
ACCOUNT_BANKRUPT
SESSION_NOT_RUNNING
OPPORTUNITY_LOCKED
INVALID_STAGE
FUTURE_BAR_FORBIDDEN
INSUFFICIENT_CASH
INSUFFICIENT_POSITION
INVALID_HAND_COUNT
INVALID_PRICE_TICK
TRADE_SUSPENDED
LIMIT_UP_CANNOT_BUY
LIMIT_DOWN_CANNOT_SELL
ORDER_NOT_CANCELLABLE
DUPLICATE_TRAINING_SAMPLE
```

---

# 测试策略

## 单元测试

- 手续费计算
- T+1 可卖数量
- 市价成交
- 限价委托成交
- 委托冻结和撤单释放
- 涨跌停限制
- 训练结束强平
- 最大回撤计算
- 胜率和盈亏比计算
- 匿名响应脱敏

---

## 集成测试

- 创建双盲训练
- 创建指定日期多机会训练
- 公式无结果提示
- 数据不足过滤
- 完整训练流程
- 主动结束训练
- 破产和重置
- 复盘数据还原

---

## 边界测试

- 现金刚好不足支付手续费
- 委托价格不是 0.01 的整数倍
- 最后一根 K 线仍有持仓
- 最后一根 K 线停牌
- 重复创建同一训练机会
- 并发点击下一阶段
- 并发下单和撤单

---

# 版本规划

## V1

实现：

- Training Service 基础模块
- 长期训练账户
- 双盲随机训练
- 指定日期训练
- 单股票训练会话
- 多机会顺序解锁
- 开盘 / 收盘两阶段 K 线
- 市价单和限价委托
- T+1
- 整手交易
- 涨跌停 / 停牌限制
- 手续费配置
- 强平结算
- 训练记录和复盘
- 用户主页训练统计接口

---

## V2

实现：

- 止盈止损触发
- 个人训练排行榜
- 热力图优化
- 更多指标配置
- 更完整的训练记录筛选
- 前端指标与后端指标接口协同

---

## V3

实现：

- 融资融券完整交易
- 强平风控完整实现
- 市场排行榜
- 反作弊
- 多市场交易规则扩展
- 公式信号叠加

