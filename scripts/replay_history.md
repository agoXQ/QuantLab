# 历史行情复测

适用于 QuantLab 的 D9、D15、D22 和 D30。开发阶段可用 `test_replay_history.py` 生成的内存样本检验判定逻辑。正式结论只能由 Test 阶段对新候选实测后记录。历史补充文件仅获准用于上一次隔离压测，本轮不得沿用该授权。缺少获准的真实输入、实际导出或完整信号时记录阻塞。

## v4 复测入口

从复核记录独立取得候选的完整 40 位提交号，填入 `reviewed_commit`。分别在同一候选的测试导出上跑两套配对。每套保存自己的计划、未过滤 JSONL 和判定结果。以下命令只核对已生成的文件。

```sh
python3 -B scripts/replay_history.py --formal-v4 "$reviewed_commit" acceptance-v4.json service-v4.jsonl v2-v4.jsonl
python3 -B scripts/replay_history.py --increment-v4 "$reviewed_commit" increment-v4.json history-v4.jsonl
```

| 入口 | 计划 profile | 基线 | 负载与温度 | 结果 |
|---|---|---|---|---|
| `--formal-v4` | `acceptance` | `62e4835` | 普通、研究、同池五项及独立 V2，各冷、热 | 8 组 D9、D15 逐组判定 |
| `--increment-v4` | `diagnostic` | `0e16491` | 同输入普通、研究、同池五项，各冷、热 | 6 组 D22 资源判定，`passed` 恒为 false，退出码 0 仅说明 `within_limits` |

正式和增量均按下文的固定输入、导出、读取及配对规则准备，另需满足以下要求。

1. 两套计划、所有样本和热态预跑都指定 `protocol=read-history-v4`。从原始计划计算 `plan_digest` 并写入各自的每个样本和预跑。摘要不写回计划。使用 Python 表达式 `hashlib.sha256(json.dumps(plan, sort_keys=True, separators=(",", ":"), ensure_ascii=False, allow_nan=False).encode("utf-8")).hexdigest()`。两套计划因基线及组数不同，摘要分别计算。
2. 先独立核实真实行情来源、覆盖、缺口处理和使用授权。将封存的真实输入清单文件的 SHA-256 小写十六进制摘要写入计划顶层 `history_manifest_digest` 和每个服务样本及预跑。逐负载核对实测 `actual_input_digest`，保留实际股票数、窗口数和稀疏批次。服务输入覆盖 2021–2025 年并至少 5,000 只。独立 V2 固定 3,000 股、2024-01-01 至 2024-04-29 共 120 天。
3. 每组至少 5 对 AB/BA，所有样本和预跑填 `mode=plain`。热态预跑填 `state=warm` 和 `pair=0`。服务主测两套都要求 `layout=historical`、`concurrency=1`、完整 `read_profile` 及由 `replay_profile.measure` 计算的各项原始读数。采样目标间隔 ≤ 100 ms，单次间隔超过 500 ms、覆盖偏差超过 3.5%、发生交换、OOM 或缺数据即不能通过。独立 V2 不附 PG 采样。专项自然 GC、强制 GC、堆剖析由单独的诊断程序处理。
4. 两份结果分别列出版本、计划与输入摘要、测试和构建导出编号及候选导出摘要。复核人与独立清单逐一比对，确认两套同一候选、测试和构建各自导出、三个服务的输入、资源、程序及观察方式一致。脚本只能查证各自文件内部的对应关系。旧 v2/v3 判定、`window-v4` 合成组和 `0fc5aa0` 开发对照不能代替新样本。保留 v3 的 349.44 MiB 失败和 CPU 波动记录，v4 另列。
5. 所有正式组沿用端到端耗时中位数和组内最大应用 RSS 各 ≤ 基线 105%，五项冷准备和 V2 冷执行中位耗时各 ≤ 基线 70%。保留按日、逐笔、信号和业务输出比对证据，以及首个差异日期、证券、字段与双方值。保留超时、失败和慢轮。未确认真实输入、缺组、未通过复核、增量波动或仅有人造样本时不得给出对应通过结论。

## v2、v3 旧证据复核

下表和文末示例命令仅用于旧证据。v4 必须使用上方带复核提交号的入口。

| 目的 | 判定脚本与计划 | 原始版本 | 样本 | 判定范围 |
|---|---|---|---|---|
| 历史增量 | `replay_history.py`，`profile=diagnostic` | `0e16491` | 普通、研究、同池五项，各冷、热两组 | 6 组 D22 资源变化。即使全部达标，`passed` 仍为 false |
| 正式验收 | `replay_bench.py --manifest`，`profile=acceptance` | `62e4835` | 上述服务和独立 V2，各冷、热两组 | 8 组 D9、D15 正式门槛 |
| 旧版复核 | 原 `replay_bench.py --manifest` 格式 | `62e4835` | 原候选 `0e16491` 的原始记录 | 仅支持既有无协议标记的记录，不能沿用到新候选 |

两份新报告均使用同一个复核候选、相同五年真实输入、资源配置和单 worker 服务拓扑。为各自的基线和候选分别实测，使用各自的计划与日志。固定按股、按日两种合成布局的 `replay_read_bench.py` 另作开发诊断。它的 5,000 只密集行数和批数不适用于历史复测。

## 各版本固定输入与候选

1. 核实数据使用范围、来源摘要和实际有效池。固定 2021-01-01 至 2025-12-31、至少 5,000 只股票、预热、版本、日历、不可交易日、缺口及补证。对同一输入先封存预期摘要、证券顺序、窗口与批次计数。禁止将真实行情明细写入日志。
2. 在 Test 准入通过后，核实同一已复核候选的独立测试和构建导出。将两条导出记录分别填入计划 `exports.test` 与 `exports.build`。两条记录的 `generation`、`commit`、`tree` 和 `digest` 必须相同，`run` 和绝对 `path` 必须不同。测试程序在 test 导出上构建，发布制品只使用 build 导出。分别核验导出清单、依赖锁、程序与构建摘要。
3. 两份计划使用完整提交号 `base`、`candidate`，v3 使用 `protocol=read-history-v3`，v4 按上方要求使用 `protocol=read-history-v4`。每个样本与预跑都带相同协议和各自 `profile`。候选样本与预跑增加 `test_run` 和 `candidate_digest`，对应 test 导出的 run、digest。
4. 沿用 `workloads` 下各负载的 `base/candidate` 程序和制品清单摘要、`input_kind`、`input_digest`、`resource_digest`、`observer_digest`、`initial_state_digest.cold/warm` 和 `pairs.cold/warm`。服务为 historical，V2 为 v2_fixture。保留原未舍入信号和报告审计，给出首个差异和双方字段值。每轮都必须有 `ordered_trace_digest` 和 `ordered_signal_digest`。
5. 每个服务的计划还需 `workload_size` 和 `actual_input_digest`，与每轮观察到的有效输入核对。摘要用小写十六进制 SHA-256。日志校验只能发现记录不一致，不能自行确认真实来源或导出真实性。复核人须将两份计划与独立的来源、导出和构建清单核对，禁止根据结果重写计划。

## 读取证据

- 普通入口在 `workloads.ordinary.daily` 记录 `windows`、`rows`、`empty_queries`。这里的 windows 是实际发起读取的窗口次数。按 `windows × ceil(workload_size / 128)` 核对 SQL 总数，合法零行批只计一次。保留 `ordinary_stream_rows` 和减列、应用排序、直接填充等实际命中计数。
- 研究单项与同池五项分别在其计划的 `pool` 中记录 `requested`、`ordered`、`start`（含预热）、`end`、`mode`、`version` 和 `batches`。按请求顺序与数据库排序分别生成池摘要。按已选读取方案和预算预先生成批次列表，元素为 `[from, to, codes, rows]`。序号从 0 开始，区间左闭右开。每个代码使用 UTF-8 字节长度的 8 字节大端值，再接代码原始字节，按顺序累计 SHA-256。rows 是该段实际存储的行情行数，含闭市行，允许稀疏、空段和尾批。用独立的元数据、日历与输入清单计算，不能从待判定日志反填。
- 服务候选样本包括 `gc_cycles` 和 `reads`，由实际执行上下文导出。普通入口不应出现研究读取。研究入口应只有一次完整遍历，沿用 `pkg/replaymetrics.ReadEvidence` 的 JSON 字段。默认使用 packed。单独评估 raw 时在对应研究负载指定 `path=raw`，同时核验组与进程额度、释放和暂存计数。
- 历史增量和 v4 正式服务另需 `layout=historical`、`concurrency=1` 与 `replay_profile.Monitor` 的所有读数。用专用隔离容器观测全部参与数据库。监视器在命令发出前获取数据库计数，从 PRESS begin 开始观测应用与 PG，到 PRESS readable 结束，再等统计刷新。相同进程的引擎和 MCP 只传一次 PID。时间缺口、计数重置或丢失预跑均无法通过。CPU 方向反复或处在噪声范围内时保留样本并扩样。

## 执行和核验

各组至少 5 对，AB、BA 交替。冷态逐轮新进程和空结果库，热态每个版本同一进程、同一结果库，首轮附上 `warmup` 与 `warmup_ns`。数据库缓存自然保留，报告说明该条件。计入准备和全部慢轮。增量按布局与条件单列应用 RSS、数据库同点匿名页与共享内存、核秒、临时峰值和累计写出。正式验收逐组检查端到端中位数及组内最大应用 RSS 各不超过原基线 105%，同池五项冷态准备和 V2 冷态执行中位数分别不超过原基线 70%。

以下为 v3 原始命令。在导出目录执行，两个输出分别保留原始 JSONL 和判定结果。

```sh
python3 -B scripts/replay_history.py history-plan.json history-pairs.jsonl
python3 -B scripts/replay_bench.py --manifest acceptance-plan.json service-pairs.jsonl v2-pairs.jsonl
```

`blocked` 或缺项不能当作通过。上述脚本不生成真实行情、不发起服务请求，也不写入验收或发布记录。完整字段样例与负对照见 `scripts/test_replay_history.py`。
