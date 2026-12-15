# 2026-12-16 追加修复
QuantLab 7f20c6b，树 22e48873eddbf85213e8717a03c5731288e3eb31，同一提交导出 /private/tmp/ql-coverage-1216/test 编号 1 和 build 编号 2，命令和锁文件见 gates.json。独立测试 isolated、isolatedpg 通过，TestResearchRun 5.64 秒。生产前尚未验证真实客户端并发。
- AC-2.1 交易所日历完整且只有休市日缺行通过，撤销记录、开市冲突、预热不足和缺行情拒绝。
- AC-2.2 明示两个标的覆盖默认单标的，空值、非法、重复代码均拒绝。指定样本隔离旅程完成两个任务并出报告，未决操作零。
- AC-2.3 PostgreSQL 持锁时一秒内返回 503 与 Retry-After，不返回凭证。解除锁后刷新成功，旧令牌事后重放仍撤销。
