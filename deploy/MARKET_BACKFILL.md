# DaoShare 行情历史补录与增量维护

`market-backfill` 使用现有行情 PostgreSQL，在 `market_ingest` schema 暂存 DaoShare 数据。它使用 Go Tushare HTTP 客户端，建立新表和索引时不改写 `public.market_bar` 或注册 `data_version`。现有 K 线、回测和训练的默认版本不会因补录改变。每日股票行情写入时同时生成市场总览快照。行情服务与 API 网关读取已提交的 DaoShare 看板数据。个股页优先使用可用的 DaoShare 日线，同一张图的分页保持同一来源。

## 数据范围

- `daily`、`index_daily`、`fund_daily` 保存完整证券代码、未复权 OHLC、昨收、涨跌幅、成交量和成交额。保留接口的原始成交单位。指数范围为上证指数、沪深 300、深证成指和创业板指。
- `daily_basic` 保存换手率、自由流通换手率、量比、估值、市值、股息率以及总股本、流通股本和自由流通股本。上游空值保留为 SQL NULL。
- `stk_limit`、`stock_st`、`suspend_d` 按交易日保存实际涨跌停价、历史 ST 名单和停复牌事件。停复牌接口明确返回字段齐全的空结果时，记录为当天无事件。
- `bak_daily` 保存股票逐日内盘（主动卖出）和外盘（主动买入）。入库时将手换算成股。空值保留为 SQL NULL，尚未发布的交易日保留待补状态，由后续任务重试。
- `etf_share_size` 保存 ETF 份额、规模、净值及收盘价。场内基金日线包含其他场内基金，ETF 看板应通过 `etf_basic` 目录识别 ETF。
- `dc_daily`、`dc_index`、`dc_member` 保存板块走势、名称与涨跌家数、逐日成分。缺少当日成分时不回填当前名单。
- `stock_basic`、`etf_basic` 同步当前目录及退市条目，保留曾经见过但本次未出现的代码。同一代码收到多个上市状态时保留各状态记录，ETF 目录同时保存跟踪指数代码和名称。目录是来源参考，不能用作历史任意时点的成分股清单。

## 运行

进程从环境读取 `DAOSHARE_API_KEY` 和 `MARKET_SYNC_DSN`。先在可丢弃库验证最近或较早的 10 个交易日。

```bash
go run ./cmd/market-backfill --mode backfill --start 2020-01-02 --end 2020-01-15
go run ./cmd/market-backfill --mode backfill
go run ./cmd/market-backfill --mode incremental
```

历史命令默认从 2020-01-01（含）开始，只处理上游交易日历中的开市日，并跳过数据库已完成的交易日。生产历史任务每次对每类数据优先补最近 120 个未尝试交易日。上游返回空数据或校验失败会记录检查点，至少冷却 7 天再重试。已完成的交易日无需重新拉取。明确不覆盖 2020 年的资金接口自动从各自最早可用日开始。

## 生产维护

| 定时任务 | 北京时间 | 写入位置 |
|---|---|---|
| `quantlab-market-sync.timer` | 每晚 20:30 左右 | `public.market_bar` 等现有未复权日线库，供回测和训练使用 |
| `quantlab-market-backfill.timer` | 工作日 20:45 | `market_ingest` 中的行情、ETF、板块、个股和资金看板数据 |
| `quantlab-chart-history.timer` | 每日 00:10 | 先补最近一年筹码、融资、涨跌停、龙虎榜、复权和行业日线，每类上限 120 日 |
| `quantlab-chart-repair.timer` | 每日 15:00 | 独立复查融资与 ETF 近 7 天缺口 |
| `quantlab-chart-daily.timer` | 每日 23:15 | 副图和行业名单增量，查漏 10 天、刷新 3 天 |
| `quantlab-market-history.timer` | 每日 01:15 | `market_ingest` 分批补齐 2020-01-01 起的历史 |

各采集任务使用同一 DaoShare 密钥。生产把密钥放在 root 专用的 `/opt/quantlab/market-backfill.env`，同时设置 `MARKET_SYNC_PROVIDER=daoshare` 和 `MARKET_SYNC_REQUEST_INTERVAL=500ms`。日线和副图任务共享北京时间自然日请求计数和 7800 次预算。历史批次在同一计数到 6500 次时停止，为盘后任务预留额度。15:00 补偿累计上限 6800，晚间保留至少 1000 次。历史任务启动及请求前检查时段与 10 GiB 磁盘下限。未完成的交易日按批次重入，已提交日期不覆盖。dc_index 和 dc_member 在 2024-12-20 之前的空批保留，不自动重试。dc_daily 不受此边界限制。人工复核供应商变化时用明确日期区间的非分批 backfill，勿用当前成分倒填。个股 K 线的按需查询单独限制每天 200 次。

每日看板任务刷新最近 7 个自然日的交易数据，回查过去 45 个自然日内遗漏的交易日；长时间停机时会从各数据集最后成功日起追补。历史和看板增量使用相同数据库锁，历史计划在独立的凌晨窗口启动，最长执行 12 小时，启动前预留至少 10 GiB 可用空间。失败后可查看每个数据集的检查点和服务日志。日线同步先验证 DaoShare 开市日历，只请求开市日，并保留现有未复权版本及检查点。独立的 AKShare 和 BaoStock 元数据任务沿用各自的数据源。

生产已有环境通过 `deploy/production/update-market.sh` 发布，先备份行情库、社区库和现有程序，再应用增量表结构。已知交易日的两条同步及 API 验收通过后切换任务和网页。

```bash
systemctl list-timers --all 'quantlab-market*'
journalctl -u quantlab-market-sync.service -u quantlab-market-backfill.service -u quantlab-market-history.service -n 100 --no-pager
```

## 公式字段维护

发布时先应用行情库的 `market_ingest` 迁移，并更新 `market-backfill`、`formula`、`backtest` 和前端产物。

盘后任务和历史任务默认包含新增数据集。`daily_basic` 和 `moneyflow_dc` 已提升字段版本，旧数据仍可读取，历史任务会自动重新请求旧版的完整日期。也可以针对本批数据执行一次补采。

```sh
market-backfill --mode backfill --datasets daily_basic,moneyflow_dc,stk_limit,stock_st,suspend_d --max-sessions 120
```

按证券和交易日把数据提供给公式试算、选股和连接行情库的回测。股本用股，市值和分单净额用元，换手率和股息率用百分数数值。涨跌停事件用未复权日线与当日官方限价计算。例如 `COUNT(DAILY_CLOSED_AT_UPPER_LIMIT = 1,5) > 0 AND DAILY_IS_ST = 0` 选取近五根日 K 线内收盘封涨停且末日未列入 ST 名单的股票。全日停牌且没有日 K 线的股票不会出现在该日公式选股结果中。缺失状态保留为未知。

### 证券名称和 ST 快照

`stock_basic` 保留已观测过的股票目录版本，`stock_st` 按交易日维护名单。`namechange` 按公告自然日回补，使用名称生效区间查询历史名称。单次采集范围最长 31 个自然日，整段翻页和校验完成后才提交。生产定时任务接入 `namechange` 前先在隔离库核对同一证券改名前后的公告日、生效日和接口覆盖。

```sh
market-backfill --mode backfill --datasets stock_basic,namechange,stock_st --start 2025-01-01 --end 2025-01-31 --max-sessions 31
market-backfill --mode coverage --datasets stock_basic,namechange,stock_st --start 2025-01-01 --end 2025-01-31
```

覆盖查询中，`stock_basic` 的日期为实际采集日，`namechange` 的日期为公告日，`stock_st` 的日期为交易日。缺少公告日的改名记录无法用来确定历史名称。ST 名单未发布或晚于当日可见截止时间时，`DAILY_IS_ST` 为未知。

### 通达信板块、申万行业与指数

在隔离库通过显式数据集参数回补。原有看板指数数据集沿用既有范围。新增 `index_daily_major` 通过指数日线接口补科创 50、北证 50、深证 A 指及创业板综指。

```sh
market-backfill --mode backfill --datasets tdx_index,tdx_member,tdx_daily,sw_daily,index_member_all,index_weight,index_daily_major --start 2025-05-01 --end 2025-05-31
market-backfill --mode coverage --datasets tdx_index,tdx_member,tdx_daily,sw_daily,index_member_all,index_weight,index_daily_major --start 2025-05-01 --end 2025-05-31
```

`tdx_index`、`tdx_member` 和各行情数据集按交易日验收。先抽取同一板块同一日，核对目录人数、去重后的成分数及行情，再检查相邻日期的成分变更。人数一致时，目录中的零成分板块可以返回零。成分数不一致时，相关板块返回未知。

`index_member_all` 同步当前及历史记录，使用纳入日（含）和剔除日（不含）判定有效期。该接口缺少公告时间，目录版本从实际采集时间起可用。`index_weight` 按月分批取数，保留源数据的每个实际报告日期。公式只使用对应日期的完整指数成分，其他交易日保留未知。新增端点由显式数据集参数启用，线上起点及完整率按实际取样确认。

### 主营、权息与复权因子

`fina_mainbz/<市场限定代码>` 按证券和报告期同步行业、产品、地区分项，先用 `disclosure_date` 核实实际披露日期。数据版本从实际采集时刻起可见，查询同时检查实际披露日。增量模式在未指定起日时回看最近七个月的报告期，并重新请求最近两份已披露报告。

`dividend` 按除权除息日采集已实施方案，保存实施公告日及每股送转和税前现金分红。字段齐全的空响应在供应商日终更新窗口之后可以发布为无事件。`adj_factor` 按交易日保存正复权因子。两类批次与旧行情、复权维护任务并行保留各自的版本。

```sh
market-backfill --mode backfill --datasets fina_mainbz/600000.SH,dividend,adj_factor --start 2024-01-01 --end 2025-05-31 --max-sessions 50
market-backfill --mode coverage --datasets fina_mainbz/600000.SH,dividend,adj_factor --start 2024-01-01 --end 2025-05-31
```

主营覆盖按季度末显示。权息与复权因子按交易日显示。批次有缺口时，公式保留未知。历史回补的行有可信可见证据时才能为先前时点提供数值。

## 验收与追补

运行 `deploy/production/market-coverage.sql` 可逐数据集对比交易日历，区分已完成、已尝试仍待补和从未尝试的日期。文件同时显示股票及 ETF 目录的最近刷新时间。

```sql
SELECT * FROM market_ingest.coverage ORDER BY dataset;
SELECT dataset, trade_date, status, row_count, detail
FROM market_ingest.batch
WHERE status <> 'complete'
ORDER BY trade_date DESC, dataset;
```

- 缺页、日期不符、重复证券代码和字段缺失会阻止该批次入库。供应商返回零开盘、零最高、零最低、零成交量额的停牌占位时，先校验代码和日期，再仅将实际成交行计入日线。完整日的数据与检查点同事务提交。成功刷新时整日替换，保留来源删除记录后的实际状态。
- 空结果和部分指数缺失会留下待补状态。失败刷新保留该日上一次成功写入的数据。覆盖视图的起止日标明已取到的范围，范围内仍可能有待补日期。
- 增量任务有未完成的开市日时返回失败状态。历史补录允许数据源覆盖不足，输出待补数量供验收。正式发布前按数据集核对覆盖和缺口。


## 行情中心接口

以下路径均挂在网关 `/api/v1/markets` 下。点位查询默认使用最新股票收盘快照，显式传 `date` 时按该日读取。缺少数据时返回状态和空结果。行情金额以元、成交量以股或份、ETF 份额以份返回，涨跌幅以百分数返回。

| 路径 | 参数 | 内容 |
|---|---|---|
| `GET /overview` | `date` | 指数、市场宽度、成交额、成交活跃股 |
| `GET /turnover` | `date`, `page` | 全市场个股成交额排行，每页 20 只 |
| `GET /quotes` | `date`, `codes` | 最多 100 个证券代码的批量报价 |
| `GET /quotes/{code}` | `date` | 单股报价及同日估值 |
| `GET /quotes/{code}/history` | `from`, `to`, `limit` | 未复权日线，默认最近 240 条 |
| `GET /quotes/{code}/intraday` | `date` | 选定日期的 1 分钟股价、成交量和成交额；按需查询 DaoShare，复用个股日线的短时内存缓存和查询预算 |
| `GET /sectors` | `date` | 板块排行 |
| `GET /sectors/{code}` | `date` | 板块走势、当日成分和报价 |
| `GET /etfs` | `date`, `index_code` | ETF 同指数比较、成交额和份额 |
| `GET /etfs/{code}/history` | `from`, `to`, `limit` | ETF 日线和份额序列 |

## 资金流向和热力图

资金接口 `GET /api/v1/markets/funds?date=YYYY-MM-DD` 读取东方财富大盘、板块和个股资金。返回指定交易日的主力净额、单量构成、近 20 个交易日趋势，以及行业、概念、地域和个股净流入、净流出排名。省略日期时使用最近已同步的大盘资金交易日。个股主力净额和四档分单净额从万元转换为元；大盘和板块已由数据源按元提供。板块和板块成分报价接口附带同日主力净额，缺失值保留为空。

这三类资金数据已加入默认每日增量。供应商可用起点分别为 2023-07-03、2023-09-12、2023-09-11。历史参数可统一填 2020-01-01，程序会按各资金接口的可用起点过滤交易日，并跳过已完成日期。

```sh
market-backfill --mode backfill --start 2020-01-01 --datasets moneyflow_mkt_dc,moneyflow_ind_dc,moneyflow_dc
```

## 自选和策略信号

行情服务在 `market_research` schema 保存账号自选、选股批次和各批次的命中股票。游客自选留在浏览器，登录后由用户选择是否导入。周末与节假日通过 `market_ingest.session` 判定；旧行情已回填但交易日历还未入库时，可单独补齐。

```bash
go run ./cmd/market-backfill --mode backfill --datasets trade_cal
```

自选管理使用 `GET /api/v1/watchlist`、`POST /api/v1/watchlist/items` 和 `DELETE /api/v1/watchlist/items/{code}`，均需登录。公式选股保存跟踪批次使用 `POST /api/v1/strategies/{id}/signals`，列表及统计分别读取 `GET /api/v1/strategies/{id}/signals` 和 `GET /api/v1/strategies/{id}/signals/results`。策略跟踪只对所有者开放。

自选以加入后第一个可用收盘为基准。信号以信号日之后第一根有行情日线的开盘价为基准，观察 1、5、10、20 个市场交易日。跨日收益通过除权昨收衔接。未满观察期、缺数据和有结果的样本分别显示；统计随已入库行情更新。策略批次目前由公式选股结果页手动保存。

## 沪深 300 基线核验

在行情库以只读用户执行 [index-coverage.sql](production/index-coverage.sql)。沿用上海时间 19 时截止和 DaoShare 开市日历，从 2020 年起统计 000300.SH。保留原有 market-coverage.sql 的输出。此项只检查已加载的日历，先核实日历已更新。verified 应等于 expected。gaps 按交易日列出原因，no_batch 表示无批次，missing_code 表示完整批次缺码。missing 汇总这两类缺价格行，invalid 包括批次未完成、价格异常、最新修订撤销或非全量、同码重复、收盘不符。first_gap 和 last_gap 只表示边界，并非连续缺失。

先对照历史和盘后任务中 index_daily 的日志、交易日、请求额度及最近提交。让已有作业在共享写锁、冷却期和预算内追补，再重新核验。已完成但缺码不能靠普通历史扫描自动识别。若仍有差异，先在隔离副本核实原批次全部指数、日历和修订。专项补录须核准生产范围与备份，使用原有日批次事务，禁止单码覆盖整天、回拨可见时间或重新写入已补齐的数据。历史展示的最新价格不能作为往日已知信息。
