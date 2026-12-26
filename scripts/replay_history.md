# 历史行情复测

适用于 QuantLab 的 D9、D15 和 D22。开发阶段可用 `test_replay_history.py` 生成的内存样本检验判定逻辑。正式结论只能由 Test 阶段对新候选实测后记录。历史补充文件仅获准用于上一次隔离压测，本轮不得沿用该授权。缺少获准的真实输入或完整信号时记录阻塞。

## 分开运行和保存两份报告

| 目的 | 判定脚本与计划 | 原始版本 | 样本 | 判定范围 |
|---|---|---|---|---|
| 历史增量 | `replay_history.py`，`profile=diagnostic` | `0e16491` | 普通、研究、同池五项，各冷、热两组 | 6 组 D22 资源变化。即使全部达标，`passed` 仍为 false |
| 正式验收 | `replay_bench.py --manifest`，`profile=acceptance` | `62e4835` | 上述服务和独立 V2，各冷、热两组 | 8 组 D9、D15 正式门槛 |
| 旧版复核 | 原 `replay_bench.py --manifest` 格式 | `62e4835` | 原候选 `0e16491` 的原始记录 | 仅支持既有无协议标记的记录，不能沿用到新候选 |

两份新报告均使用同一个复核候选、相同五年真实输入、资源配置和单 worker 服务拓扑。为各自的基线和候选分别实测，使用各自的计划与日志。固定按股、按日两种合成布局的 `replay_read_bench.py` 另作开发诊断。它的 5,000 只密集行数和批数不适用于历史复测。

## 固定输入与候选

1. 核实数据使用范围、来源摘要和实际有效池。固定 2021-01-01 至 2025-12-31、至少 5,000 只股票、预热、版本、日历、不可交易日、缺口及补证。对同一输入先封存预期摘要、证券顺序、窗口与批次计数。禁止将真实行情明细写入日志。
2. 在 Test 准入通过后，核实同一已复核候选的独立测试和构建导出。将两条导出记录分别填入计划 `exports.test` 与 `exports.build`。两条记录的 `generation`、`commit`、`tree` 和 `digest` 必须相同，`run` 和绝对 `path` 必须不同。测试程序在 test 导出上构建，发布制品只使用 build 导出。分别核验导出清单、依赖锁、程序与构建摘要。
3. 两份计划使用完整提交号 `base`、`candidate`，均增加 `protocol=read-history-v3`。每个样本与预跑都带相同协议和各自 `profile`。候选样本与预跑增加 `test_run` 和 `candidate_digest`，对应 test 导出的 run、digest。
4. 沿用 `workloads` 下各负载的 `base/candidate` 程序和制品清单摘要、`input_kind`、`input_digest`、`resource_digest`、`observer_digest`、`initial_state_digest.cold/warm` 和 `pairs.cold/warm`。服务为 historical，V2 为 v2_fixture。保留原未舍入信号和报告审计，给出首个差异和双方字段值。每轮都必须有 `ordered_trace_digest` 和 `ordered_signal_digest`。
5. 每个服务的计划还需 `workload_size` 和 `actual_input_digest`，与每轮观察到的有效输入核对。摘要用小写十六进制 SHA-256。日志校验只能发现记录不一致，不能自行确认真实来源或导出真实性。复核人须将两份计划与独立的来源、导出和构建清单核对，禁止根据结果重写计划。

## 读取证据

- 普通入口在 `workloads.ordinary.daily` 记录 `windows`、`rows`、`empty_queries`。这里的 windows 是实际发起读取的窗口次数。按 `windows × ceil(workload_size / 128)` 核对 SQL 总数，合法零行批只计一次。保留 `ordinary_stream_rows` 和减列、应用排序、直接填充等实际命中计数。
- 研究单项与同池五项分别在其计划的 `pool` 中记录 `requested`、`ordered`、`start`（含预热）、`end`、`mode`、`version` 和 `batches`。按请求顺序与数据库排序分别生成池摘要。按已选读取方案和预算预先生成批次列表，元素为 `[from, to, codes, rows]`。序号从 0 开始，区间左闭右开。每个代码使用 UTF-8 字节长度的 8 字节大端值，再接代码原始字节，按顺序累计 SHA-256。rows 是该段实际存储的行情行数，含闭市行，允许稀疏、空段和尾批。用独立的元数据、日历与输入清单计算，不能从待判定日志反填。
- 服务候选样本包括 `gc_cycles` 和 `reads`，由实际执行上下文导出。普通入口不应出现研究读取。研究入口应只有一次完整遍历，沿用 `pkg/replaymetrics.ReadEvidence` 的 JSON 字段。默认使用 packed。单独评估 raw 时在对应研究负载指定 `path=raw`，同时核验组与进程额度、释放和暂存计数。
- 历史增量另需 `layout=historical`、`concurrency=1` 与 `replay_profile.Monitor` 的所有读数。用专用隔离容器观测全部参与数据库。监视器在命令发出前获取数据库计数，从 PRESS begin 开始观测应用与 PG，到 PRESS readable 结束，再等统计刷新。相同进程的引擎和 MCP 只传一次 PID。时间缺口、计数重置或丢失预跑均无法通过。CPU 方向反复或处在噪声范围内时保留样本并扩样。

## 执行和核验

各组至少 5 对，AB、BA 交替。冷态逐轮新进程和空结果库，热态每个版本同一进程、同一结果库，首轮附上 `warmup` 与 `warmup_ns`。数据库缓存自然保留，报告说明该条件。计入准备和全部慢轮。增量按布局与条件单列应用 RSS、数据库同点匿名页与共享内存、核秒、临时峰值和累计写出。正式验收逐组检查端到端中位数及组内最大应用 RSS 各不超过原基线 105%，同池五项冷态准备和 V2 冷态执行中位数分别不超过原基线 70%。

在导出目录执行，两个输出分别保留原始 JSONL 和判定结果。

```sh
python3 -B scripts/replay_history.py history-plan.json history-pairs.jsonl
python3 -B scripts/replay_bench.py --manifest acceptance-plan.json service-pairs.jsonl v2-pairs.jsonl
```

`blocked` 或缺项不能当作通过。上述脚本不生成真实行情、不发起服务请求，也不写入验收或发布记录。完整字段样例与负对照见 `scripts/test_replay_history.py`。
