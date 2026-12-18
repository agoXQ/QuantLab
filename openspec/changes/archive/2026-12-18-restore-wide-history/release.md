# Backtest 全市场历史样本
生产 dev 38a52966f88f604b7da6e3e264dcabebdf9b6458，服务 cb23ed443ff213b2da1d82212d2ea6ff7fbba126，候选 df6c758fe741d5c52be2671700bf8f1f5e6a5616。双锁内核验 Git、旧文件及配置哈希、挂载和空间、空闲与42个历史任务摘要。只切换 Backtest，保留 v1/v2 和原二进制，异常撤除 v3 覆盖并恢复旧程序。数据库及备份无迁移动作。
{"backtest":"68835905714c7b781ee423b2979450d984a3779a550a3632fcd3efe32741a679","probe":"d9ed79a0a7446ed38ed9584d7c8c81937bde4ca6d2faeadccfca1f78a0d567ec","retired.gz":"7f6956ace1d3f00ca55d60e107070a8f81ee67a6f0093c57a761a1be544557ae","deploy.tgz":"fbd3be74312ba5e25634bec73dd84752e3dd17cb895bd81c62ba621cd9ff891e"}
export GOOS=linux GOARCH=amd64 CGO_ENABLED=0 COPYFILE_DISABLE=1;mkdir bin;go build -trimpath -o bin/backtest ./app/backtest;go test -c -trimpath -o bin/probe ./app/backtest/internal/svc;python3 -B scripts/market-data/wide.py /private/tmp/ql-wide.cGKvCtMt;cp /private/tmp/ql-wide.cGKvCtMt/retired.gz bin/;test "$(shasum -a 256 bin/retired.gz|cut -d' ' -f1)" = 7f6956ace1d3f00ca55d60e107070a8f81ee67a6f0093c57a761a1be544557ae;tar --no-xattrs -czf deploy.tgz -C bin backtest probe retired.gz

## wide-df6c758-01
2026-12-18 20:20:35.957 停止，20:20:36.524 启动，20:20:38.809 完成双服务、历史摘要、端口与网关校验。生产探针 TestFrozenSeries 通过。Backtest df6c758fe741d5c52be2671700bf8f1f5e6a5616 独立 v3，旧版原样保留，未操作备份。服务无重启。21:18 系统盘余约 9.57 GiB，扩容盘约 71.28 GiB，低于本次发布前空间加预留门槛，下一轮发布前需复核。无迁移。
原 1401 恢复 1312，区间外 73，排除北交所 15 只 104 日与 688766 20251126 停复牌矛盾，剩余 105。补充估值 20262 日，14264 双源，5998 单源。未核实开盘限制 271068。六年预热冷查64.019秒，后续重算74.128至97.927秒，命中209至259毫秒，未达到50秒目标。
AC-04 两份 MCP 正式任务 completed 且 report_ready。2020—2025 10万元、原价、沪深300。41与42固定4205，43与44动态5742取5726，保留全部旧样本，加1521含206退市。两组均标记 incomparable，仅描述差异。
- 11/15 V2 41→43 总收益 -85.9095%→-73.2689%，最大回撤87.1032%→79.0196%，1713笔，退市3只6笔。
- 13/17 V4 42→44 总收益 -82.9706%→-66.6406%，最大回撤83.3269%→67.0069%，1918笔，退市6只12笔。
四份报告各1455个日期，独立按历史峰值复算回撤与报告一致，已标记价格限制无反向违规。41及以前和42在上线前后及任务结束摘要完全相同。
job|42|e591d101cfe45fde69b3dfeac77ed9bc
report|36|6ab8341557507df9cf52d1302a3d39bb
trade|15644|b58780de4933e92d34b3799d5d5a526e
