# 实现核对
1.1 TestStageHistory 原先允许反向价格和错误时段，修正 dailyKey，单日只补无版本无批次日期，复用互斥锁、预算和分页，行情包回归通过。
1.2 已有负因子拒绝，原来无法限制单日增量写入和避免启动 DDL。新增 append-session 和 OpenExisting。回归含冻结停牌与历史数据验证。
1.3 TestStageCache 初始丢失排除集，按事务快照、输入与模式保留单条独立序列化结果。TestSupplement 验证撤销修订失效。冻结提交仍重读。
1.4 test_stages 原先放过本金与样本错配，配对校验后拒绝，回归通过。
1.5 TestStageYears 原先无年度响应，按上年末权益衔接并取正收益金额集中度，复核 120 到 108 为 -10%。
