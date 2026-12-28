# v4 分窗观测与服务合流

2026-12-27，专属树 generation 1，起点 `0fc5aa0`。以下为各行为的首个有效反例、修正与复核。命令相对专属树，数据库地址从专用环境传入。每个发生写入的服务用例使用独立新建的隔离合成库。

## 17.1 · AC-3.1 逐窗标量

`go test -count=1 -run '^TestWindowSinkIsLocalAndSynchronous$' ./pkg/replaymetrics` 的[反例](sink-red.log)中事件为空。接入按尝试上下文传递的同步标量值，验证关闭时、不同上下文和计数副本的隔离性，[复验通过](sink-green.log)。分窗执行和解码事件分别见[执行器](runner.md)与[读取器](decode.md)。

额外复核用 `go test -count=1 -run '^(TestSegmentDecodeCounters|TestReplayWindowAliasMeter)$' ./app/backtest/infrastructure/frozen ./app/backtest/application/backtest` 暴露了[两个计量盲区](observe-red.log)。两窗原始解码应为 12、4 行，第二窗命中一次后缀。原计量仅给出请求总数。末 61 行通过三下标切片仍引用整数组，按容量判断会漏报。现在解码及消费后缀各自记录标量，逐股复制时当场比对保留切片起点与源后缀地址，向 afterTail 返回实际别名数，观察者不保存指针。第一次接线的[编译错误](observe-green.log)仅用于排错。修正后 `go test -count=1 -race -run '^(TestSegment|TestReplayWindow)' ./app/backtest/application/backtest ./app/backtest/infrastructure/frozen` [通过](observe-green2.log)。

## 19.3 · AC-1.1、AC-2.1 混排回退

在[跨页和异常分组用例](decode.md)之外，`go test -count=1 -run '^TestSegmentMixedSpare$' ./app/backtest/infrastructure/frozen` 捕获了[零额度下 15,840,000 字节计划外容量](mixed-spare-red.log)。有窗口所有者的逐行回退改为走受控组装，精确扩容。无所有者的普通追加保留原路径。用 `go test -race -count=1 -run '^Test(Segment|Window|BoundedGob|ReaderWindow)' ./app/backtest/infrastructure/frozen` 复测零额度和 2 MiB 额度，[通过](mixed-spare-green.log)。

## 20.1、20.2 · AC-1.1、AC-1.2、AC-2.2、AC-3.1 服务、生存期与并发

以 `MCP_TEST_DSN` 指定空库，分别执行两条命令。夹具只在测试中插入，未增加服务开关。

```sh
go test -race -count=1 -tags=integration,replaybench -v ./app/backtest/tests -run '^TestWindowBatchIsolation$'
go test -race -count=1 -tags=integration,replaybench -v ./app/backtest/tests -run '^TestWindowConcurrentCancellation$'
```

- 20.1 通过 `replaymetrics.Without(ctx, "detach")` 注入交接关闭，[三窗没有两次交接](life201injected.log)。恢复真实路径后[通过](life201green.log)。同池五项准备一次，有五个独立凭证和六个内容块，改变公共行情后取消其中一项，验证其余四项报告、扣费、终态释放和重复投递。首次建模时误把五个凭证当成一个、到期回收的时间设置及一次外键失败仅为夹具调试，[校准](lifecal.log)、[到期](lifetest.log)和[外键](life201red.log)均不充当行为失败证据。
- 20.2 在加载屏障处保留两个读者，重叠一次额外预检和取消。模拟清理不完整时[泄漏计数 132,608 字节](life202injected.log)。恢复清理并核对释放、同伴、输出、收费后[通过](life202green.log)。进程额度竞争见[读者竞态记录](decode.md)。进程同时段高水位另由 D22 双请求测量，不把独立时间点峰值相加。
- [初次服务回归](../reg1.log)另含预后校验、损坏、缺块、超时、修订、重试、策略及逐笔轨迹。独立空库补测 [frozen 完整包](fullfrozen.log) 和 [TestDecisionPostgresClaim](claim.log)。复验命令见 [regress.sh](../regress.sh)。

## 21.2 · AC-3.1 独立增量

在 `scripts/` 运行 `python3 -B -m unittest -v test_replay_read_bench.WindowIncrement`。原 D22 已能阻断错误基线、布局缺失、预跑漏算、采样延迟、CPU 上升和暂存转移。增加对新候选工件、路径、密集行数和预跑的变异后，[10 个断言失败](increment-red.log)。为声明 window_v4 的增量计划核对固定程序、合成输入和默认组合，所有预跑同查。普通入口与基线不得出现研究专用计数。原 D22 资源门槛不变。运行 `python3 -B -m unittest -v test_replay_read_bench`，[9 项通过](increment-green.log)。判定器测试与实测是否达标分别记录。
