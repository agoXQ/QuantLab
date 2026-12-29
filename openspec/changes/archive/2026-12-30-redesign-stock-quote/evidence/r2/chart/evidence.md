## TestChartWindowHTTP 二代补验

后端 QuantLab 第 2 代，候选 9d50e16c079cb68c9740c16cfba04108dd706d8f，测试导出运行 3，/private/tmp/qlq-redesign-be-9d50e16c07-test-01。已比对工作树与导出中的窗口测试、夹具、依赖锁和原查询文件。见 verified-inputs.log 和 compiler.log。

从绑定树执行以下检查，inspect 有效版本为 v1.0.0 aec43e9，test 返回 allowed=true。

    python3 scripts/devflow.py inspect --root . --json
    python3 scripts/devflow.py inspect --root . --change redesign-stock-quote --change-root /Users/agoxq/Documents/Project/QuantLab --json
    python3 scripts/devflow.py check --root . --change redesign-stock-quote --change-root /Users/agoxq/Documents/Project/QuantLab --action test --json

预期 3 只股票、5 组指标、每组重复 2 次，共 30 次。每次 HTTP 200、240 行、对应分组字段和值准确，耗时小于 2 秒。原始 Go 测试未改动。窗口数据全部由本批测试专用库 breadth_test 提供，使用 5000 股、240 个会话，保留原始索引、SQL 和 2 秒超时。

首次查库提示库尚不存在，按指定范围在本机 qlq-1229-r2-pg 内新建该库，确认空库后初始化。运行对应脚本的命令保存在同目录。fixture.sh 与 compile.sh 并行执行，前者为一次性建库流程。schema.log、fixture.log 分别记录建表与完整夹具。window.sh 在导入和 ANALYZE 都成功后才启动本机临时 RPC 并验证 5191 监听者为该进程，执行结束立即停止。

首轮 TestChartWindowHTTP 通过，耗时 4.21 秒。30 请求均在限制内通过全部断言，最慢为 688017 首次 flow 730.404083 毫秒。本轮未触发超时复测。该结果只代表本次新建库、完整夹具加载及 ANALYZE 后的样本，未额外清缓存，不推断生产或任意负载下的稳定性。原始输出见 window-1.log。run.log 记录监听者与退出操作。窗口调用结束后停止了专用 RPC（PID 51042），容器留给主控。全程无仓库或导出源码改动。
