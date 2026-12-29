## 第四代 TestChartWindowHTTP 原始回归

候选 41287977803a758fad1d9b28837e0d93ef4be2c6，后端导出运行 7，树 66bc3231418785e43e1495d3adf54478065d40da，目录 /private/tmp/qlq-redesign-be-4128797780-test-01。核对主仓 review.md 及 isolation.json，与运行 8 构建导出同树。窗口测试、查询实现、SQL 及 Go 依赖锁在第四代绑定树和导出源码中逐文件一致，摘要见 verified-inputs.log.txt。

从第四代绑定根运行以下检查，inspect 有效版本 v1.0.0 aec43e9，test 返回 allowed=true。

    python3 scripts/devflow.py inspect --root . --json
    python3 scripts/devflow.py inspect --root . --change redesign-stock-quote --change-root /Users/agoxq/Documents/Project/QuantLab --json
    python3 scripts/devflow.py check --root . --change redesign-stock-quote --change-root /Users/agoxq/Documents/Project/QuantLab --action test --json

预期 3 只股票 × 5 种分组 × 2 次，共 30 次。每次 HTTP 200、有 240 行、分组字段和值准确，耗时小于原始 2 秒。保持原始 Go 测试、索引、SQL 和超时不变。只运行本测试和本地配套 RPC。固定容器 qlq-1229-r4-pg，核对完整 ID 及 127.0.0.1 端口映射，只在新建的专用空库 breadth_test 导入 5000 股 × 240 个会话的完整样本。

脱敏命令见同目录 compile.sh、fixture.sh 和 window.sh。前两个脚本并行执行，fixture.sh 仅适用于一次性新建空库。导入和 ANALYZE 完成后执行 window.sh，核对 5191 端口空闲及启动后监听者为本轮 RPC。保留 compiler.log.txt、schema.log.txt、fixture.log.txt 和 run.log.txt。

首轮通过，用时 2.40 秒。30 次请求均为 HTTP 200、240 行、分组字段及值无误，全部小于 2 秒，最慢为 688017 首次 flow 457.845292 毫秒。原始输出见 window-1.log.txt。合计导入 8,400,960 行并完成 ANALYZE，没有手动清除缓存，此次结果不能推断生产或其他负载下的耗时。回环 RPC 19190 已停止，临时容器已由主流程核对身份后停止并清理连接信息。
