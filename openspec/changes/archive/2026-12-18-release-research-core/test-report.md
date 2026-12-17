# 2026-12-18 研究核心验收
同一提交 a95551b551b537a75f673263d8a99345d88c1e07，树 e4d96bf0d4ac45df88f374827b8b86639b9c164b。第 1 代测试导出 1、构建导出 2。Go 1.25.0，go.sum a4a05f77d4f65d917b8f7bc4c426392f9c6b74a3048982dce7ddd875add72c44。
`go test -p 4 -count=1 ./... && go vet -p 4 ./... && sh app/mcp/test-postgres.sh && MCP_HOLD_PROBE=1 sh app/mcp/test-postgres.sh` 全部退出 0。无测试文件和条件跳过不计通过。TestResearchRun 两次分别为 5.72、5.88 秒。额外独立 PostgreSQL 16 TestVerifiedHistorySQL 通过，四包 race 覆盖 formula/research、backtest/application/backtest、backtest/internal/server、mcp/interfaces/transport，均通过。

|验收点|结果|
|---|---|
|AC-01|七冲突逐项移植，签名和十万元入库、报告通过|
|AC-02|六进程与历史回执逐项比对，三服务与本次基线构建逐字节相同。保留其余三服务|
|AC-03|无迁移变动，空历史、无效引用受阻，旧参数兼容。未计入真实供应商补数或完整开盘状态|
|AC-04|FILTER 有完整历史预检通过，未验证上市历史不放行。持仓规则预览、保存和报告通过，禁用位置被拒。自定义费用及历史印花税报告、日期边界、旧固定模式兼容通过|
|AC-05|注入缺失交易日后预检拒绝，样例、原因及原审计记录一致，无凭证。独立研究历史页面和重试链未上线|
|AC-06|前端 3f8b9b6 47 项及构建通过。旧版报告、成交与成本样例回归。生产历史汇总见发布记录。三程序在独立临时目录新旧替换并还原，逐个 cmp 和摘要均相符|

`export GOOS=linux GOARCH=amd64 CGO_ENABLED=0 COPYFILE_DISABLE=1;mkdir bin;for s in strategy backtest mcp; do go build -trimpath -o bin/$s ./app/$s;done;tar --no-xattrs -czf research.tgz -C bin strategy backtest mcp` 通过，research.tgz SHA-256 c3e06ebab4a06f1285f6c2059b429099f03b81e318f3e16f8ac137cbfe475e60。未进行全市场性能承诺。旧 Web 固定税率字段不能完整表示分段税率，以 MCP 报告配置为准。无模拟收益转入生产。独立服务 Formula 的函数目录仍为原版。
