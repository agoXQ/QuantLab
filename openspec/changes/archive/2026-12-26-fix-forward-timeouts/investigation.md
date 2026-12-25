# 2026-12-25 CST 生产只读排查

- journalctl 中 23:27:23、28、31 三次 ForwardService/Create 分别 2024.0、2017.7、2063.4 ms，网关 504。生产 Gateway Backtest 10000 ms，Backtest 无顶层 Timeout，go-zero 默认 2000 ms，researchRPC 仅单列两项研究接口。账户分组只有 stopped 一条。运行程序摘要与 release-integrated-replay 的 7b60ec0 一致。
- QL_WARM_MARKET=1。sustain.go 在同一进程依次预热截至 2025-12-31 的三个固定窗口，第一段从 2020-01-01 开始。每轮 4 分钟，结束后等 5 分钟。23:10:21 第一段仅 40 ms，23:19:21、23:28:21 连续整轮超时。第二轮推算从 23:24:21 开始。未留下每步耗时，不能断言当时具体慢在哪个子调用。
- 23:33:10 security 上市股票 5585 只，历史池还会过滤补充。research_years.proofs 最新三条约 88 分钟，generation 14288，changes 计数 14296。durable.go 要求同代且 24 小时内，因此新一轮无法复用。未确认首次失效对应的写入。不能忽略代次。
- 自然触发的下一轮，pg_stat_activity 23:33:24 历史停牌，23:33:44 版本数据，23:34:25 全市场覆盖扫描等待 ClientWrite，无阻塞 PID。同期回测 cgroup memory.current 从 487981056 到 939249664 字节，MemoryHigh 939524096，high 事件增加 1936，swap 从 172736512 到 447115264，pgmajfault 增加 37304，vmstat 秒样本换入 11328 KiB/s、I/O 等待 18%。说明同进程历史重算存在明显换页和限流，不能归因到具体对象分配或排除其他负载。不曾主动触发生产计算或改数据。
- 23:35:45 replay_pack.level_events 为 840 条，frozenLimits 要求为空。23:33:44 的 SQL 前缀匹配 wide_limits.go 中 readLimits 回退查询。该路径按交易日预分配股票池大小的 map，逐行持有代码和两份价格字符串，跨日保留到覆盖扫描。区间内 stk_limit 有 1133 条修订（含多版本，不能直接视为日数）。23:36:08 cgroup swap 达 502992896 字节。以上支持优先优化该路径，具体节省量须隔离对照测量。
- 第三轮 23:36:25 最长窗口完成，用时 183.746 秒，另外两段 28.233 和 12.084 秒。下一轮 23:42:06 最长窗口 61.68 毫秒，确认重算与缓存命中开销差异。23:45:56 后 Backtest 已由另一发布重启，不能把后续指标变化当作本修复结果。
