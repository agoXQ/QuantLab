# 第二代候选 V2 独立复验

第二代工作树 `/Users/agoxq/.codex/worktrees/reduce-backtest-recomputation-prod-20261228/QuantLab`，提交 `3172430f9b3f262324af8fe918dd8daffcce5bc0`，树 `5e6371d5db59f02cae34f79979c788f7430be7bc`。作为 D9 / D15 的固定对照，V2 继续采用 `62e4835`。该组只验证 3,000 股 × 120 日内存夹具，不连接数据库或行情服务。预期与判据见 [expected.md](expected.md)。

## 实测结果

2026-12-28 14:04:03 至 14:04:34，12 个独立工作进程完成冷、热各 5 对和 2 次预热。每次的 220,720 条有序信号、108 笔订单、87 笔成交、120 份组合快照、120 条解释和 1 份报告均与预期一致。两组达到 V2 预定门槛。

| 状态 | 计费中位数，基线 → 候选 | 峰值 RSS，基线 → 候选 | 每次累计分配中位数，基线 → 候选 |
| --- | ---: | ---: | ---: |
| 冷态 | 1930.84 → 272.13 ms | 410.86 → 300.89 MiB | 5313.47 → 346.88 MiB |
| 热态 | 1952.56 → 272.19 ms | 479.28 → 293.89 MiB | 5313.46 → 346.87 MiB |

冷态与热态峰值 RSS 分别下降约 26.77% 和 38.68%。热态预热分别用时 1886.37 ms 与 284.77 ms，单独的执行时间中位数分别为 1952.56 ms 与 270.70 ms。

## 独立验证

在此目录执行 `python3 -B verify.py`，从原始 stdout 重建 20 个对照样本和 2 个嵌套预热，验证请求顺序、进程、业务摘要、预热计费、时间与峰值汇总。若临时目录保留，执行 `python3 -B verify.py /private/tmp/ql-g2-acceptance-v2-20261228` 同时验证二进制和各覆盖文件的内容摘要。

封存的 [plan.json](plan.json) 只覆盖 V2。其 SHA-256 为 `b7f8d53098f6b316be77fc20edc5b8168155cc77eefddae461896c58fccc2e52`。现场脚本和校准的文件摘要见 [preflight.sha256](preflight.sha256)。`pairs/pairs.jsonl` 保留未附完整八组计划摘要的独立样本，供主报告另行复核。此处不对八组整体、数据库开销或交付状态作结论。

正式计时前另核对了上级 [formal.json](../formal.json) 的导出、负载、基线、候选及规范化 SHA-256，详见 [bind-plan.log](bind-plan.log)。二者的 V2 定义完全一致。[seal.py](seal.py) 将完整计划摘要 `c6ba47b271211e80c1ca7745e7f1d6591f8917cc1b14eac2e3202cd717d4d8e8` 绑定到 [formal-v2.jsonl](formal-v2.jsonl) 的全部 22 次请求。执行 `python3 -B verify_link.py` 可验证移除该摘要后与原始记录逐项一致。正式关联文件 SHA-256 为 `1c93f31accf13bf6e0dd33294634624d129be7390abccfe45b603689b6db9993`。

## 构建与重放

以下为本次命令记录。编译使用已安装的 Go 工具链与依赖缓存。基线和候选均用 Go overlay，覆盖层内的 Go 文件逐个核对与上一代 V2 观察代码一致。只采用上一代 V2 的观察补丁、验证标准及夹具输入摘要，本轮运行记录全部重新生成。候选在测试导出 11 上编译，构建导出 12 用于交叉核对。正式记录与校准各自独占创建目录，重复执行需重新建立隔离环境并封存新计划。

```sh
export V2BASE=62e483567c827f692e1efad228fa04eff9852fad V2CAND=3172430f9b3f262324af8fe918dd8daffcce5bc0
export TMP_BASE=/private/tmp/ql-g2-acceptance-v2-20261228
export ROOT=/Users/agoxq/.codex/worktrees/reduce-backtest-recomputation-prod-20261228/QuantLab
export CANDIDATE=/private/tmp/QuantLab-reduce-backtest-recomputation-3172430-test-11
export GOPROXY=off GOSUMDB=off GOTOOLCHAIN=go1.25.0
mkdir -m 700 "$TMP_BASE"
mkdir "$TMP_BASE/base"
git -C "$ROOT" archive "$V2BASE" | tar -xf - -C "$TMP_BASE/base"
git -C "$ROOT" show 0e16491f55694ee0b64c53e0c6fc9b7fefcc60b9:pkg/replaymetrics/metrics.go > "$TMP_BASE/metrics.go"
python3 -B build.py "$TMP_BASE/base" "$CANDIDATE" ../../acceptance-v4-20261228/v2
shasum -a 256 plan.json | cut -d ' ' -f1 > plan.sha
python3 -B run.py "$CANDIDATE" "$(cat plan.sha)" calibrate
python3 -B run.py "$CANDIDATE" "$(cat plan.sha)" pairs
python3 -B verify.py "$TMP_BASE"
python3 -B seal.py
python3 -B verify_link.py
```

`native` 表示两个程序都使用各自的执行逻辑，`plain` 表示无强制 GC 或剖析的普通观测。计时包含执行期间的有序信号收集，执行完成后的摘要计算时间单独保留，进程峰值 RSS 包含该阶段。冷态使用十个新进程，热态每版一个进程，保留执行器并为每次请求重建内存仓库和任务。每组依次为 AB、BA、AB、BA、AB，预热耗时仅加在热态第一对。时间取每组五次中位数，RSS 取包含预热的全组最大值，累计分配量取五次正式请求的中位数。
