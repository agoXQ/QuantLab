# 验收报告
2026-12-18 9da66cafacdfff2d527064eab8ca66a2f7961f6a，导出测试 1 与构建 2 同树 a70a86dea599a1023bfb482784d72965cc84d137。Linux amd64 CGO 关闭。go.sum a4a05f77d4f65d917b8f7bc4c426392f9c6b74a3048982dce7ddd875add72c44，scripts/market-data/requirements.txt cbbb6864690e01f5d906b2180c0ebbd50820c763f792ac1012b45c0141882e41。
- AC-01/04 一次性 PG16 TestSupplement 核验严格缺口、上市前日期、签名、变化阻断与非复权限制，旧路径保留。TestVerifiedHistorySQL 旧版历史依赖验证通过。
- AC-02 TestFrozenHalt 双向拒单，现金 500 加 100 股按 8 元估值为 1300。无开盘封板、临时停牌推断。
- AC-03 迟发指数的双源匹配、休市、单源和撤回分支通过。仅显式研究模式允许日终重建。生产日期与真实指纹见发布记录。
- AC-05 Python 9 项单测与独立 PG16 采集、上市日重跑和冲突回滚通过。全仓 go test、vet、市场 PG 与 Backtest 三包 race、三轮 MCP 集成通过，TestResearchRun 分别 5.82、5.81、12.96 秒。覆盖兼容基准 5500 × 242 为 2.304 秒，未测带补充数据的生产全市场 P95。程序解包替换与旧版摘要回退一致。
```sh
go test -p 4 -count=1 ./... && go vet -p 4 ./... && sh app/mcp/test-postgres.sh && MCP_HOLD_PROBE=1 sh app/mcp/test-postgres.sh && MCP_RESEARCH_PROBE=1 sh app/mcp/test-postgres.sh && (cd scripts/market-data && sh test_reconcile.sh)
export GOOS=linux GOARCH=amd64 CGO_ENABLED=0 COPYFILE_DISABLE=1;mkdir bin;go build -trimpath -o bin/backtest ./app/backtest;go test -c -trimpath -o bin/probe ./app/backtest/internal/svc;cp scripts/market-data/{incremental.py,reconcile.py,quantlab-verified.service,quantlab-verified.timer} bin/;tar --no-xattrs -czf verified.tgz -C bin backtest probe reconcile.py incremental.py quantlab-verified.service quantlab-verified.timer
```

## 增量脚本补丁
首轮生产增量真实运行未通过，原 AC-05 结果仅限当时隔离场景。第二代基于实测 9da66ca，修复 f9fd04f，测试 3 与构建 4 同树 42d734d20226ae667ee46e73ca7c7d65625eb851。执行 cd scripts/market-data && sh test_reconcile.sh，10 项断言和临时 PG 通过。重连一次且写入一次。TestSupplement、TestVerifiedHistorySQL、TestFrozenHalt 复测通过。构建 python -B -m py_compile scripts/market-data/incremental.py && install -m640 scripts/market-data/incremental.py incremental.py，与测试源文件逐字节相同。
