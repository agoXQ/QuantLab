1.1 TestResearchFees 原实现空值失败。成交费用、期末市值和完整周期核对。TestPartialAndOpen、错误残差、费用不重复扣减通过。离线11,803笔核对。
1.2 TestResearchSplit 原无分段失败。年度按时间顺序，支持自定义范围、授权过滤及每日首收盘观察；TestFirstAndSplit、server 通过。
1.3 test_overlap/test_packed 原无等值规则及缓存失败。补充市场宽度398日按相同证券日历、数值精确比对、撤回和重复拦截；PG16 test_overlap、TestFrozenLevels 原始和缓存一致，源修订失效，命令排队渲染通过。
