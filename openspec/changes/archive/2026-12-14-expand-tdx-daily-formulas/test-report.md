# 通达信日线公式 Test 验收报告

## 环境与版本

2026-12-13 至 2026-12-14，Asia/Shanghai。QuantLab 后端基线 `e5d679de00586cb00d3e151e465d3521e041f3bd`，本地工作树包含 1.1–4.5 和此次 Test 发现的数据采集修复。本轮重新构建并复验六个服务和 market-backfill。候选 Formula SHA-256 为 `9039effac38ad4c4ec421385d27b638b61c30313b20b40dd886b219153b8eb97`，Backtest 为 `b8433cafc8bac063579cae84b07f728c954ab59d9c8b8267028327327c3796c5`，market-backfill 为 `dc2307d5d3e05e2186d593f3d6fba80865270256a00cb07b193adfa6fab7784e`。单元、集成、实际双仓与真实数据入库均在本机隔离环境测试。批量性能另使用 Linux 容器和独立 PostgreSQL 16。[QuantLab-FE 验收报告](./test-report-frontend.md) · [4.5 制品和回滚记录](./rehearsal-4.5.md)

## PRD 验收矩阵

函数清单测试逐项检查九组 139 条入口。数值、SQL 和浏览器证据按下表覆盖。全函数固定值与计算输入保留在 [4.3 对照矩阵](./regression-4.3.md)。

| AC | 预期与实测 | 工程检查 |
|---|---|---|
| AC-1.1 | 日期编码、金额、舍入和定义域。理论涨停 11.06 元、跌停 9.05 元，与官方限价夹具 12.56、7.54 区分。 | 通过 |
| AC-1.2 | 日期不可见保持未知。并列、动态窗口与预热不足按口径处理。FINDHIGH 等位置和值逐项断言。 | 通过 |
| AC-1.3 | 支持状态连续性与分支。未选 IFC 分支不执行，TESTSKIP 仅停止当前标的和求值点，TFILTER 与 TTFILTER 信号冲突逐例核对。 | 通过 |
| AC-1.4 | 旧保存项目延用原计算，选兼容才启用新语义。同一夹具 LONGCROSS 分别于 6 月 9 日和 6 月 5 日触发，零窗口和日线价量逐项通过。 | 通过 |
| AC-2.1 | 同代码跨市场、历史名称及 ST 三态通过真实 PostgreSQL 验证。供应商 ST 真实样本与公告覆盖另列。 | 通过 |
| AC-2.2 | 历史增删、排序、板块与市场宽度、PE/PB、MAINZSHQ 已开放的 30 个组合及 TOTALHQINFO 的 6 个编号通过工程回归。真实板块目录与行情抽样通过。 | 按 PRD v2 通过 |
| AC-2.3 | 池外引用按交易日对齐，停牌缺行返回未知，横截面并列定序和聚合符合夹具，循环和缺权重提供诊断。 | 通过 |
| AC-2.4 | 公告可见日、不同复权锚点和停牌后的事件周期在 PostgreSQL 通过。实际分红与主营修复后通过入库复验。 | 通过 |
| AC-2.5 | Unicode、数值转换、空与未知、历史账户快照、公开公式调用及跨账号缓存隔离通过。 | 通过 |
| AC-2.6 | 真实 DaoShare 分页、按日覆盖、重复同步及补录；晚到修订、预算中断、续跑和固定快照通过独立 PostgreSQL 夹具。 | 通过 |
| AC-3.1 | Chrome 下搜索、补全、诊断、保存、试算、选股和回测通过，FINANCE、DYNAINFO 及价量契约复跑。 | 通过 |
| AC-3.2 | 编译入口拒绝前视、回画、分时和实时编号。历史尾部加入数据后原快照回放一致，错误区分数据不足与非法输入。 | 通过 |
| AC-3.3 | 500 只股票、120 个交易日、3 个板块。十次样本中横截面 p95 497.13 ms，跨板块回放 p95 26.84 s，最大 RSS 增量 70.70 MiB。取消计算和阻塞查询耗时 1.824 ms。 | 通过 |

命令为 `go test -count=1 -v ./app/formula/... ./app/backtest/... ./app/strategy/... ./app/gateway/... ./app/market/infrastructure/postgres/market_ingest ./app/market/internal/server ./cmd/market-backfill ./pkg/formulaprofile`。隔离数据库通过各测试包 DSN 分别提供，公式真实联调夹具由浏览器测试单独执行。与变更无关的形态数据库及全市场晨星基准未在此轮开启。性能复跑采用 4 vCPU、4 GiB 和 10 次样本，性能二进制为 Test 入场时的 4.5 版本，其后修复集中于供应商维护和 LONGCROSS 常量入参。[性能入口与指标定义](./performance-4.4.md)

## DaoShare 真实覆盖

2025-06-06 全页入库产生快照 10。再次执行 backfill 时九个数据集均无待处理日期。另用 incremental 强制重取 ST 和板块行情，修订 4 和 8 保持。2026-12-11 多取一天，验证近期数据库覆盖。

| 数据集 | 2025-06-06 行数 | 2026-12-11 行数 |
|---|---:|---:|
| daily | 5391 | 5579 |
| daily_basic | 5391 | 5579 |
| stock_st | 186 | 195 |
| stk_limit | 5497 | 抽到字段 |
| adj_factor | 5440 | 抽到字段 |
| tdx_index | 482 | 609 |
| tdx_daily | 487 | 616 |
| sw_daily | 439 | 439 |
| tdx_member | 78519 | 首样本页指示有后续页 |

2025-06-02 至 06-13 的 `namechange` 实测返回 34 行。相同证券、生效日和公告日的同名记录因原因和结束日期完整度不同而重复。修复后合并为 18 个事件并发布至快照 33，不同名称或两个明确结束日冲突会拒绝批次。[覆盖审计结果](./test-evidence/daoshare-coverage.jsonl)

另外按标的抽样验证 `stock_basic`、`suspend_d`、`index_daily`、`index_member_all` 当前及退出现有行业、`index_weight`、`disclosure_date`、`fina_mainbz` 和 `dividend`。对列表、行情和复权覆盖的结论限定到抽样市场和日期。

`dividend` 的 HTTP 200 回包业务码为 −1，明确拒绝 `div_proc`。改为按除权日获取并过滤已实施行。样本还包含除权后登记的深市 B 股、同股同期重复行及同权益不同实施公告日期。修复后 2025-06-20 由 237 条原始行归并为 122 条 A 股事件。再次强制同步仍是快照 19 和修订 19。保留最早有证据的实施公告日期，权益金额冲突会阻止该批发布。

主营采集跳过请求报告期之外的披露记录，避免历史异常行挡住本次范围。对 `600519.SH` 和 `000001.SZ` 的 2024 年报，扩大请求终点至 2025-04-30 后成功发布，修订 20 和 21。两只证券的 2025 一季报没有可用主营分项，覆盖仍显示缺口。抽样中 `600519.SH` 的 2025 年报分项也为空，该样本不据此开放。

入口为 `market-backfill -mode backfill -start YYYY-MM-DD -end YYYY-MM-DD -datasets …`，用 `-mode coverage` 核对记录，用 `-mode incremental` 强制重取。供应商凭据来自项目本地配置，数据库只指向演练库。

## 通达信客户端对照与发布例外

通达信金融终端 macOS 3.56，已从独立行情进入副图公式管理。手册复核了 LONGCROSS、窗口、REFDATE 和日线场景的公开语义。[通达信函数列表](https://help.tdx.com.cn/gspt/docs/markdown/redword/functionlist.html) · [公式管理器说明](https://help.tdx.com.cn/gspt/docs/markdown/tdxgs-1d1k7b2r1ihug/tdxgs-gsbj/tdxgs-xjgssm.html)

实测为 `000001.SZ` 平安银行 2026-12-11 不复权日 K。QuantLab 使用 DaoShare 同一标的 2026-12-07 至 12-11 的五根不复权 K 线。客户端的两个固定序列用 IF 构造，QuantLab 用对等的 IFN 构造。二者在相同交易日得到下列值。[客户端编译](./test-evidence/tdx-daily-compile.png) · [客户端日线读数](./test-evidence/tdx-daily-parity.png) · [客户端公式](./test-evidence/tdx-daily-parity.txt) · [DaoShare 输入](./test-evidence/daoshare-000001-sz.csv)

| 项目 | 通达信 | QuantLab |
|---|---:|---:|
| DATE | 1261211 | 1261211 |
| LONGCROSS(C,O,2) | 0 | 0 |
| HHV(固定序列,0) | 9 | 9 |
| REFDATE(C,1261210) | 12.09 | 12.09 |
| C | 12.10 | 12.10 |
| LONGCROSS(固定序列,1,2)，前一日等于阈值 | 0 | 0 |

客户端成功运行 LONGCROSS 常量阈值后，QuantLab 兼容模式初次回归返回 400。修复后常量可按日线轴广播，兼容目录同步更新参数类型。回归验证兼容模式触发、原口径原样拒绝数值入参，以及两种口径的缓存身份隔离。重新构建候选服务后，两仓 Chrome 及数值回归再次通过。

盘后编号在同一客户端和同一日线上的实测如下。上证指数的 DaoShare 参考输入为 2026-12-11 开盘 3616.7025、收盘 3629.0979。市场家数按候选后端相同的 A 股代码、有效价格和成交量筛选规则，从当日日线 5579 行复算得到上涨 2924 家、下跌 2479 家。当前样本无法确认 Mac 客户端的指数引用或市场宽度口径。[盘后公式源码](./test-evidence/tdx-market-parity.txt)

| 编号 | 通达信 Mac 3.56 | DaoShare 参考值 | 状态 |
|---|---|---:|---|
| MAINZSHQ(1,2) | 编译通过，返回 0.00 | 3616.7025 | 待复核客户端指数数据条件 |
| MAINZSHQ(1,0) | 编译通过，返回 0.00 | 3629.0979 | 待复核客户端指数数据条件 |
| TOTALHQINFO(1) | 客户端编译器未识别 | 2924 | 待支持该函数的终端 |
| TOTALHQINFO(2) | 同一函数的第二个编号，随公式编译一并阻塞 | 2479 | 待支持该函数的终端 |

[MAINZSHQ 客户端读数](./test-evidence/tdx-mainzshq-zero.png) · [TOTALHQIceNFO 客户端编译提示](./test-evidence/tdx-totalhqinfo-unsupported.png) · [通达信官方编号](https://help.tdx.com.cn/gspt/docs/markdown/redword/functionlist.html)

Mac 3.56 的数据维护窗口提供自选和公式备份及恢复，当前环境没有可用于对账的 Windows 客户端。上述观察保留。PRD v2 经用户明确确认，本次发布包括两个函数的现有日线编号，免除客户端逐值复核。v1 曾记为阻塞的客户端对照移出本轮必测清单，原结果仍见上表及截图。

### PRD v2 独立复验

2026-12-14，使用全新回环 PostgreSQL 16，在 `BLOCK_HISTORY_TEST_DSN` 连接隔离库后执行：

```sh
go test ./app/formula/tests -count=1 -v -run '^(TestPostgres_TDXBlockHistoryAndMarketNumbers|TestTDXDailyBlockCatalog|TestTDXApprovedPRDCatalogue)$'
```

三个测试全部通过。证据覆盖合法与越界编号、指数源字段、市场统计单位、缺数处理和 PRD 的 139 项函数清单。前端公式可用性两项复验通过。当前代码未发生变更，沿用本报告前文的双仓联调、性能、迁移和真实 DaoShare 抽样证据。

全部必测项有通过证据。全市场长期覆盖及开放起点、实际部署环境和本版产品签收仍待确认。
