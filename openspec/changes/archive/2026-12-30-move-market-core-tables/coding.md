# 三表直接迁移实施记录

1afd8656cb039a625219f03e05237a8f6fa3de7e，基线 b8af50d192fc98d56ace75e11f5aaf3951988ad0，第 1 代专属工作树。运行目录 `deploy/production/market-space/core`。仅新增工具、测试和维护说明。每步测试均为本地小样本或临时文件，未使用生产数据做演练。

| 任务 | 预期行为失败 | 最小实现和回归 |
|---|---|---|
| 1.1 | `python3 -B -m unittest test_safety.Preflight` 对错误目标、额外索引和无效审批参数未抛出 ValueError | safety 校验九对象、设备与制品指纹。两项通过。 |
| 1.2 | `python3 -B -m unittest test_safety` 允许第二把锁、过期窗口和余量不够的迁回，8 个失败子例 | 预算、非等待文件锁、任务和时限保护，6 项通过。test_host 再覆盖取消会话、定时、逆序和步骤。 |
| 1.3 | `python3 -B -m unittest test_backup` 中限额、快照与缺索引、损坏数据三项未拒绝 | 受限目录、一致快照、结构和三表压缩备份、逐表解码 SHA，6 项与 lab_backup.py 通过。 |
| 2.1 | test_moves 先见 NOWAIT 与前缀不满足，lab_moves.py 的 atomic、steps 初次均不能实现预期迁移 | 原生五步事务、附属存储、锁内数据和目录复查。PG16 验证前两批原子失败、忙锁退出和五步位置。 |
| 2.2 | test_increment 判断错误，PG16 回读 0 行而非 3 行。空行情也曾误报成功 | 新连接复核、历史与增量、真实股票和价格、业务及调度检查。新增日与旧摘要均验证。 |
| 2.3 | test_reverse 与 PG16 反向调用被拒。test_runner 对前次未知或不同版本未阻止下一步，未检测旧会话 | 实现最新数据反向、断连判定、512 种组合、前序回执和会话退出检查。PG16 模拟提交前后断开，保留新增日。 |
| 3.1 | `python3 -B -m unittest test_cleanup` 初始 10 项中 7 个断言失败，预览与执行均返回 blocked | 双盘身份、48 对恢复入口、替代文件与引用、失败恢复和空清单。15 项通过。 |

错误输入和预期行为失败计入红灯。环境、单次编辑语法错误没有计作红灯。回归使用 `python3 -B -m unittest discover` 及 lab_backup.py、lab_moves.py、lab_runner.py，44 项单测和 10 项断网 PG16 测试通过。[输出](evidence/core-regression.txt)。完整的生产主机、外部依赖、实际锁时长与真实增量仍须上线时复核。
