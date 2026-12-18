1.1 test_stop 单源和双源混淆。加入来源冲突和原价校验，TestInvalidBook、TestRetirementMerge 回归通过。
1.2 TestRetireZero 退市未清空及 TestRetiredBook 预留未释放。移除持仓及关联决策状态，不改现金，重复调用无副作用。
1.3 test_scale 因子基期变化识别失败。相邻比值比对并列出分歧，不覆盖原价。
1.4 TestColdPacking 逐行可变参数转换断言失败。替换为数值行并改善限价定位。隔离 1200 股 242 日与旧摘要一致，逆序查找回归通过。
1.5 test_fixed 未识别相同池，改为排序去重后验证精确身份，生产 41/42 预检摘要等于 37/38。
1.6 TestQuality 3/4 分母未生效，加入取整及越界保护。
定向回归通过。原始响应保留在隔离区，不提交到 Git。
