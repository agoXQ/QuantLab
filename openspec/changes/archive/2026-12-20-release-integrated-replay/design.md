## 背景与目标

用户已验收后端 7b60ec0e2ae953e4ab64b11446831445f4ad9817、前端 e876e07fe9d45f3c9a91fcc7c74ca3d823766962。七项 worktree 均从同一基线分出，分别部署会覆盖之前上线的程序、Web 和 SQL。目标是一次受控切换，保留既有接口、历史报告、额度与模拟账户结算。参见[已验收实测](../optimize-wide-market-replay/preparation/rc6/report.md)和[备份与回滚方案](../optimize-wide-market-replay/release.md)。

## 1. 七项同版交付 · AC-1.1

以 release-integrated-replay 作为唯一发布变更，在两仓绑定各自独立的工作树。基线 96c22e5 / 9b3528a，分别核对已验收提交的祖先和完整补丁。只在同一基线快进至确切的本地候选，禁止改写提交或从七个分项目录复制文件。分别核对 tree 35381845a050a707fb8d6d36550069fb568a21ab 和 2430834013e38187743d58a2b79b20be7c77beb2，复核脚本、SQL、监控和模拟账户入口。任何基线前进都先停下重做差异评估、复测和对应验收。

隔离检查通过后每仓分别导出测试、构建两份。复跑 Go、真实 PostgreSQL 场景、浏览器和迁移回滚演练。后端同包固定 Linux amd64 backtest、mcp、market、gateway、配套 DDL 和监控，前端保留 VITE_FORWARD_ENABLED=true。产物记录提交、依赖、运行号和 SHA-256。原组合验收仅对上述源码有效，原分项不分别发布。逐项重放发布虽可缩小单次切换，但须反复协调三库、重建基线且无法保持已验收树，故选统一交付。

## 2. 双 Worker 与监控 · AC-1.2

app/backtest/etc/backtest.yaml 和 deploy/production/configure.py 负责生成默认配置。已有安装只在核验现有配置摘要后修改 Queue.Workers 为 2，保留 Buffer 16、600 秒、GOMAXPROCS=1、GOMEMLIMIT=768MiB、MemoryHigh 896 MiB、MemoryMax 1 GiB 及现有模拟账户开关。回测服务负责租约与快照，MCP 负责额度终结，禁止用监控读数替代账本。复用现有 Grafana，按 deploy/production/logging 的 backtest-window 数据源和 quantlab-backtests 看板检查队列、活跃槽、终态和权限。隔离环境验证两个并发任务与失败释放，生产只做无扣费检查，观察实际负载，不在生产发起压测。内存压力、丢租或 OOM 立即暂停放量。短窗成功不能推断五年容量。

## 3. 阻止不一致切换 · AC-1.3

两仓准入后同一窗口持有安装和发布互斥锁。复核 origin/dev、线上进程、静态链接、配置摘要、数据库空间和版本。暂停新接单、派发与相关写入，核查模拟账户结算未在执行，排空回测与未结额度。不能证明一致则停止。分别备份三库及旧程序、配置、监控和 Web 链接，校验清单并在隔离库还原验证。空间不足或恢复失败禁止切换。

按 market_ingest/schema.sql → backtest 0003_mcp.sql → 核实已安装 0004_forward → mcp OAuth schema.sql 顺序分库事务执行。校验冻结引用、触发器、旧账本、最小授权。禁止存量库 bootstrap、批量改历史额度或提前发送 partial。依赖就绪后逐服务核验，再原子切 Web，检查旧资源、私有访问、健康、日志与看板后恢复调度。

任一失败停止后续步骤，核对仍是本次版本，再逆序恢复链接、配置、二进制和原服务状态。兼容增量表保留。出现新写入先对账，数据库覆盖还原另行授权。记录真实回执，缺失时不得声明上线。

## 追踪

三条 AC 分别对应同号场景和任务。没有新增领域协议或权限。#54、#61 逐笔核对继续阻塞。
