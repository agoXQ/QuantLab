# 回测与策略模拟盘联合核查 · 2026-12-30

**直接结论**　T02 版本 92 的首要问题是模拟盘拒绝指数引用，公式中没有 FILTER。单独改 FILTER 无法修复这次预览。新规则可以消除 FILTER 自身对上市日起行情的要求。全市场历史缺口只应影响确实依赖那些日期的运行。

## 三条执行路径

| 路径 | 已核实行为 | 交付前仍需验证 |
|---|---|---|
| 现网回测服务 3172430 | 此前只读核对 backtest 摘要 08ca9fa4…，与 12 月 28 日交付记录相符。回测加载引用，模拟盘在 forward.go 的 Prepare 阶段拒绝含引用的策略，报错合并为版本、日期、金额 | 不能靠改日期、重跑回测或删除策略中的指数条件解决。核实发布时实际运行版本 |
| [模拟盘一致性候选](../align-forward-backtest-execution/test-report.md) 76201bf / 41aabd9 | 已实现 INDEX_CLOSE、SECURITY、按有限窗口取数、缺数恢复、错误分类和删除过滤。候选记录 390 项通过、13 项未执行。旧测试要求 FILTER 使用上市起点 | 复用已有能力，重验新口径和真实策略。原绑定后端工作树已缺失，保留的 Git 提交可读，未提交部分未知。恢复时需先核实来源 |
| [公式回测候选](../expand-formula-backtest-coverage/test-report.md) c2bede82 / 3a15b44d | 预检覆盖实际依赖、部分早期行情补充、退市和资金规则。原 168 项按 94 静态、28 状态、6 快照、40 暂缓分类。此分支没有引入上行的模拟盘开户修复 | 逐类比较两端输入，不能把旧模拟盘的通过结果外推至扩展后的目录。原版授权仅覆盖原制品，未见本次整合版上线回执 |

本轮只读核查源码、旧报告、前序排查记录。在 23:01:54 读取策略 78 的版本后，23:02–23:03 连续 12 次预览返回 400，阶段日志显示分析失败。访问顺序与版本 92 的 INDEX_CLOSE('000300') 相符，日志没有每次请求的完整版本字段。[回测 258](https://quantlab.wang/backtests/258) 成功可作对照，不能替代模拟盘验收。

## 按影响安排待办

| 顺序 | 路径和未解决问题 | 可验收结果 |
|---|---|---|
| P0 本次 | 新运行的依赖分析和预检仍要求 FILTER 上市前史 | 对照 PRD AC-01 至 04。预热只服务输入，指标所需早期数据保留，内外嵌套不串用 |
| P0 本次 | 分段回放、同日重复计算、服务重启可能丢失或重复推进冷却 | 对照 AC-05。验证补数、失败回滚、重启和不同账户相互独立，连续结果逐日一致 |
| P0 本次 | 旧测试及历史快照按旧规则。新建、复现与恢复容易混淆 | 对照 AC-07。旧口径回放保留，用户能区分新建结果，不复用旧预览、错误缓存或旧审批 |
| P0 联合验证 | 第一条分支的模拟盘依赖判断与第二条分支的公式目录尚未统一 | 对照 AC-06。先跑 T02 原版与附加 FILTER 的隔离样例，再跑跨股、宽度分仓、缺行情补齐、退市和资金不足。核验预览、首次决策、次日成交、持仓及净值。冻结条件相同才比较结果 |
| P0 独立阻塞 | 跨年交易日历。此前生产查询最后日期为 2026-12-30，两个版本的备用逻辑都止于 2026 年，预览需要首次收盘及下一交易日开盘 | 单独补齐可信日历、滚动更新与覆盖告警。验证年末、休市顺延和中间缺日。未确认日历时保留输入，给出明确原因。此项发生在分析之后 |
| P1 数据更正 | 截至 12 月 25 日的 250 日样本中，688005.SH 2026-01-16 的时段记录为 09:30-09:30。[公告](https://static.cninfo.com.cn/finalpage/2026-01-16/1224936821.PDF)证明全天停牌 | 复核最新批次后为这条记录单独增加有来源的修订，保留原版本。复测前收估值、停牌不可成交、复牌及窗口边界。仅影响包含该日及该证券的相关运行 |
| 已排除 P2 | 12 月 28 日隔离核验样本尚有 692 只股票共 8,478 个证券日待确认，均在 2008 年以前，含 97 条缺连续前收。非当前生产实测总数 | 不安排补采。保留确需这些数据的 X 或其他指标的检查。不得为放行自动删股、补零或跳过真缺口 |
| 发布前 | 普通与全历史两组仍共用同一后端及总开关，历史版本有不同发布约束 | 明确真实落点、需求依赖和适用版本。若分批交付，复核隔离与存量账户恢复。普通运行没有全历史依赖，不代表已具备独立生产开关 |

2026-12-30 范围更新。用户选择 P0、P1，含错误分类、删除过滤、日历和单条停牌更正。上表 P2 为历史调查记录，本轮不处理，不设为发布条件。未授权生产操作。

## 两套候选的衔接点

- 根据 [公式扩展 AC-05](../expand-formula-backtest-coverage/specs/formula-backtest-coverage/spec.md)，“递推与事件”要求换起点后重叠日仍一致。对新运行单列 FILTER 例外，保留 EMA 等其他函数原约束。同一运行继续计算仍须一致。[模拟盘 AC-5](../align-forward-backtest-execution/specs/strategy-forward-tracking/spec.md) 对比时新增相同起算日和运行口径条件。旧版决定只保留为历史。
- 共享后端基线 62e4835。两候选共同改动 6 个文件。临时目录对 Git 提交逐文件三方比较，app/backtest/internal/svc/replay_snapshot.go 有 3 处文本冲突，涉及执行依赖分析、上市身份、首日验证与补充行情。其余 5 个文件为 backtestjob.go、replay_pg_test.go、evaluator.go、section.go、coverage.go，仍须验证行为。模拟盘与本地 origin/dev 0add5fac 独立比较时同一文件另有 1 处冲突，两次计数不可相加。未实际合并。
- 共享前端基线 0db737b。两候选直接改动的文件无交集。模拟盘与本地 origin/dev 926455a 都改动 src/pages/StrategyList.tsx，三方文本比较无冲突。需回归版本选择、删除、旧入口、错误定位、口径说明与重试。主目录存在并行修改，以上仅比较提交。
- 两个旧需求均为 retained-v1，新需求为 retained-v2。按各自有效规则处理旧版交付依赖，不自动迁移。新改动不得被先于它开发、后于它合入的旧代码覆盖。若旧版先交付，按落地版本重新验证，历史测试和授权不外推。

## 实现和证据索引

| 版本 | 路径及核查点 |
|---|---|
| 3172430、76201bf、c2bede82 | app/formula/infrastructure/indicators/tdx_daily_signals.go 的 tdxFilter 已有冷却与零周期逻辑。evaluator/function.go 使用 FilterCursor，能复用一次回放内相同输入前缀。不能据此推断跨日持久恢复 |
| 76201bf | app/backtest/internal/svc/forward.go 的 Prepare 与 loadDays，forward_inputs.go 的按日加载，replay_snapshot.go 的 executionRequirements。application/backtest/forward.go 的 ForwardState 保留持仓等信息，未见独立过滤进度。旧方式依赖历史重算 |
| c2bede82 | app/formula/domain/function/tdx_daily_state.go 的 ReplayHistory、research/dependencies.go、application/formula/lookback.go、infrastructure/evaluator/references.go 及 app/backtest/internal/svc/replay_snapshot.go。仅改一个函数名单不足以统一所有入口 |
| 旧用例 | TestFrozenFilter 检查同一运行续算，需另测真正的新起点。TestForwardHistoryExchange 和 TestForwardBatchRank 仍断言上市历史提示或旧起点。保留旧版回归，新增新口径断言。TestForwardCalendarTail 未证明跨年成功 |

本次未对业务服务运行新版本测试，没有新候选或发布操作。实测入口、性能和存量兼容性须在开发后验证。
