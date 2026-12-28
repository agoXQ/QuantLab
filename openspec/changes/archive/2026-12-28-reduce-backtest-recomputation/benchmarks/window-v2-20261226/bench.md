## 7.2、11.2、11.3 统计脚本开发证据

独立工作树 `/Users/agoxq/.codex/worktrees/reduce-backtest-recomputation-20261226/QuantLab`，改动仅 `scripts/replay_bench.py` 与 `scripts/test_replay_bench.py`。以下每组 Red、Green 均在工作树根执行 `python3 -B -m unittest discover -s scripts -p "test_replay*.py"`，详细原始失败日志在 `/private/tmp/ql-v2-window-20261226`。

### 7.2　锁定组内峰值和失败判定

* **Red**　`red72.log` 有 `Ran 10 tests`、`FAILED (failures=5)`。服务峰值未输出，`AssertionError: None != {'engine': 8000, 'mcp': 3500}`。标记 `sampling_complete=False` 或计划六对实际仅五对，均出现 `AssertionError: True is not false`。慢轮峰值丢失，`AssertionError: None != 1000`。既有 D9 已按最大 RSS 判定，这次用等价五对锁住平均值在预算内、最大值比 106.21% 的回归情形。
* **实现**　逐组分别取同时段合计 RSS 最大值和服务各自最大值，预热轮计入峰值与成本。拒绝采样缺口、丢组、失败轮及不一致的进程覆盖，保留全组总耗时与最慢轮。缓存各类高水位取最大值，按组汇总拒绝总数及开始、暂存和早期未分项三类。
* **Green 与回归**　首轮修正 AB/BA 测试下标后 10 项通过，最终 21 项通过。10621/10000 超线，10500/10000 通过，10501/10000 超线。另测零基线、冷热混组、遗漏最后一对、OOM、超时、报告缺失、输出变化和重复计费。将上轮 `benchmarks/loading-20261226/samples.jsonl` 四条 `ref01/stream01/stream02/ref02` 交给 `report(raw)` 得 `status=blocked, passed=false, invalid measurements: expected acceptance measurements`。

### 11.2　增量计数和证据判定部分

* **Red**　`red112.log` 有 `Ran 13 tests`、`FAILED (failures=22)`。仅做旧版样本校验时，禁用暂存仍命中、伪造 H、解码、读取、行数或额度超限等样本触发 `AssertionError: ValueError not raised`。高水位汇总缺失触发 `AssertionError: None != 16384`。补测 `redbench_extra.log` 有 `Ran 21 tests`、`FAILED (failures=9)`，嵌套计数峰值仍取中位数 `AssertionError: 12288.0 != 16384`，拒绝原因和预留空间未核实。
* **实现**　`--incremental` 限定为五年满池诊断，以 `e090262dc3035d9fc0b030566d92f60dcd1b5fbb` 单独作增量起点，保留候选标识和二进制摘要。每个 workload 允许一种 `window_options`，布尔键 `server_hash/current_index/reuse/decode/direct` 默认全开。校验 682 万源行、一次准备、62 块、110 窗、1,345 次成功返回、62 次未命中，按实测 H 验证 930+H 与 415−H、字节总和、命中重验、3,410 万有效行和新旧索引量。普通组单独验证 880 批及 652 万行。检查终态回零与 8/2/12 MiB 三项上限，早期无细分原因的拒绝计入 unknown，数据库没有采样则输出 null。
* **Green 与回归**　13 项通过，补测后 21 项通过。H=0/1/60/105、H=106、关闭能力、普通与研究计数串组均已覆盖。读取已有 `ref01/new01` 与 `web01/direct01` 的 `REPLAY_SAMPLE`，仅在内存补充新比较的版本、提交和顺序标签。两对均由 `report(rows, incremental=True)` 返回 `status=diagnostic, passed=false`，观察到 H=40、摘要 970、正文与解码 375。未改原日志或重新运行压力测试。实际压力执行和独立证据由主流程记录。

### 11.3　接回正式验收口径

* **Red**　`red113.log` 有 `Ran 16 tests`、`FAILED (failures=7)`，清单的 profile、原始基线或最终候选错配仍放行，`AssertionError: True is not false`。增量配对未分离，`AssertionError: False is not true`。`red113b.log` 有 `Ran 19 tests`、`FAILED (failures=5)`，数据库观测缺失、没有预热轮或迭代输入跳过清单时误放行。
* **实现**　正式入口 `python3 -B scripts/replay_bench.py --manifest plan.json pairs.jsonl`，计划结构见测试 `plan()`。独立复核的清单包含基线 `62e483567c827f692e1efad228fa04eff9852fad` 与最终候选、各组两侧制品和构建清单摘要、输入类型与摘要、资源与采样方案摘要、冷热初始状态与计划对数。对照每条记录及预热，核实完整信号与有序轨迹、观察成本、数据和资源、失败详情、冷热各至少五对 AB/BA。两项冷态专项保持 70%，所有冷热组分别按端到端中位数和最大 RSS 的 105% 判。诊断和增量模式均无法给正式通过。
* **Green 与回归**　16 项、19 项及最终 21 项全部通过。额外对单元测试 `boundary()` 的 80 行人造测试数据执行完整 CLI 路径，使用其匹配 `plan()` 得八组并退出 0，去掉清单得 `status=blocked, invalid measurements: missing acceptance manifest` 并退出 1。完整 9 条既往合成日志仍被拒绝。判定器仅校验提供的记录和另行复核的清单一致性，真实历史数据与二进制来源仍需 Test 阶段外部封存复核。本次脚本结果不授予正式 AC-3.1 通过。
* **回归命令**　`python3 -B -m unittest discover -s scripts -p "test_replay*.py"` 得 `Ran 21 tests`、`OK`（`greenbench.log`），`git diff --check -- scripts` 无错误。


**末轮边界复核**　在同一回归命令中补充遗漏 H、增量明确计划两对却只交一对、正式热组夹带冷预热。原判定见 `redbench_final.log`，`Ran 21 tests`、`FAILED (failures=3)`，分别有 `AssertionError: ValueError not raised` 与 `AssertionError: True is not false`。修正后要求 H=0 也须显式记录，增量已声明计划对数时核对每条记录、热态预热必须同组。再跑同一命令 21 项通过，上述 CLI 两路径与旧日志复测一致，`git diff --check -- scripts` 通过。另用 `validate_window_counters` 读取现有 `ready01.log`，确认 60 次起始拒绝与 5 次暂存拒绝总和为 65，最终留存 0。
