2026-12-20 仅整合原始提交。

1.1 原树与验收树断言不符。按基线快进后两仓 HEAD 及 tree 与验收版本一致，diff --check 通过。

1.2 旧生成器 Workers=1 且无回测看板。快进后 test_configure 和 logging/test_backtests 共 7 通过。双槽和容量证据见同一树 RC6 报告。

1.3 旧版 e782e5e 基线守卫返回 3；test_cutover 回放原直切分支，观察到 switch != stop、resume != rollback。增加恢复点及冒烟分支，python3 -B -m unittest test_cutover 两项通过。迁移及回滚按 RC6 同树演练，独立导出后复跑。
