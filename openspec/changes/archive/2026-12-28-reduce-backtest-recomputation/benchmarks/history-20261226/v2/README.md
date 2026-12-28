# V2 双均线固定内存夹具

D9、D15 固定模拟行情，与三组真实历史数据库服务测试独立。每轮 3,000 只、120 日，2024-01-01 至 2024-04-29，两个版本均使用原生执行器，解释开启。所有请求使用独立内存仓储，连续冷进程及同进程热执行都保留在原始记录中。该组没有数据库，所以未计 PostgreSQL 的 CPU 时间或内存。

## 环境与复算

测试端为候选独立导出 run 7，构建端为 run 8。基线使用 62e4835 对应的独立归档，候选使用 0e16491。Go 1.25.0 darwin/arm64，10 核，GOMAXPROCS=6，GOGC=100，GOMEMLIMIT=2600MiB。两份可执行文件均在导出树外使用 go test -c -vet=off -tags=replaybench -overlay 构建。原输出保留在 /private/tmp/ql-history-20261226/v2 下。已核对构建前后各自锁文件。两侧观察流程一致，基线以窗口版同一测试夹具覆盖测试入口，从先前的 baseline-observers.diff 取两段纯计数器变更，读取原生完整序列执行过程。没有关闭或替换发行版的公式行为。

前置构建尝试中，系统默认 Go 为 1.23.3、缓存沙箱权限不足、旧树被覆盖的计数器包不存在实体目录而导致默认 vet 无法切换目录，分别见 build.log、build2.log、build3.log。最终指定 Go 1.25.0，获准访问 Go 缓存，双侧单独构建测试程序时均禁用自动 vet，见 build4.log。这些编译尝试没有运行压力样本。代码静态检查另由主任务记录。

## 实测

| 组别 | 执行中位数，毫秒 | 新旧比 | 组内最大 RSS，MiB | 新旧比 |
|---|---:|---:|---:|---:|
| 冷态 5 对 | 1,815.30 → 246.07 | 13.56% | 404.17 → 285.75 | 70.70% |
| 热态 5 对 | 1,713.23 → 232.05 | 13.54% | 456.03 → 314.20 | 68.90% |

冷、热各 5 对交替 AB、BA、AB、BA、AB，另两次完整预热。冷态 10 个独立进程，热态每版独立同一进程各执行 6 次，预热分别 1,811.75 和 226.18 毫秒，均计入第一轮。每一次的内存高水位都用 getrusage(RUSAGE_SELF).Maxrss 测量，运行于 Darwin 时直接取字节。主计时区间为 Run 调用含报告生成。监控器在收到真实策略信号时记录业务日、公式名、有序股票、方向及未舍入得分，原始信号收集含复制、加锁在内，每个版本的各组中位耗时为 0.58–0.75 毫秒，已算入执行区间。其他内部计数器成本随运行一起计算，未单独估算。执行后另行计算摘要，单组中位耗时 38–42 毫秒，不计入 Run，进程 RSS 仍包括这部分。没有减去任何观察开销。

22 次执行每轮 163 次求值、220,720 条有序信号、108 个订单、87 笔成交、120 份逐日组合及 120 份解释。按固定夹具中的真实顺序，对所有信号、含交易关联在内的订单与成交、每日资产和持仓、解释和报告、来源及比较证明分别进行无手工舍入的 JSON 流式摘要。信号与业务轨迹独立对照，综合摘要还与上一次固定夹具输出一致。每次执行的来源、信号、轨迹、综合摘要与所有业务数量均一致，没有失败、丢单或超时。完整序列版 MA 点数 32,934,000，候选 714,000。行情转换 16,728,000 → 0。累计分配中位数 5.189 → 0.339 GiB，与最大 RSS 口径不同。

本组冷态耗时、热态耗时、两组最大 RSS 均在 D9 上限内。仅用于独立 V2 对照，不能据此判定其他三组、真实历史服务性能、数据库负载或整体 AC-3.1。未进行生产变更。

## 证据

- [预期](expected.md)、[执行计划](plan.json)、[资源](resources.json)、[监控器](observer.json)。运行前独立确认计划摘要 `2c1300e411eda6a41e1f35e7fe8d28850ce41fd5714155be44aa93b415b6064c`，输入摘要采用 [native-v2.jsonl](../../native-v2.jsonl) 第一条。
- [基线清单](base-artifact.json)、[候选清单](candidate-artifact.json)、[基线观察差异](native-metrics.diff)。两版使用导出目录作为只读构建输入，Go overlay 和二进制制品写入独立临时目录。若复制记录至证据目录，可以保留 overlay 内容或用 build.py 和原始导出重新生成，不能用后来重建的摘要覆盖本次测量清单。
- [全部原始记录](raw.jsonl)、[配对输入](pairs.jsonl)、[原始运行输出](execute.log)、[汇总](summary.json)、[复验输出](verified.txt)。保存摘要及序列计数，临时内存中的业务切片在每轮工作结束后释放，不保留逐条完整内容。证据中不含合成以外的真实用户行情。

## 命令

构建在新的临时工作区执行，使用输入目录的完整路径。以下原始命令中的旧产物仅供追溯。新执行需要独立目录和新的制品清单，run.py 的计划摘要参数应取新锁定的实际值。

```sh
python3 -B build.py /private/tmp/ql-history-20261226/base /private/tmp/QuantLab-reduce-backtest-recomputation-0e16491-build-8 /Users/agoxq/Documents/Project/QuantLab/openspec/changes/reduce-backtest-recomputation/benchmarks
python3 -B run.py /private/tmp/QuantLab-reduce-backtest-recomputation-0e16491-test-7 2c1300e411eda6a41e1f35e7fe8d28850ce41fd5714155be44aa93b415b6064c
python3 -B verify.py /private/tmp/QuantLab-reduce-backtest-recomputation-0e16491-test-7
```

单独复算证据无需运行外部数据库或重新编译。将 verify.py 的目录参数指向提交 0e16491 的干净候选，使用其 scripts/replay_bench.py，执行独立 check_manifest、pairs 和 summarize 校验。完整四组验收须另外传入真实历史记录与已复核的合并计划。


[overlay.tar.gz](overlay.tar.gz) 封存两版观测源码，用于申请复核。verify.py 仅在同目录发现已解包 overlay 时再次核对其中源文件摘要。可在临时目录解压复核。
