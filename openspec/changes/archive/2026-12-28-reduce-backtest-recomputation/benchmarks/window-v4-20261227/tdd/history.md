# 21.3 历史证据版本与入口隔离

2026-12-27，Coding，AC-3.1。[任务 21.3](../../../tasks.md) 与 [D9、D15、D22、D30](../../../design.md)。QuantLab generation 1 专属树的开发起点为 `0fc5aa01d210d270466836cd9bd6fdb26d9ed660`。以下仅为离线 Python 行为测试。使用合成数字与内存日志，未接入行情、补充包或数据库。没有做正式 Test 或发布。

## 断言与实现

- 同一独立复核提交、两次独立导出、预封存输入和计划、每轮及预跑的实际输入、程序、轨迹、信号、读取证据和资源观察必须对应。使用 `read-history-v4`。按计划计算 SHA-256，候选从外部复核记录传入，防止仅通过修改计划或直接调用旧入口跳过版本核对。
- `--formal-v4 COMMIT` 独立核对 `62e4835` 的 8 组。复用既有 D9、D15 判定，冷五项准备和 V2 冷执行中位数各 ≤ 70%，每组端到端中位数与组内最大 RSS 各 ≤ 105%。等号通过，超出 1 ns 或 1 B 失败。服务采样由原始点重算，V2 为独立 3,000 股 120 天负载。
- `--increment-v4 COMMIT` 对照 `0e16491` 的 6 组同输入 D22 资源变化。即使 `within_limits=true` 仍为 `passed=false`。保留旧版无版本号的 v2 记录及 v3 入口复核能力。旧判定摘要、旧计划、不同候选、不同导出、合成组、自然 GC 诊断或缺少实际输入不得替代新结果。

## 红绿与回归

在专属工作树的 `scripts/` 目录运行。各步结果保留在本目录。

```sh
python3 -B -m unittest -v test_replay_history.HistoryV4
python3 -B -m unittest -v test_replay_history test_replay_bench test_replay_read_bench test_replay_profile test_replay_ma_pairs
git diff --check -- replay_history.py test_replay_history.py replay_history.md
```

| 步骤 | 证据 | 观察 |
|---|---|---|
| 先写版本、隔离、来源、导出与门槛断言 | [初次红灯](history-red.log) | 先让新接口薄转调旧 `bench.report(records, manifest=plan)` 或 `report(records, plan)`。5 项中出现 8 个断言失败。旧 v2、v3 的通过记录被接受，完整新协议又无法进入原门槛判断 |
| 实现 v4 计划与样本核对 | [中间运行 1](history-green.log)、[中间运行 2](history-green2.log) | 分别有 2、1 个断言失败。夹具遗留预载计时，预跑和首轮共用计时字典，改变准备耗时后 PG 分段推导值未同步。分离夹具字典，清零独立预载并重算模拟观测，没有调整门槛 |
| 首轮绿灯 | [5 项通过](history-green3.log) | 旧记录拒绝，完整新样本按组判定，未舍入边界断言有效 |
| 追加旧入口、判定摘要、合成样本和 CLI 反例 | [绕过入口红灯](history-red-entry.log) | 8 项中 1 项失败。直接将 v4 计划传入旧入口会绕过独立候选检查 |
| 绑定独立候选 | [8 项通过](history-green-entry.log) | 仅显式 v4 入口传入独立复核的候选，普通 JSON 字段不能构造该绑定。旧入口继续支持原有证据 |
| 相关 Python 回归 | [文档整理前](history-regression.log)、[整理后最终回归](history-regression2.log) | 各 49 项通过。首次文档编辑命令遇到 stdin 编码错误，改用 Unicode 转义完成写入后重新运行。最终 49 项通过，定向 `git diff --check` 通过 |

## 复测与未决条件

专属树 `scripts/replay_history.md` 给出了复测命令、计划字段、批次及观察口径。判定器检查文件间的记录一致性，实际授权、清单来源、两份计划同输入、导出登记及程序真实性由独立复核确认。尚未取得本轮已核实的真实输入和正式导出，前次补充包权限不延用，旧版的失败和波动记录保持原状。正式 8 组、真实增量及用户验收均留待 Test。合成样本的 `passed` 仅用于测试断言。

| 专属树文件 | 本次回归时 SHA-256 |
|---|---|
| `scripts/replay_history.py` | `560ed8ae9bac795c923b0b411a0f69573ad1fc5cc7e319d8154a95e6a0adaa4b` |
| `scripts/test_replay_history.py` | `36159fcd275f6325a6ae43dfdbf788d2aeaa590ef1efafbc9354b3bdf06818bd` |
| `scripts/replay_history.md` | `f87f98b1251181be7ec86adfecf4b38bfb513713ca9e015a87e0e4b50621a95f` |
