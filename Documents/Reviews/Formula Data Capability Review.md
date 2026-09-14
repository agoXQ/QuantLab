# 公式服务对外能力与裸 K 线数据适配审查

后续状态：已按用户确认的 OHLCV 与成交额数据完成代码层下架，最新开放范围见同目录 `Formula OHLCV Release Surface.md`。以下保留为下架前的审查证据。

审查日期：2026-09-14。范围：QuantLab 公式服务、行情读取适配器、回测调用链及 QuantLab-FE 编辑器/示例。基于当前工作区代码和本地合成数据探针，没有查询生产数据库，也没有修改生产功能。

## 结论与边界

当前对外函数目录有 **36 个函数**，语法层有 **16 个基础变量及 5 个行情缩写**。注册和编译通过不表示有数据，也不表示算法符合用户对指标的预期。需要按数据条件与实现成熟度共同控制开放范围。

本文按“裸 K 线 = 未复权 OHLC，可能含成交量、成交额；尚无财务、估值、股本和复权因子”分析。用户没有确认 K 线周期，因此分钟能力按条件判断：如果只有日线，就不能开放分钟公式；已有分钟数据时还需验证对应周期覆盖。未假定生产库中实际存在或不存在任何表或记录。

```mermaid
flowchart LR
    A[编辑器函数目录与示例] --> B[语法校验与编译]
    B --> C[推导并裁剪历史长度]
    C --> D[读取指定周期 K 线及所需财务数据]
    D --> E[逐股票计算指标和条件]
    E --> F[筛选结果或数值]
    F --> G[HTTP 输出及回测信号]
```

缺数据检查目前没有成为明确的准入步骤；例如缺 PE 会被当成 NaN，比较变为 false，界面很容易表现为“没有符合条件的股票”。

## 当前对外目录

目录入口为 `GET /api/v1/formulas/functions`，网关调用公式服务 ListFunctions，返回静态注册表全部内容。执行入口为 `/evaluate`、`/screen`；前端补全和参考面板使用函数目录及静态变量列表。`/validate`、`/compile` 做语法和类型检查，不验证数据覆盖。

| 类别 | 对外函数 | 裸 K 线数据是否足够及当前限制 |
| --- | --- | --- |
| 均线与统计 | MA、EMA、SMA、WMA、STD | 单价格序列足够；EMA/SMA 有递推历史与初始化限制 |
| 技术指标 | MACD、RSI、ROC、KDJ、BOLL、ATR、CCI、WR、OBV | CCI/WR 需要 H/L/C；OBV 还需真实成交量；KDJ/ATR、OBV 及递推指标存在下述实现问题 |
| 数学和统计 | ABS、MAX、MIN、SUM、AVG、COUNT | 数据取决于输入；COUNT 的复合逻辑输入存在问题 |
| 时序 | REF、HHV、LLV、HHVBARS、LLVBARS、BARSLAST | 历史 K 线足够；BARSLAST 只知道已加载历史中的最近事件，复合逻辑输入同样受影响 |
| 多周期 | TF、LAST_TF、ANY_TF、EVERY_TF | 必须有指定周期 K 线；不能由日线反推出分钟 K 线 |
| 信号 | CROSS、CROSSDOWN、LONGCROSS、EVERY、EXIST、FILTER | 基础价格信号有足够数据；EVERY/EXIST 等复合逻辑输入、FILTER 状态截断需修复 |

函数的可用性必须检查整个表达式：`MA(CLOSE,20)` 的输入来自 K 线，不代表 `MA(PE,20)` 可用；PE 本身还是标量而不是历史估值序列。

| 基础变量 | 数量 | 数据依赖/处理建议 |
| --- | ---: | --- |
| OPEN、HIGH、LOW、CLOSE | 4 | OHLC 足够，可开放；O/H/L/C 是相应缩写 |
| VOL、AMOUNT | 2 | 仅在确实有成交量/成交额时开放；V 是 VOL 缩写，不能把默认 0 当成数据已齐全 |
| PE、PB、PS | 3 | 估值因子或基本面数据；只有裸 K 线时禁用 |
| ROE、ROA、EPS、RevenueGrowth、ProfitGrowth | 5 | 财报及可比较的历史财报；只有裸 K 线时禁用 |
| MarketCap、FloatMarketCap | 2 | 股本/流通股本及价格或上游市值；只有裸 K 线时禁用，当前生产读取路径也没有输出这两个字段 |

### 内部实现不等于已对外提供

指标计算库还注册了 **9 个未进入公开函数注册表的名字**：

`MACD_DIF`、`MACD_DEA`、`MACD_HIST`、`KDJ_K`、`KDJ_D`、`KDJ_J`、`BOLL_MID`、`BOLL_UP`、`BOLL_DOWN`。

通过正式编译链调用其中代表项 MACD_DIF、KDJ_K、BOLL_UP，均得到 unknown function。因此目前不能把这些列为已支持函数。公开别名 `MACD` 返回 DIF，`BOLL` 返回中轨，`KDJ` 返回 K 线，均不是一次返回全套指标线。

财务读取适配器出现的 PE_TTM、PS_TTM、TURNOVER、DIV_YIELD 也没有进入变量注册表。TR 未注册。VOLUME 虽有内部读取分支，正式变量校验仍不接受；应使用 VOL/V。

## 应暂缓开放的能力与证据

### 1. 财务、估值和市值：数据不足，并且缺失被静默处理

PE/PB/PS 读取 `factor_data`；ROE/ROA/EPS/增长率读取 `financial_statement`。只有 K 线无法得到这些基本面。MarketCap/FloatMarketCap 虽然可以通过校验，但 factorNames 不查询它们，deriveStatementMetrics 也不生成它们；只补普通财报仍不能让这两个变量生效。

本地无财务数据探针：

- `PE < 20` → 无命中；`ROE > 15 AND PE < 20` → 无命中，均没有缺数据错误。
- `NOT (PE < 20)` → 数值 1。缺失先变成 false，再被 NOT 翻转为 true，已不只是漏选风险。
- 真实 HTTP handler 上，裸 `ROE` → HTTP 200、空响应体；`ROE > 15` → HTTP 200，FILTER 响应未包含命中项。NaN 数值直接进入 JSON 输出，未做显式缺失值转换。

建议：在表达式执行入口拒绝不可满足的数据依赖，并返回缺少哪些字段；不应仅在前端隐藏，也不应把缺数据解释为策略不命中。数值缺失应输出明确的状态或 null。

后续接入财务数据前还需修正历史时点：Tushare 写入使用 end_date 作为 ReportDate，查询只约束 report_date <= asOf，没有公告日期过滤。用于历史回测有前视数据风险；增长率用最近两条记录对比，也未确保是同期口径。代码证据是风险定位，并非生产数据泄漏的实测证明。

### 2. 分钟公式：周期缺失，采集链也未覆盖

`TF/LAST_TF/ANY_TF/EVERY_TF` 从数据端口读取指定周期；RepositoryDataPort 直接按 period 查询，不会自动把日线转换成分钟线，也未在这个读取路径按需聚合周月线。

当前配置的 Tushare provider 的 apiNameForPeriod 只映射 day/week/month，其余周期返回 unsupported period。枚举和执行器接受分钟周期，不代表当前采集链已有分钟数据。

只有日线的合成数据上，`ANY_TF("5m", C > O)` 返回无命中，而不是“缺 5m 数据”。应按数据周期能力禁用分钟示例；若实际已有其他来源的分钟数据，需重新验证，不必永久删除多周期函数。

### 3. KDJ、ATR：当前是近似算法，不能当作完整 OHLC 指标宣传

KDJ 的签名只有一个价格序列，实际以同一序列的滚动最大/最小值计算 RSV，没有消费真实 HIGH/LOW。ATR 实际计算 `MA(ABS(价格差),n)`，未消费真实 HIGH/LOW；注释所说 TR 也不是可用的 DSL 变量。

构造 30 根 K 线，O=C=10、H=15、L=5：`KDJ(C,9,3,3)` 输出 NaN，`ATR(C,14)` 输出 0，尽管每天 H-L 都是 10。这里的问题是实现，而非 OHLC 数据不足。

建议：暂时从标准指标目录和风险控制示例移除，或明确标为近似实验功能；补全 OHLC 输入与基准对比后再恢复。直接套用 `ATR(TR,n)` 不能修复现有函数内部再次求价格差的行为。

### 4. OBV、FILTER：历史裁剪改变累计状态

inferLookback 将 OBV 推导成 1 根历史需求；回测 replayDataPort 和 InMemory 保留 lookback+1，因此实际只计算最近两根。数据库适配器虽然有最少 60 根请求限制及日期范围 padding，也仍是固定短窗口而非完整累计历史，不能把下面的两根结果直接当作数据库路径的精确结果。

30 根递增收盘价、每根成交量 100 的探针：

- 应用服务 `OBV(C,V)` → 100；同执行器使用请求的完整 30 根历史 → 2900；记录到应用实际请求 lookback=1。
- 29 根连续满足条件的 K 线：应用服务 `FILTER(C > 0,3)` → 无信号；完整历史执行 → 有信号。裁剪使冷却期从窗口开头重新启动。

建议：这两项在回测上暂缓开放，修复累计/状态型函数的历史依赖管理后恢复。OBV 还必须确认真实 VOL 存在。

### 5. 递推指标：有数据，但历史与初始化策略需要校准

EMA/SMA/MACD/RSI 的输出依赖历史状态，不能简单把函数周期作为完整历史上限。当前应用层即使收到更大的 LookbackBars，也可能将其缩小。

30 根收盘价、第一根 1000、其余 10 的探针：`EMA(C,20)` 应用服务输出 10，实际使用请求的完整 30 根历史计算输出约 28.19484。两者初始化历史不同。这证明结果依赖裁剪策略，不表示外部行情软件一定应采用这里的 30 根初值。

建议：在定义预热规则、种子和可接受误差前标为“待校准”，尤其不能承诺和其他行情软件或回测/筛选路径一致。此问题来自此前已存在的历史推导逻辑，本轮审查没有修改该逻辑。

### 6. 条件函数内的 AND/OR/NOT：历史布尔序列被压成当前值

logicalCombine 和 NOT 直接用 asBool() 处理输入，序列只取最后一个值。顶层当天筛选可以使用这种语义，但嵌套于 COUNT/EVERY/EXIST/BARSLAST/FILTER 或 ANY_TF/EVERY_TF 时，历史逐根条件已经丢失。

探针最后三根中两根收阳、三根 VOL 都大于 0：

- `COUNT(C > O,3)` → 2。
- `COUNT(C > O AND V > 0,3)` → NaN，完整历史执行也一样，排除了历史长度因素。

建议：修复逐元素布尔逻辑前，至少拒绝这些历史条件函数内部的复合逻辑表达式。不能把整个 AND/OR/NOT 一概禁止，因为顶层日截面条件与历史条件的需求不同。

## 未复权价格的单独限制

裸 OHLC 可以做技术计算，但不能保证除权除息前后的价格连续性。公式配置默认为 pre；Tushare 因子拉取失败被忽略且初始 AdjFactor=1，adjuster 又把 0 当 1，因此“配置前复权”不证明数据真的已复权。

缺因子时应明确标注“未复权”，不得让跨除权日的涨跌或交叉信号被误解为普通市场价格变化。这不是要求把全部技术函数下线，而是数据口径必须透明。

## 前端需要同步收紧的入口

- 服务端六个内置示例中，三个分钟示例和一个“高 ROE 低估值”示例在仅日线裸 K 线条件下不可作为可执行示例；均线金叉、跌破趋势两项可保留。
- 前端 DslReferencePanel 的兜底示例全部是分钟公式，后端示例不可用时仍会继续展示。
- FormulaScreener 默认表达式为 `ROE > 15 AND PE < 20`，与裸 K 线部署条件不匹配。
- 本地公式种子包含“高 ROE 低估值”（还包含 MarketCap）和“ROE×增长排序”；ruleTypes 中还有 `ATR(CLOSE,14) / CLOSE > 0.03` 风控示例。
- BUILTIN_VARIABLES 把所有财务、市值字段提供给编辑器补全，没有数据能力标记。

## 建议开放顺序

1. 第一批提供价格基础能力：OHLC、MA/WMA/STD、ROC、CCI/WR、BOLL 中轨、数学计算、REF/HHV/LLV/HHVBARS/LLVBARS、基础交叉信号。明确价格口径、历史覆盖和参数限制，不承诺完全兼容第三方 DSL。LONGCROSS 当前文档与实现描述的是持续站上行为，应明确该项目语义再开放。
2. COUNT/EVERY/EXIST/BARSLAST 仅开放已验证的简单序列条件；先修复复合逻辑再放开嵌套组合。BARSLAST 无事件时只能表示已加载历史中未找到。
3. KDJ/ATR、OBV/FILTER、递推初始化问题作为算法修复批次；不能靠补数据解决。
4. 财务/估值/市值与分钟功能作为数据接入批次，接入后检查公告时点、周期覆盖、数值口径与查询实现，再解除限制。
5. 最终由服务端统一输出函数与变量的状态、所需字段/周期、限制原因，编辑器、校验、执行和示例共用它；执行前检查 AST 依赖，避免绕过前端调用不支持的能力。

## 主要证据位置

- `app/gateway/interfaces/handler/formulas.go`：公开路由、函数/示例目录及执行代理。
- `app/formula/infrastructure/function/registry.go` 与 `infrastructure/variable/registry.go`：36 个函数、16 个变量及别名。
- `app/formula/infrastructure/indicators/registry.go`：内部多线指标、公开别名对应的真实返回线。
- `app/formula/infrastructure/dataport/repository_financials.go`：财务字段读取与未实现的市值映射。
- `app/formula/infrastructure/evaluator/evaluator.go`、`binary.go`、`timeframe.go`：缺失值、布尔序列和多周期路径。
- `app/formula/infrastructure/indicators/kdj_boll.go`、`momentum.go`、`signal.go`：近似指标与累计状态。
- `app/formula/application/formula/lookback.go`、`evaluator_service.go` 及 `app/backtest/infrastructure/strategy/formula_executor.go`：历史推导、裁剪及回测加载。
- `app/formula/interfaces/http/handler.go`：NaN 输出未转换。
- `app/market/infrastructure/provider/tushare/bars.go`、`financial.go`、`infrastructure/postgres/financial_repository.go`、`infrastructure/adjustment/forward.go`：周期采集、财报时点与复权回退。
- 前端 `src/components/DslReferencePanel.tsx`、`src/dsl/language.ts`、`src/dsl/ruleTypes.ts`、`src/store/formula.ts`、`src/pages/FormulaScreener.tsx`。

验证使用本地临时探针 `go test /tmp/quantlab-formula-audit/audit_test.go -v`，接入真实编译器、执行器、InMemory 数据端口和 HTTP handler，记录以上具体输出。该探针用于诊断观察，不是断言当前算法正确的回归测试；未连接生产环境。
