# 固定池与退市样本复核
提交 583caac617574ff7b8d120a70765d8661d816d6d，独立测试 1、构建 2，树 9a91ac97ca2a9d378b452ae088302c045907af89。go.sum a4a05f77d4f65d917b8f7bc4c426392f9c6b74a3048982dce7ddd875add72c44。全仓 Go、vet、独立 PostgreSQL、五包竞态、Python 检查及历史数据包解码通过。
- AC-01 206 个区间退市身份，169844 条正常交易、7179 双源停牌、4120 单源停牌。另 7 日冲突未补造。199 只区间日线通过离线检查。
- AC-02 退市前保留、当日或之后首个交易日零回收清账、重复执行不增减现金、释放持仓及交易计划预留。未假设可卖出或有实际补偿。
- AC-03 同口径相邻因子变化相对容差 0.0002。168714 对一致（含不变），4 对变化分歧，12432 无法比较。广域独立抽查库中 BaoStock 事件与 1042 天补充因子，2873 只有可比较值，2669449 对一致（其中 8274 对有变化），14 对分歧。两个口径不能相加。
- AC-04 1200×242 交易日聚合两轮 242.54/237.91 毫秒变为 231.06/226.48 毫秒，字节和摘要一致。限价查找 155.2→35.09 ns/op。以上非生产全链路。
- AC-05 固定池 4205 只保留 37、38 的有效股票池，预检均 1455 日且未排除，正式回执见 release.md。
- AC-06 分数仅衡量样本保留率。分母零及越界有所保护。
go test -p 4 -count=1 ./... && go vet -p 4 ./... && sh app/mcp/test-postgres.sh && MCP_HOLD_PROBE=1 sh app/mcp/test-postgres.sh && MCP_RESEARCH_PROBE=1 sh app/mcp/test-postgres.sh && (cd scripts/market-data && sh test_reconcile.sh) && (cd scripts/market-data && python3 -B -m unittest test_stages test_pack_limits test_compare_years test_retired) && go test -race -p 3 -count=1 ./pkg/replaydata ./app/backtest/application/backtest ./app/backtest/internal/server ./app/backtest/internal/svc ./app/market/infrastructure/postgres && QL_VERIFY_BOOK=/private/tmp/ql-retired.HcTt3uPP/retired.gz go test -count=1 ./pkg/replaydata && sh /private/tmp/ql-retired.HcTt3uPP/pg.sh
export GOOS=linux GOARCH=amd64 CGO_ENABLED=0 COPYFILE_DISABLE=1;mkdir bin;go build -trimpath -o bin/backtest ./app/backtest;go test -c -trimpath -o bin/probe ./app/backtest/internal/svc;python3 -B scripts/market-data/retired.py /private/tmp/ql-retired.HcTt3uPP;cp /private/tmp/ql-retired.HcTt3uPP/retired.gz bin/;test "$(shasum -a 256 bin/retired.gz|cut -d' ' -f1)" = e28fdf54ecb0a674d19b2e5cfb337881ef64beecf158f96416fa5c901cc10622;tar --no-xattrs -czf deploy.tgz -C bin backtest probe retired.gz
