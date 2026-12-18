# 分项证据
1.1 test_absence_is_not_zero 旧实现 single 非 gap，补入新分类，空量价需第二来源或明确停牌且同前实价。test_anchored_status 新增失败后修复并验证重复量和次日参考。test_wide 与 test_retired 六例通过。
1.2 TestWideBoundary 原拒绝开放区间。新版按哈希兼容两版及开放日期，TestDatedPool 覆盖退市、未来和去重。pkg/replaydata 和 backtest/application/backtest 通过。
1.3 TestWideQuality 原缺交叉验证占比。添加分子分母和排除数，日期按 PostgreSQL 日偏移压缩，保留旧行摘要。隔离 1200×242 传输从 20617200 降至 18874800，TestColdWide、TestCoverageCompatibility、TestCoverageCodeSets 通过。保留零回收压力测试，禁止推算换股及现金。
1.1 完整生成测试暴露 002500 20200617 停牌重复成交量，TestActualRetired invalid halt。仅在 trade 保留量，重建后 TestActualRetired 通过。688766 20251126 状态冲突保留缺口。
