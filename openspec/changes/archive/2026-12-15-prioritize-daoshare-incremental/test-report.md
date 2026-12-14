## 环境与版本
2026-12-15 Go 1.25.0，294b18ace708b775477c5fca775eb35a452c0752，树 2790aabc28331856719e4e404de8209e1c522348。基线 fe5db40，实际在用回填程序 aa209afc 和三个历史单元与源基线对应。独立导出构建 2、测试 3。首次测试 1 继承交叉编译变量出现 exec format error，不算通过，另起新导出复验。
## AC、场景、命令、预期、实测、结论与证据
go test -tags breadthfeed -count=1 -v ./cmd/market-backfill ./app/market/infrastructure/postgres/market_ingest
本机一次性 PostgreSQL 独立测试库，30 项通过，未跳过。日志 /private/tmp/ql-priority-294b18a.t3.log。AC-01 窗口起止、预算与定时器配置，AC-02 近年优先和 120 上限，AC-03 重试、板块边界与断点续传均符合预期。两个安装脚本通过 bash -n，go vet 通过。Linux amd64 构建和摘要命令见 gates.json。原包 history.tar.gz SHA256 53958e57575406d8a743bb1ace54f18ccb95a147d386e322f16eb4cdf3945815。
## 遗留风险及复验
未在线替换程序，切换前须验证 systemd 单元和磁盘、检查无运行实例。生产手动补采使用已上线旧程序，不能算本候选实跑。上游空批仍需保留查漏。
