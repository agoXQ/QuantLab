1.1 TestLongWindow 和 TestWindow 断言缺少长作业时限，增加受父取消约束的三小时窗口，普通任务保留原配置。
1.2 TestWarmSerial 预期两次调用得到零次，增加周期串行预热与退出取消。
1.3 TestTimeline 边界失败、TestHistoryWindows 零量限制缺失。时间区间过滤、来源签名隔离、原价因子核验和零量拒单。
1.4 TestCompare.test_capital 未拒绝本金变化，增加策略参数和金额检查。
以上隔离定向测试和相邻包回归通过。生产核验待执行。
1.3 入口补测 TestDefaultBeforeSnapshot 复现空字段，改为直接读取同一服务配置，再验证指定池和严格模式未改变。两包回归通过。
