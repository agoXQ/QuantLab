# 2026-12-18 本金版本验收
QuantLab 第 1 代工作树 /Users/agoxq/.codex/worktrees/ql-capital-1218/QuantLab。提交 195fb494da24d4fd0df8d0a1d21f205a297de6d1，树 06f73ef850cd54d17060d03c5d7e06abc4ceed22。
独立导出 1，Go 1.25.0 darwin/arm64，go.sum a4a05f77d4f65d917b8f7bc4c426392f9c6b74a3048982dce7ddd875add72c44。
`go test -p 3 -count=1 ./app/mcp/... ./app/backtest/... && go vet -p 3 ./app/mcp/... ./app/backtest/... && sh app/mcp/test-postgres.sh` 退出 0。独立 PostgreSQL 环境七项 Research 测试全部通过。

|检查|实测结果|
|---|---|
|AC-01 通过|Schema 和金额解析覆盖 0.01 元、10 万、100000.01 元及上限，拒绝空值、非正、超精度、越界，缺省仍 100 万。|
|AC-02 通过|签名有效，改分值或剥离字段验签失败。金额不同预检摘要不同。模拟旧端返回默认来源或金额不符时拒绝，未部署混合版本实机。|
|AC-03 通过|TestResearchRun 5.70 秒，十万元任务与报告一致，幂等、取消、交易计划和股票池回归通过。隔离目录先替换程序再还原，两个新旧文件逐字节比对一致。|

独立导出 2，`export CGO_ENABLED=0 GOOS=linux GOARCH=amd64 COPYFILE_DISABLE=1; mkdir bin; for s in mcp backtest; do go build -trimpath -o bin/$s ./app/$s; done; tar -czf capital.tgz -C bin mcp backtest` 通过。
仅含 Linux amd64 静态程序 mcp 与 backtest。capital.tgz SHA-256 为 940c9d4a05c5408e6492f474909b82a44b208fb6437126eb929362714c8a0753。
上线前保留现场核验。服务重启可能中断连接，客户端缓存工具契约时需要重新连接。行情缺口仍会阻止预检。未发起生产回测。
