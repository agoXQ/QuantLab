# 基础日线行情同步（126 积分账号）


生产可设置 `MARKET_SYNC_PROVIDER=daoshare`，从官方直连接口切换到 DaoShare，沿用既有未复权数据版本和检查点。凭据配置、共享预算和定时任务见 [DaoShare 行情历史与增量](MARKET_BACKFILL.md)。

`cmd/market-sync` 只请求 Tushare `daily`，同步 A 股未复权 OHLC、成交量和成交额。它不调用 `stock_basic`、`trade_cal`、`adj_factor`，不依赖 Redis、Kafka 或运行中的行情服务。现有股票资料接口的限流不会再阻断行情同步。

## 数据范围与语义

- 行情写入现有 `market_bar`，版本为 `tushare-daily-raw-v1`，与此前带因子的数据集隔离；这是可修订在线数据集，不是不可变快照。
- 复权因子在数据库中存为 NULL，仓库读出为 0（未知），不伪造因子 1。默认行情查询对该版本返回未复权数据，显式前/后复权请求会报错。
- 从日线代码创建最小股票条目，名称暂用代码、状态为 UNKNOWN；不推断上市日期和公司名称，也不覆盖已有完整资料。
- 有行情的日期标记为已观测的交易日；不制造完整交易日历。无行情的日期可能是假期或数据未发布，不写完成记录，下次继续检查，因此历史假期也会被重查。空响应不能证明日期非交易日。
- 财务、估值、指数、分钟数据及复权数据不在范围内。原始价格跨除权日会跳变，相关回测不具有复权收益口径。`app/backtest/etc/backtest.yaml` 已配置 `MarketData.Adjustment: none`，显式要求复权的功能仍需因子数据支持。

## 限速与恢复

- 默认请求间隔 2 秒，CLI 不允许小于 2 秒，即本任务最多约 30 次/分钟；所有分页和重试都经过限速。
- 每天最多 7800 次 HTTP 请求，低于基础档位的 8000 次；计数按北京时间日期保存在 PostgreSQL，进程重启不会重置。失败请求也计数。相同 Token 被其他程序使用时，它们的请求不在本计数中，需自行预留更多额度。
- `--daily-request-budget` 可调低，不能高于 7800。额度耗尽任务退出，下个北京时间自然日可续跑；定时任务在次日晚间继续，也可手动启动。
- 来源操作默认尝试 3 次，重试等待依次为 30、60 秒；账号权限或更严格供应商限额仍可能令任务失败。
- 按日期检查断点；日线、最小股票条目、已观测交易日和完成记录在同一事务中提交。数据库会话锁禁止两个同步进程并发。
- 默认回补最近 7 个自然日处理修订。`--refresh-days 0` 仅补没有完成记录的日期；旧修订可用日期范围和足够大的回补窗口定向更新。
- 来源返回字段缺失、错误日期、异常价格、重复代码或重复分页时失败，不标记完成。无法仅凭接口响应证明供应商没有漏掉个别股票。

## 本地运行

先创建 `quantlab_market_data` 数据库；命令自动建立行情表、断点表和请求计数表。使用与行情服务相同的数据库。

```bash
export TUSHARE_TOKEN='你的 token'
export MARKET_SYNC_DSN='postgres://quantlab:你的数据库密码@127.0.0.1:5432/quantlab_market_data?sslmode=disable'
go run ./cmd/market-sync --start 2023-01-01
```

命令不会自动读取本地 `.env`，需要将变量导出到进程环境，密码在 DSN 中需 URL 编码。默认结束日期在北京时间 19 点之前取昨天，之后取今天；`--end YYYY-MM-DD` 可以指定更早日期。首次默认最近三年，定时任务必须设置固定起点，不能逐日向前移动起点而漏掉早期失败日期。

## 部署至 Ubuntu x86_64

Mac 项目根目录执行：

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags='-s -w' -o bin/market-sync ./cmd/market-sync
scp bin/market-sync root@43.139.151.228:/tmp/quantlab-market-sync
scp deploy/quantlab-market-sync.service deploy/quantlab-market-sync.timer root@43.139.151.228:/tmp/
scp deploy/market-sync.env.example root@43.139.151.228:/tmp/
```

服务器先完成后端基础初始化，存在 `quantlab` 用户、`/opt/quantlab/bin`、`/opt/quantlab/.env` 与数据库，再执行：

```bash
install -o quantlab -g quantlab -m 755 /tmp/quantlab-market-sync /opt/quantlab/bin/market-sync
install -m 644 /tmp/quantlab-market-sync.service /tmp/quantlab-market-sync.timer /etc/systemd/system/
test -f /opt/quantlab/market-sync.env || install -o quantlab -g quantlab -m 600 /tmp/market-sync.env.example /opt/quantlab/market-sync.env
nano /opt/quantlab/market-sync.env
```

填写 DSN、固定历史起点、`MARKET_SYNC_REQUEST_INTERVAL=2s` 和 `MARKET_SYNC_DAILY_REQUEST_BUDGET=7800`。从旧版本升级时，应删除配置里的 `MARKET_SYNC_MASTER_INTERVAL` 并补上新的预算变量。确认 `/opt/quantlab/.env` 有 `TUSHARE_TOKEN`。

```bash
systemctl daemon-reload
systemctl start --no-block quantlab-market-sync.service
journalctl -u quantlab-market-sync.service -f
# 首次补历史成功后启用每天的增量任务。
systemctl enable --now quantlab-market-sync.timer
systemctl list-timers quantlab-market-sync.timer
```

每天北京时间 20:30 后随机延迟最多 5 分钟执行，错过任务会补跑；不受服务器本地时区影响。内存上限 512MB，单次运行最长 12 小时，未完成日期留到下次续跑。

新库默认可选中该版本；已有其他数据版本的环境应在请求中显式选择 `tushare-daily-raw-v1`。已有 Redis 缓存需等待 TTL 到期或按运维流程更新，同步命令不会清空其他服务缓存。

## 验收

```bash
go test ./app/market/... ./cmd/market-sync ./app/backtest/infrastructure/marketdata
# 集成测试会删除测试数据，只能指向可丢弃数据库。
MARKET_SYNC_TEST_DSN='postgres://postgres:密码@127.0.0.1:15439/sync_acceptance?sslmode=disable' \
  go test ./app/market/infrastructure/postgres -run TestDailySyncPostgresAcceptance -v
```

测试覆盖只调用 daily、分页与格式验证、空日期重查、断点恢复、重复执行、最近日期回补、事务回滚、锁互斥、每日预算持久化、原始行情读取及复权保护。服务器部署与定时任务启用需在上线环境执行。

官方规则：[daily](https://tushare.pro/document/2?doc_id=27)、[积分与频率](https://tushare.pro/document/1?doc_id=290)。实际权限以账号及接口返回为准。

本次真实验收：使用已有 Token 从无日线断点的隔离 PostgreSQL 开始，同步 2026-11-13，两个分页请求共写入 5571 条日线，复权因子均为 NULL；再次以 `--refresh-days 0` 执行跳过该日，无重复写入。此前的 stock_basic 权限阻断不再影响该同步命令。尚未部署到服务器或补齐完整历史。
