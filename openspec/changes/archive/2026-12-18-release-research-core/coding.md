# 六项移植与回归
1.1 git merge-tree --write-tree 对 bf1962a 和最新 dev 报七个冲突。以 7b44942 为准吸收 5f881f3、71ef78c、fce7a80 和 6177510 的必要实现，保留已上线协议，重新生成 pb 并逐项核对。无合并提交。TestResearchRun 仍验证旧客户端和显式本金。
1.2 对比六个运行摘要与 dev 的 CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath，六个全一致的假设失败。仅 mcp、backtest、strategy 完全一致，另三项与前期现场记录相符。仅更新可复现的三个程序，独立 Formula 由调用方内嵌编译补充。两次核实可回退基线。
1.3 旧联合交付包含八份迁移且历史开盘表缺失。剥离新表、无证据市场宽度和行业函数，保留缺失拒绝，未改 SQL 迁移。TestVerifiedHistorySQL 用独立 PG16 校验历史依据。
1.4 旧契约 TestFeeOptionsSchema 拒绝五个字段，历史模式原报告显示固定零税，TestDailyReadiness 缺少带条件支持说明，原持仓规则拒绝。引入签名费率、按成交日卖出税、15 个持仓账户变量和角色约束、FILTER 起点证明。go test ./app/backtest/internal/server ./app/mcp/contracts ./app/mcp/interfaces/transport ./app/formula/research ./app/backtest/internal/svc 通过。成交日 2023-08-25 和 28 测试分别为 10 和 5 元。historical 为显式选择，区间 2020-01-01 至 2026-12-16。
1.5 TestResearchRun 先报 missing actionable gap example，再报 expected PRICE_GAP audit, got ok。SQL 同快照返回最多八例，复用原审计表仅存受控错误码，失败无提交凭证。完整研究时间线需要新增存储，不纳入。两项回归通过。
1.6 旧六服务全量脚本不满足只更新三个服务，前后端分别从干净版本测试。前端 node --test scripts/*.test.mjs 47 项通过，npm run build 通过。sh app/mcp/test-postgres.sh 及 MCP_HOLD_PROBE=1 模式均通过，覆盖旧结果、签名漂移、重复提交、HOLD_DAYS 保存回读和历史模式报告。三服务使用单独构建与原子恢复，交付前再做文件恢复比对。
