# 持续回测验证
f98b2a3193c4c48767da6a4ebb342da3e06576e3，基线 69d6ada1eceb6e8d1becacfd82560d9e322a7f05，树 a8e5472bf5a4ce8b7e7b698639cbb94b37d75d75。独立导出 1/2，复核 dev 后 3/4，Linux 服务及探针字节复现。go.sum a4a05f77d4f65d917b8f7bc4c426392f9c6b74a3048982dce7ddd875add72c44。
- AC-01 大小任务分流、父取消，三小时封顶。AC-02 周期任务取消和异常后重试，生产时间单列。
- AC-03 历史边界、零量禁成交、冲突排除、原始签名回归。因子无数据库对应值仅登记覆盖，原价不改。单源未知停牌不补造报价。
- AC-04 本金变动拒绝。正式任务执行和报告对照单列 release.md，未在隔离回归中重复消费额度。
go test -p 4 -count=1 ./... && go vet -p 4 ./... && sh app/mcp/test-postgres.sh && MCP_HOLD_PROBE=1 sh app/mcp/test-postgres.sh && MCP_RESEARCH_PROBE=1 sh app/mcp/test-postgres.sh && (cd scripts/market-data && sh test_reconcile.sh) && (cd scripts/market-data && python3 -B -m unittest test_stages test_pack_limits test_compare_years)
五包 race 检查通过。Linux 构建命令
export GOOS=linux GOARCH=amd64 CGO_ENABLED=0 COPYFILE_DISABLE=1;mkdir bin;for s in backtest mcp; do go build -trimpath -o bin/$s ./app/$s;done;go test -c -trimpath -o bin/probe ./app/backtest/internal/svc;tar --no-xattrs -czf sustain.tgz -C bin backtest mcp probe

复测 2230ccf9d5f54bf8886be11c7566fa321d824c3e，独立 5/6，发布基线复查 69d6ada 未变。树 45a5e0a20bfb54aed72053f09653867b1f0a586f，命令和依赖与上轮一致，覆盖服务默认复权参数尚未写入任务时的入口分流，定向、全仓及五包竞态复验通过。
