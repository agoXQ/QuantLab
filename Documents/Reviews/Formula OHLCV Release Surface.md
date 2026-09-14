# 公式服务 OHLCV 开放范围

2026-09-14：根据现有数据包含开盘、收盘、最高、最低、成交量、成交额的确认，收紧公式服务对外能力。代码已修改并完成本地验证，未部署到服务器。

## 保留的能力

基础变量：OPEN、HIGH、LOW、CLOSE、VOL、AMOUNT，以及 O/H/L/C/V 缩写。

36 个函数：MACD_DIF、MACD_DEA、MACD_HIST、BOLL_MID、BOLL_UP、BOLL_DOWN、TR、ATR、EMA、SMA、MACD、RSI、MA、WMA、STD、ROC、BOLL、CCI、WR、ABS、MAX、MIN、SUM、AVG、COUNT、REF、HHV、LLV、HHVBARS、LLVBARS、BARSLAST、CROSS、CROSSDOWN、LONGCROSS、EVERY、EXIST。

BOLL 仍按现有实现返回中轨。LONGCROSS 保留项目当前定义。基础功能的字段覆盖不等于价格已复权，当前改动不改变复权口径。

## 暂时下架

- 尚待算法或历史初始化验证：KDJ、OBV、FILTER。
- 周期数据尚未确认且当前采集链未覆盖分钟数据：TF、LAST_TF、ANY_TF、EVERY_TF。
- 缺少数据支持：PE、PB、PS、ROE、ROA、EPS、RevenueGrowth、ProfitGrowth、MarketCap、FloatMarketCap。


`COUNT(C > O AND V > 0,3)`、局部变量条件、EVERY/EXIST 内部组合和 REF 历史条件引用均已开放。内部算法和完整语法注册保留，便于以后修复与重新开放，但生产 Formula 服务和 Backtest 内置公式栈均使用相同的公开能力限制。

## 递推指标恢复

EMA、SMA、MACD、RSI 已恢复。递推计算保留调用方指定的历史窗口，不再错误地按指标周期裁短；计算器统一截取最多 LookbackBars + 1 根，避免数据库预取与回测回放产生不同的初始化输入。默认公式窗口为 250，回测默认 60；需要对比时应显式使用相同历史窗口、行情和复权口径。不同窗口仍可能产生不同结果，当前未改成全历史累计计算，以控制小服务器资源占用。

- EMA：连续 period 个有效值的均值作为种子，随后按 2/(period+1) 递推。
- SMA(series, period, weight=1)：首个有效值作为种子，支持第三个权重参数，要求 1 <= weight <= period。
- MACD：沿用公开接口返回 DIF（快 EMA 减慢 EMA），不是柱状图。内部 DEA/HIST 的前置预热也已修复，现已开放 MACD_DIF、MACD_DEA、MACD_HIST，其中 HIST = 2 × (DIF − DEA)。
- RSI：用 period 个有效价格变化初始化，随后使用 Wilder 平滑；平盘为 50，仅上涨为 100，仅下跌为 0。
- 缺失或非有限输入重置递推状态，之后重新预热；HTTP 数值结果无效时返回 null，前端显示“数据不足”。
- 持久编译及校验缓存升级为 v2，避免旧参数校验缓存影响 SMA 第三个参数。

新增回归覆盖历史窗口保留、数据库额外预取、嵌套/局部变量、预热与缺失后恢复、MACD 信号线启动。

## 生效路径

- 后端：函数列表、详情、Validate、Compile、GetAST、Evaluate/Screen、回测中的公式执行均受限。
- 限制位于持久缓存外层，使用原始表达式检查，旧的有效校验或编译缓存不能绕过下架。
- 公式库：创建、修改、发布会校验；不可用旧条目从列表中隐藏，其他用户通过 ID 读取已下架公共公式也被拒绝。原记录未删除，所有者仍可通过详情接口读取后修正，修正后重新进入可用列表。
- 列表过滤发生在原有查询分页之后，因此旧条目较多时单页可能少于请求数量。
- 前端：移除财务/市值补全和分钟兜底示例；默认筛选与本地种子改为价量公式；可用列表过滤历史本地条目。前端过滤仅用于展示，服务端校验负责最终判断。
- 公式工坊保存前必须通过服务端校验；服务端返回 4xx 拒绝时不再降级保存为本地可用公式。
- 既有策略文本与历史回测报告未被删除或重写；重新执行涉及已下架能力的策略会收到明确错误。

## 验证

- `go test ./app/formula/... ./app/backtest/... ./app/gateway/...` 通过；依赖额外数据库环境的测试仍按原规则跳过。
- 新增用例覆盖：全部下架函数和变量、旧缓存绕过、局部变量间接组合、合法 OHLCV 输入、HTTP 执行拒绝、回测实际装配、旧记录保留与修复、发布及公共详情限制。
- 前端 `npm run test:formula` 通过，覆盖本地/缓存条目过滤与合法示例。
- 前端 `npm run build` 通过。

部署时需要更新 **formula、backtest、gateway 和前端静态产物**。gateway 的内置示例也随编译更新。没有执行生产数据库删除、迁移或线上重启；纯内部注册表测试仍验证完整语法，不能据此判断某函数已经重新对外开放。

主要实现：`app/formula/application/formula/ohlcv_service.go`、`ohlcv_library.go`，两个服务的 `internal/svc/servicecontext.go`，以及前端 `src/dsl/availability.ts`。恢复能力时同步调整后端开放表、前端展示过滤、示例及回归用例。

## 新增技术指标

- BOLL_MID/BOLL_UP/BOLL_DOWN(series,n,k)：沿用样本标准差（分母 n−1），上/下轨为均值 ± k × 标准差；原 BOLL 保持返回中轨。
- TR(H,L,C)：max(H−L, abs(H−前收盘), abs(L−前收盘))，第一根缺少前收盘时返回未知。
- ATR(H,L,C,n)：前 n 个连续有效 TR 均值初始化，其后按 Wilder 系数 1/n 平滑；缺失后重新预热。旧 ATR(C,n) 近似写法不再接受。
- ATR 保留调用方的历史窗口，TR 显式计入前一根行情；缓存命名空间升级 v3。
- 回归覆盖三线数值、跳空、ATR 初始化与 Wilder 递推、预取窗口一致性、公开编译与回测入口。

## 历史组合条件修复

- AND/OR/NOT 按每根 K 线计算，直到最终筛选时才取当前值；支持嵌套、局部变量和常量条件广播。
- NOT 缺失值仍为未知。三值逻辑中 false AND 未知为 false，true OR 未知为 true，其余不能确定的组合保持未知。
- COUNT 在窗口未满或存在未知条件时返回未知，避免把未知计成零后再取反误选；EVERY 有已知 false 即为 false，EXIST 有已知 true 即为 true，其他含未知的窗口仍保持未知。
- 顶层 NOT 正确产生筛选计划；最终未知条件不选中股票。COUNT/EVERY/EXIST 采用滑动统计，时间复杂度 O(行情根数)。
- 允许条件序列传入历史引用及序列函数，修复 REF 的类型校验；前端解除历史组合展示限制。旧缓存升级 v4，避免复用原先的拒绝结果或错误计划。
- 测试覆盖逐根计数、OR/NOT、局部变量、常量、预热缺失、实际 HTTP 和回测公式栈。
