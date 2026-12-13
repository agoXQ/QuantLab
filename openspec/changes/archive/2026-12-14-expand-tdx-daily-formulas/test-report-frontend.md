# QuantLab-FE 验收报告

## 环境与版本

2026-12-13 至 2026-12-14，Asia/Shanghai。前端基线 `8de3996cb5b5127379e7521bb6e844da6d3e836e` 上的工作树。测得 Vite 生产构建目录清单 SHA-256 为 `f80feab862fecee8685c7b691fe3841ab9270d4c7a22e10b860a5221c1d084a6`，计算方式见 [4.5 演练](./rehearsal-4.5.md)。Chrome 访问回环预览服务。真实联调用六个候选后端服务与干净 PostgreSQL 16。

## 实测

| AC | 场景和预期 | 结果 |
|---|---|---|
| AC-1.4 | 旧版回读原口径。复用异口径公式需确认，显式选择后新版本才使用兼容口径。 | 通过。保存、重新打开、试算与回测详情显示的口径一致。 |
| AC-3.1 | DSL 参考按页显示和按名字搜索，补全与诊断用当前口径目录。 | 通过。两目录缓存分开，旧响应无法覆盖当前诊断，未知字段显示所需数据。|
| AC-3.1 | 使用实际前后端执行一条兼容规则并回放。 | 通过。兼容与原口径信号分别为 2025-06-05 和 2025-06-09，次日成交。试算与选股结果和快照一致。 |
| AC-3.1 | 新前端遇到旧后端，应禁用兼容选择，已选兼容后发生回滚也无法写入。 | 通过。模拟回滚的兼容保存产生零策略写请求。实际混合制品四种组合见 4.5。 |
| AC-3.2 | 前视引用拒绝。固定快照重试后保持相同信号，补录未来和历史修订不能改变旧回放。 | 通过。固定快照为 16，修订后最新快照为 19，固定任务仍按原快照。 |

运行 `node --test --test-concurrency=1 scripts/formula-e2e.browser.mjs scripts/formula-profile.browser.mjs scripts/formula-dsl.browser.mjs scripts/formula-mixed-profile.browser.mjs scripts/formula-availability.test.mjs` 共 6 项通过。第一项使用真实后端和干净数据库，另三项浏览器测试使用可控回包，最后一文件包含两个公式可用性测试。修复供应商采集与 LONGCROSS 常量入参后，同一前端制品再次连接重新构建的候选服务复跑，6 项全部通过。TypeScript 与生产构建的同一制品证据见 4.5。本轮回归没有修改前端源代码。

## 待验收

PRD v2 复跑 `node --test scripts/formula-availability.test.mjs`，两项通过。沿用现有前端候选和浏览器联调证据。两项盘后函数随本次交付，客户端逐值复核例外见[主报告](./test-report.md)。产品验收按两仓当前候选版本绑定。
