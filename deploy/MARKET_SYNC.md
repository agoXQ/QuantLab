# A 股日频行情同步

`cmd/market-sync` 将 Tushare 股票资料（上市、退市、暂停上市）、交易日历、未复权日线和复权因子写入现有行情服务的 PostgreSQL 表。全市场行情按交易日拉取，单次只在内存中保留一天的数据。不依赖 Kafka、Redis 或运行中的行情服务。

本功能不创建数据库本身；先由基础设施建立 `quantlab_market_data`，同步命令自动建立行情表与 `market_sync_day` 完成记录。财务报表、估值因子、指数、分钟行情不在本次同步范围内。

## 本地运行

准备具有 `stock_basic`、`trade_cal`、`daily`、`adj_factor` 权限的 Tushare token，具体权限和频率以账号为准。默认每次 HTTP 请求至少间隔 1.5 秒，可以通过 `--request-interval` 降低频率。`stock_basic` 默认额外间隔 61 秒以适配每分钟一次的账号限制；可用 `--master-interval` 调整。每个来源操作默认尝试 3 次，重试有递增等待。

```bash
export TUSHARE_TOKEN='你的 token'
export MARKET_SYNC_DSN='postgres://quantlab:你的数据库密码@127.0.0.1:5432/quantlab_market_data?sslmode=disable'
go run ./cmd/market-sync --start 2023-01-01
```

命令不会自动读取本地 `.env`，需要将变量导出到进程环境。DSN 中的密码需要进行 URL 编码。默认结束日期在北京时间 19 点之前取昨天，之后取今天；可用 `--end YYYY-MM-DD` 指定更早日期。首次未指定 `--start` 时默认最近三年；定时任务必须配置固定起点。

## 部署至 Ubuntu 服务器

在 Mac 项目根目录编译并上传（服务器为 x86_64）：

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags='-s -w' -o bin/market-sync ./cmd/market-sync
scp bin/market-sync root@43.139.151.228:/tmp/quantlab-market-sync
scp deploy/quantlab-market-sync.service deploy/quantlab-market-sync.timer root@43.139.151.228:/tmp/
scp deploy/market-sync.env.example root@43.139.151.228:/tmp/
```

服务器需要先完成后端基础初始化，存在 `quantlab` 用户、`/opt/quantlab/.env` 与行情数据库。服务器执行：

```bash
install -o quantlab -g quantlab -m 755 /tmp/quantlab-market-sync /opt/quantlab/bin/market-sync
install -m 644 /tmp/quantlab-market-sync.service /tmp/quantlab-market-sync.timer /etc/systemd/system/
# 首次安装时创建配置；已有配置不要覆盖。
test -f /opt/quantlab/market-sync.env || install -o quantlab -g quantlab -m 600 /tmp/market-sync.env.example /opt/quantlab/market-sync.env
nano /opt/quantlab/market-sync.env
```

填写真实 DSN 与固定历史起点，并按账号额度设置 `MARKET_SYNC_REQUEST_INTERVAL`、`MARKET_SYNC_MASTER_INTERVAL`；示例对股票资料采用 3601 秒间隔，三个状态列表会耗时至少两小时，不能消除账号本身的权限限制；确认 `/opt/quantlab/.env` 中有 `TUSHARE_TOKEN`。然后：

```bash
systemctl daemon-reload
# 首次补历史可能耗时较长，在后台执行。
systemctl start --no-block quantlab-market-sync.service
journalctl -u quantlab-market-sync.service -f
# 首次同步成功后启用每日任务。
systemctl enable --now quantlab-market-sync.timer
systemctl list-timers quantlab-market-sync.timer
```

任务每天北京时间 20:30 后随机延迟最多 5 分钟执行，错过任务会补跑。即使服务器时区不同也按上海时间调度。资源限制为 512MB，单次最长执行 12 小时；超时未完成的历史区间下次续跑。服务退出非零表示失败，用 `systemctl status` / `journalctl` 检查；修复后可手动重新启动。

## 恢复、修订与版本语义

- 每个交易日的行情与完成记录在一个事务中提交；失败不会标记完成。
- 逐日检查完成记录，不用全库最大日期作为游标，较早的缺口也能补齐。
- 默认重拉最近 7 个自然日处理修订；`--refresh-days 0` 仅补缺。较早修订可指定 `--start` / `--end` 和足够大的 `--refresh-days` 定向回补。
- PostgreSQL 会话锁阻止两个同步进程并发；持锁连接也负责交易日事务，连接丢失后不会无锁继续写入。
- 空交易日行情、缺少复权因子、字段不完整、日期不匹配、分页重复、异常价格均报错，不以默认因子 1 掩盖错误。校验无法证明供应商未遗漏单只股票；全市场完整性仍依赖供应商数据质量。不同证券的停牌不会制造虚假日线。
- 唯一键使用现有 `(stock_code, trade_date, period, data_version)`，固定数据集版本为 `tushare-daily-v1`，重跑更新同一行。该版本是可修订的在线数据集，不是不可变回测快照。
- 新库中该版本可被现有行情查询自动选中；有其他版本的数据库应在请求里显式选择该版本，并核对默认版本选择。已有 Redis 查询缓存可能需要等待 TTL 到期；同步命令不清空其他服务缓存。
- 调整历史起点会改变补数范围；不要在历史补齐前把起点改到更晚日期。

## 验收

```bash
go test ./app/market/... ./cmd/market-sync
# 集成测试仅使用独立的可丢弃测试数据库，不要指向业务库。
MARKET_SYNC_TEST_DSN='postgres://postgres:密码@127.0.0.1:15439/sync_acceptance?sslmode=disable' \
  go test ./app/market/infrastructure/postgres -run TestDailySyncPostgresAcceptance -v
```

自动测试覆盖来源错误重试、断点恢复、重复执行、周末跳过、回补窗口、缺失日历、复权因子缺失、金额和成交量换算、响应校验、分页以及 PostgreSQL 事务回滚、锁互斥、幂等更新与行情仓库读取。真实账号权限和服务器定时执行仍需上线环境验证。

Tushare 官方接口说明：[日线](https://tushare.pro/document/2?doc_id=27)、[复权因子](https://tushare.pro/document/2?doc_id=28)。

## 本次验收记录（2026-11-14）

- 原有后端 backtest/user/gateway 相关测试及前端生产构建通过。
- 同步单元测试、模拟 Tushare HTTP 测试、独立 PostgreSQL 16 集成验收及 Linux x86_64 编译通过。
- 本地已有 token 的真实 `stock_basic` 调用先后返回每分钟 1 次、每小时 1 次的额度错误（40203）；真实全链路数据同步未通过，未将其作为成功验收。上线前需核对账号权限和额度，再用单日范围复验。
- 未部署至新服务器，也未启用服务器定时任务。
