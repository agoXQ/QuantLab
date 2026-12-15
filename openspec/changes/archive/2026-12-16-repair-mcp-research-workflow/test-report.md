# 2026-12-16 研究工具修复独立验证
QuantLab 5702596431610825b236b36d808a9746984e481e，树 ff0485642a0fe00d0eca46f431f499bde3fbe2ad。/private/tmp/ql-workflow-1216/test 为导出 1，build 为导出 2。命令及依赖见 gates.json。服务包与隔离 PostgreSQL 测试通过，日志 isolated 和 isolatedpg。开发树 go vet 通过。
- AC-1.1 通过。TestResearchRun 5.54s，预检、创建各延迟 2.1 秒。TestResearchBudget 验证领取保护与计费，独立数据库旅程两个私有版本和两份完成报告，未决命令 0。原两秒方法上限测试已转绿。临时合成库 1000 股、261 交易日和 60 日预热，旧新计数、指纹相同，单轮 695/509ms，非生产吞吐估计。第一次测量脚本缺环境变量，修复后另补齐周末日历，见 fullcal.log。
- AC-1.2 通过。嵌套工具定义和从 research_guide 读取 JSON 后直接 strategy_preview 的回归通过，表单旅程通过。
- AC-1.3 通过。隔离 TestLifecycle、TestExpiryAndLogin 覆盖缺省和显式资源刷新、空值、错配、重复参数、过期、轮换与重放撤销。
- 生产验证尚未执行，当前 Codex 的真实刷新、行情完整度及收益对比另行记录。没有以隔离结果推断线上数据可用或收益改善。
