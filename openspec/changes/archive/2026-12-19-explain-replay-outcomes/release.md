# 生产 Backtest d871665
基线 9736e01436a20d8ee1a4876556bb00a4c3cde131，现用 Backtest 1fc5af2416e84f8c25da9ecace31d68a7c9a93d9b74bd292021027aaa76bf5bd。双锁校验生产、服务摘要、容量、历史指纹和空闲。只增加预检派生表与失效触发器、窄视图和市场宽度校验、五个同步单元排队，替换 Backtest。无历史任务或备份写入。旧程序与函数定义保留在扩容盘 research-d871665-01/old。健康异常恢复旧程序，必要时停用新增排队配置并 reload，恢复原函数，派生表可留置，原版不读。同步遇差异阻断。
{"backtest":"78eaea234b62e9f0b703ff37802aceb417ee2a5bf2ffdae7f816e10b8e41ea5c","guard.sql":"e7a7dca2e464c30c778d3467c28078c51ca9ac7068176062f4cf5d7f0798cf00","levels.sql":"aa2e1dc89bc28497c19812ea96a03a8d80c3c9e95cddfc2745bbab0829532342","queue_ingest.py":"74beaf035d1c9cf8fc48117bfe9312bd7b05fc01b56c189c9972a9163964bf51","deploy.tgz":"81375273223ee416e163625fc4269683c7e5723190d62b4b902afbf3b7e51660"}
export GOOS=linux GOARCH=amd64 CGO_ENABLED=0 COPYFILE_DISABLE=1;mkdir bin;go build -trimpath -o bin/backtest ./app/backtest;cp deploy/breadth-input/guard.sql scripts/market-data/{levels.sql,queue_ingest.py} bin/;tar --no-xattrs -czf deploy.tgz -C bin backtest guard.sql levels.sql queue_ingest.py

## research-d871665-01
2026-12-19 01:03–01:05 CST。双锁重查 origin/dev、原程序、空闲、容量和历史摘要。293 条限价版本，失效计数0，398日复权因子校验以运行角色通过。五个 ingest 服务的 flock 排队及互斥验证通过。01:05:33 切换，01:05:35 Backtest 及 MCP 健康，原程序及原函数定义留置。生产未操作数据库备份。
AC-04 发布后历史摘要与发布前相同
job|50|d7de36300137ab045b67fd0d50367c41
report|44|027d827463f48e63f729cdd54aef6d7b
trade|31078|a011764af283127cd16cbc51e83a51d2
MCP 45–50 全部 ready，原 metrics 无变化，区间2025和整段切分一致。11803笔成本、闭合周期同离线核算。六组净损益 -94503.35/-73268.91/-74075.16/-66640.63/-67473.68/-49442.89。事后留出并非独立验证。报告与五组 CSV 已生成验证。
快照12272，另起2020-01-02至2025-12-31，5727证券、1455日与原股票池摘要相同。10万元 Research 缺104，排除15。异步一次约26s含客户端等待，复查直接可提交约9s，缓存预热日志61ms并非端到端。未新建回测。冷查性能未达到秒级；单次不代表 P95。未绕开 ETF 上游待到数据，定时排队稳定性仍需多轮观察。
市场宽度 01:06 手动验证已通过原冲突点。12月18日 adj_factor 无修订，ETF份额为空，不允许补造或强发宽度。01:15 正常历史任务持有新队列锁，但其启动 DDL 等待手动宽度只读核验，01:16:06 仅取消本轮长查询；宽度服务显示 failed，发布日仍为12月11日。锁等待清零，历史同步恢复，01:16:22 已有新修订。复查 Backtest、MCP active，历史摘要一致。仅记录制品健康和已验证组件成功，未将宽度刷新纳入成功结果。后续需要将宽度任务纳入互斥，提前检查必要数据，并复核数据源到达情况。
