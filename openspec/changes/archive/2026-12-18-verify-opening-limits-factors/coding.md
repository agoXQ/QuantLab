# 2026-12-18 开发记录
1.1 TestOpeningRestrictions 原本触板买卖均成交，TestSupplement 原本无开盘证据。按未复权开盘价、方向及有效修订冻结命中。重跑通过，撤销修订、正常开盘、旧冻结回放通过。
1.2 TestRejectNonFinite 原接受 NaN 与无穷，比例测试原无法区分事件差异。增加正有限约束和相邻变化率对照。Go 与 Python、PG 等比及撤回测试通过。
1.3 原核对窗口未按上市交易日裁剪，增加 window 和跨年分段核验，Python 窗口、PG 重放、原始表不变验证通过。抓取重连最多一次。
1.4 旧链路未校验开盘限制且存在错误成交。补生产只读探针和冻结回归。TestVerifiedHistorySQL、TestSupplement、TestFrozenHalt 通过，生产 E2E 留待发布后记录。
