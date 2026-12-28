from pathlib import Path
import hashlib, json, math, statistics as stat, datetime
from summarize import compare
f=lambda file:json.loads(Path(file).read_text())
samples,S=compare(5)
C=f("v2-cpu/summary.json")
levels=C["levels"]
assert C["ok"] and [x["concurrency"] for x in levels]==[1,2,4,6]
assert C["unique_validated_operations"]==143
assert len({r["process"] for r in samples})==10
levels_data=[json.loads(x) for x in Path("v2-cpu/batches.jsonl").read_text().splitlines()]
assert len(levels_data)==44 and all(x['ok'] for x in levels_data)
all_v2=[r["sample"] for x in levels_data for r in x["replies"]]
assert all(r['output_digest']==C['output_digest'] and r['trades']==87 and r['ok'] for r in all_v2)
assert len({x['operation_ids'][0] for x in all_v2})==143
concurrency=max(levels,key=lambda row:row["throughput_tasks_s"])
baseline,new=S["runs"][0]
t0,t1=S["median_preparation_s"]
def rnd(n): return f'{n:,.2f}'
def pair(label,x,y,unit=""):
    return f'|{label}|{rnd(x)}{unit}|{rnd(y)}{unit}|{y/x:.2%}|'
out=[]
add=out.append
add(f"""# 回测引擎压力测试

2026-12-26 · QuantLab · 基线 62e4835 → 候选 e090262　[交互图表](pressure.html)　[返回测试报告](../../test-report.md)

**五策略冷启动预检耗时中位数减少 {1-S['preparation_ratio']:.1%}，首对端到端耗时减少 {1-S['elapsed_ratio']:.1%}。** 单组全程的两侧各 5 份报告、85 笔成交，业务结果摘要相同。V2 并发阶梯 130 个计量任务全部完成，另外 13 次预热单独记录。观察到的最高吞吐为 {concurrency['throughput_tasks_s']:.2f} 项/秒，出现在 {concurrency['concurrency']} 个并发进程。

## 五策略全市场合成负载

5,000 只证券，2021-01-01 至 2025-12-31。以工作日模拟开市，共 1,304 个交易日。每只证券另读 60 个预热交易日。覆盖阶段使用同一份只读 PostgreSQL 数据。按策略版本 2、编号 1–5 使用五个不同规则 `MA(CLOSE,5)>20.07` 至 `MA(CLOSE,5)>20.11`，价格由证券代码和日期确定。默认选股、撮合和计费流程保持不变。

|指标|基线|候选|候选 / 基线|
|---|---:|---:|---:|""")
add(pair('预检中位数（五对）',t0,t1,' 秒'))
for label,k,u in [('五份报告可读','elapsed_s',' 秒'),('进程最大 RSS','rss_mib',' MiB'),('进程累计分配','allocated_gib',' GiB')]:
    add(pair(label,baseline[k],new[k],u))
for label,k in [('数据加载','load'),('运行前后校验','verify'),('公式计算','evaluate'),('撮合','match'),('持久化','persist')]:
    add(pair(label,baseline['stages_s'][k],new['stages_s'][k],' 秒'))
add("""
第一行按五次中位数统计，后续为首对的五任务全程或阶段合计。阶段来自执行器计时，不覆盖全部等待与调度。累计分配统计了垃圾回收后再次申请的内存，不代表同时驻留量。

### 五对冷启动预检

每次新应用进程和独立空结果库，行情库保持运行，数据库和文件系统缓存自然延续。两侧相同 2 秒轮询间隔。每对交替先后顺序，保留全部慢轮。首对从首次受理开始计时，预检结束后继续提交并运行，其余四对在五项均可提交时停止。下表以秒计。

|序号|先运行|基线|候选|缩短|
|---|---|---:|---:|---:|""")
for i,(a,b) in enumerate(S['runs']):
    add(f"|{i+1}|{['候选','基线'][i%2]}|{a['preparation_s']:.3f}|{b['preparation_s']:.3f}|{1-b['preparation_s']/a['preparation_s']:.2%}|")
add("""
两侧每次都收到 5 个有效预检。原版每策略分别为覆盖、构块读完整区间，合计 10 遍、6,820 万行和 310 次构块。候选打包扫描 1 遍、682 万行，压缩 62 块，5 个策略各自校验。完整读取次数按日期区间统计，旧版构块另有 310 个分块查询。旧版打包字节未计入分块查询返回字节。

### 首对端到端核对

|队列顺序|基线报告可读（秒）|候选报告可读（秒）|成交笔数|
|---|---:|---:|---:|""")
for i,(x,y,t) in enumerate(zip(baseline['report_times_s'],new['report_times_s'],new['trades'])):
    add(f'|{i+1}|{x:.3f}|{y:.3f}|{t}|')
add(f"""
两侧均完成 5 项、无超时和重复扣额。每份报告有 1,304 行逐日组合和 1,304 行解释。按任务在请求中的次序，对持久化解释、订单、与订单关联的成交、每日组合及报告逐行计算摘要，去掉技术标识和生成时间。输入摘要 `{samples[0]['input_digest']}`，输出摘要 `{samples[0]['output_digest']}`。首对两侧均为 85 笔成交。表中的可读时间按出队顺序，成交按请求序号。对照覆盖解释日志保留的信号，日志截断部分未作独立核对。

候选在执行中写入 {new['counters']['spool_bytes']/2**20:.1f} MiB 暂存数据，包括原始行和压缩块。任务完成后回收前，可达行情输入约 {samples[0]['storage']['completed']['raw']/2**20:.1f} MiB，正常回收后为 0。逻辑删除后物理文件不一定立即缩小。两版在此合成数据上回收后均为 0，未覆盖真实停牌与指数明细。数据库容器采样峰值含文件缓存，基线 {baseline['pg_container_peak_mib']:.1f} MiB，候选 {new['pg_container_peak_mib']:.1f} MiB；约每 2 秒采一次，可能遗漏瞬间峰值。

### 数据库临时文件

另采集行情库 pg_stat_database.temp_bytes。采样在首对过程中才开始，仅对第 2–5 对取开始和结束后最近的采样点，间隔约 5 秒。以下为文件累计写入量，独立于 Go 应用暂存和业务数据库原始输入留存。不能将它们作为磁盘峰值相加。详见[时间窗口与增量](volume.json)。

|试验对|基线临时写入 MiB|候选临时写入 MiB|
|---|---:|---:|""")
io=f('volume.json')
for i in range(4):
    a,b=io[2*i:2*i+2]
    add(f'|{i+2}|{a["temp_mib"]:,.1f}|{b["temp_mib"]:,.1f}|')
add(f"""
## V2 并发压力

3,000 只证券、120 个模拟日，V2 直接等权、最多十仓、MA5 与 MA60 退出规则。每档独立进程数固定，每进程各 1 次预热 + 10 次测量。同轮同步发令，等所有响应校验完毕再开始下一轮。吞吐含构造输入、执行、摘要及进程通信，延迟为 Go 的 Run 方法时间，P95 使用最近秩。每 40 毫秒同时采集同组进程 RSS 并求和，峰值包含预热。

|并发|实测任务|吞吐（项/秒）|P50（毫秒）|P95（毫秒）|最大（毫秒）|合计峰值（MiB）|
|---:|---:|---:|---:|---:|---:|---:|""")
for x in levels:
    add(f'|{x["concurrency"]}|{x["measured_tasks"]}|{x["throughput_tasks_s"]:.3f}|{x["run"]["p50_ms"]:.2f}|{x["run"]["p95_ms"]:.2f}|{x["run"]["max_ms"]:.2f}|{x["peak_rss_bytes"]/2**20:.1f}|')
add(f"""
143 个唯一执行 ID 均通过核对，每次 87 笔成交，完整有序结果摘要为 `{C['output_digest']}`。并发阶梯测量同机多个独立执行器的资源竞争，服务端的同用户串行限制与排队时间由另一组五策略测试覆盖。低并发档样本较少，P95 可能等于最大值。

## 如何使用这些结果

- **用户等待与批处理的取舍**　从 4 个进程增加到 6 个，吞吐提高 21.3%，执行 P95 从 508 毫秒升至 719 毫秒，合计峰值从约 1.43 GiB 增至 2.20 GiB。对这组机器和任务，交互式回测可先用 4 个进程做下一轮服务验证，离线批处理可试 6 个。未更改现有队列或部署参数。
- **下一处优化**　首对五份报告的候选总耗时中，行情加载 21.09 秒已经长于公式求值 16.22 秒。计数器显示含重复校验在内共读取 1,345 个块次，约 964.6 MiB。建议按分窗读取、解压、反序列化、完整性校验分开计时，再判断哪部分值得优化。保留现有运行前后校验和回收策略。

## 结果适用范围

本次为合成压力测试。价格源为 price-test，模拟开市日没有扣除法定节假日，所有证券在窗口内均已上市，无缺行、退市、限价与真实历史修订。五对预检满足此次合成数据的 70% 耗时目标。仅一对包含端到端报告，没有对五年服务做热态五对或独立捕获全部未舍入内部状态。正式 AC-3.1 仍待完整固定历史输入、冷热点全套配对和资源证据。服务和 MCP 在同一进程内，不能直接推算生产多节点吞吐或并发上限。

## 环境与追溯

macOS arm64，10 核、16 GiB，Go 1.25.0。临时 PostgreSQL 16.16 容器限制 4 CPU、4 GiB，shared_buffers 512 MiB，work_mem 32 MiB。五策略进程 GOMAXPROCS=6，GOMEMLIMIT=2600MiB，GOGC=100。并发档位进程采用 Go 默认配置。压测不使用生产数据和凭证。

- [测试前的预期](plan.md) · [服务逐轮结果](service-samples.jsonl) · [服务统计](service-summary.json) · [并发统计](v2-cpu/summary.json) · [每轮并发记录](v2-cpu/batches.jsonl) · [并发内存采样](v2-cpu/rss.jsonl)
- [合成行情脚本](seed.sql) · [原始数据计数](seed.log) · [行情 SHA-256](input.sha) · [服务构建摘要](worker.sha) · [本机构建摘要](build.sha)
- [基线观测差异](../baseline-observers.diff) · [服务夹具](pressure.py) · [调用参数](launch.sh) · [汇总校验](summarize.py) · [并发采集](v2_run4.py) · [原始日志清单](SHA256SUMS)
""")
add("""
### 复测步骤

1. 对候选使用新的导出目录。独立基线按[候选报告](../../test-report.md)的观测步骤处理。在无既有数据的 PostgreSQL 16 实例中创建 quotes，执行 seed.sql。按证券、交易日、周期、数据版本排序，COPY 输出证券、交易日、周期、开高低收、成交量、成交额、复权因子和数据版本，核对 input.sha，另给每个应用进程提供空结果库。
2. 在专用私有目录运行 `python3 -B pressure.py <基线观测目录> <候选测试目录>`，用 Go overlay 替换测试探针，业务源文件不变。launch.sh 使用本轮临时容器名及本地连接文件，复测需指向新容器，认证信息不入证据。执行前用 shasum 记录两个制品。monitor.sh 仅用于 macOS 和 Linux cgroup v2 容器。
3. 启动监测，先执行 `bash launch.sh cand01 candidate 5000 2021-01-01 2025-12-31 batch 1 1`，完成后执行 `bash launch.sh base01 base 5000 2021-01-01 2025-12-31 batch 1 2`。随后 extra.sh 交替执行其余预检，summarize.py 5 完成核验。单个冷进程始终只有一轮，记录内的 pair 为进程内轮号，跨进程序号见文件名、汇总和上表。io.tsv 按时间戳、临时文件数量、临时字节、缓存命中、块读取和返回元组累计数记录。
4. 并发构建用独立目录运行 `go test -c -tags replaybench -o dist/v2.test ./app/backtest/tests`。按新构建核实文件路径和哈希后运行 `python3 -B v2_run4.py --rounds 10`。本轮测试 run 3、构建 run 4，两者提交与源树一致。原尝试与本次记录均保留。
""")
Path("README.md").write_text("\n".join(out).replace('；','。'))

