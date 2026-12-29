## 第三代 TestChartWindowHTTP 原始回归

第二轮换代后的后端 cc63a9fc446f4af03e186c57512642f207a8da0e，隔离导出运行 5，树 1e02dfdaaae484d23e153a6297b78e81c2be96ec，目录 /private/tmp/qlq-redesign-be-cc63a9fc44-test-01。已按主仓 review.md 和 isolation.json 核对第三代导出，与第 6 次构建导出同树。当前工作树和测试导出的窗口测试、查询实现、SQL 及依赖锁对照结果见 verified-inputs.log.txt。

从第三代绑定树执行，inspect 有效版本 v1.0.0 aec43e9，test 返回 allowed=true。

    python3 scripts/devflow.py inspect --root . --json
    python3 scripts/devflow.py inspect --root . --change redesign-stock-quote --change-root /Users/agoxq/Documents/Project/QuantLab --json
    python3 scripts/devflow.py check --root . --change redesign-stock-quote --change-root /Users/agoxq/Documents/Project/QuantLab --action test --json

预期 3 只股票、5 组指标、每组 2 次，共 30 次。每次 HTTP 200、240 行、对应分组字段和值准确，耗时小于 2 秒。保留原始 Go 测试、索引、SQL 与超时。只运行本项及其本机配套 RPC。固定临时容器 qlq-1229-r3-pg，核实完整 ID 及 127.0.0.1 端口映射，新增专用 breadth_test 空库，原始夹具 5000 股 × 240 个交易日。RPC 使用本地临时环境文件所提供的连接参数，日志不含明文口令。

脱敏命令见同目录三个脚本。compile.sh 和 fixture.sh 并行执行，后者为仅适用于全新测试库的一次性建库流程。导入成功且 ANALYZE 完成后执行 window.sh，核对 5191 端口空闲及启动后监听者为本次回环 RPC。日志见 compiler.log.txt、schema.log.txt、fixture.log.txt 及 run.log.txt。

首轮通过。总用时 1.47 秒，全部 30 次断言通过。每次 HTTP 200、240 行且各字段及对应值正确。最慢 688017 第一次 flow 为 274.286541 毫秒。原始输出为 window-1.log.txt。本轮完整原始夹具共导入 8,400,960 行并完成 ANALYZE，未手动清缓存，不据此推断生产或其他负载下的耗时。已停止专用本地 RPC 8423，临时容器由主流程在复验完毕后核对 ID 停止，已清理本轮连接文件。
