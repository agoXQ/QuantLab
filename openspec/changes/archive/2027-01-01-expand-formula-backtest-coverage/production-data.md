# 生产证据 · 2026-12-28 北京时间 01:47 起

本次只读复查生产 quantlab_market_data。每次连接 transaction_read_only=on，限时 5 秒。按 market_ingest.batch 的 complete 日期计数，按 daily_revision 非撤回版本另查当日 15:00 前可见性，字段样本来自最新版本。各查询独立执行。下方 12 月 26 日记录保留作对照，重叠指标以本节为准。

|对象|新证据|可支持的判断|
|---|---|---|
|线上目录|MCP formula_functions，tdx_daily_v1，daily-dependencies-v2，100+68 条，末页无后续。168 名称与回测标记逐一匹配 audit.md，20 真、148 假|当前目录口径已核实，未还原此前 21 的历史响应|
|日线与证券主档|market_sync_day 仍为 2015-01-05 至 2026-12-25 共 2,912 天。末日关联 5,577 条成交额非空，日线因子非空 0。security 仍为 5,851 个代码，上市日、行业均空|固定样本可用，完整历史起点需另接|
|证券资料|security_reference 按交易所和代码去重匹配 5,588 个有上市日的主档，2,363 个早于 2015-01-05。最新 stock_basic 修订 5,932 个代码，347 行有退市日|263 个主档未匹配，另有 3,225 个起点在主日线范围内，未全量核实首日成交|
|股票日线与每日指标|daily 从 2020-02-04 起 1,610 天，daily_basic 从 2021-01-04 起 1,448 天，stk_limit、suspend_d 从 2020-01-02 起各 1,611 天，均至 12-25|末日 5,577 条 daily 逐代码匹配，前收、总股本、流通股本、流通市值、自由流通股本、上下限各 5,577 个非空。未验证全部年度及单位|
|复权|adj_factor 1,692 天，最新修订 5,585 个代码有因子。market_adjustment_factor 仍空。external_adjustment_event 有 50,345 行、3,802 个代码|需核对事件分项与逐日锚点，不能直接证明现金分红与送转|
|指数|index_daily 从 2021-01-04 起 1,450 天。000001.SH、000300.SH、399001.SZ、399006.SZ 各 1,450 天，000852.SH、000905.SH 各 10 天，成交额均有值|没有 INDEXA 需要的 399107.SZ、399102.SZ，也没有 000688.SH 和 899050.BJ。未见 index_daily_major 修订|
|行业|index_member_all 从 12-15 至 12-27 共 12 个批次日期。最新修订 7,945 行、5,935 个代码，最早 in_date 为 1984-05-09，2,002 行有 out_date，一级、三级名称各 7,945 个非空|可尝试按进出日期重建。批次含非交易日，不能当成连续历史或当时可见证据|
|板块与估值|dc_member 488 天，sw_daily 1,691 天，最新样本含 pe、pb。未见 tdx_index、tdx_member、tdx_daily、index_weight、namechange、dividend、fina_mainbz 非撤回修订|按既定口径补采，单个来源缺失结论限于本轮核查的生产路径|
|时点与账户|daily、daily_basic、stk_limit、adj_factor、index_daily、sw_daily 均为 0 天有当日北京时间 15:00 前可见修订。账户快照和授权各 0 条|15:00 仅用于对照指数直接路径，其他按各自决策时点。研究重建需单独举证。不得把新记录倒填为旧日可见|

## 对照依据

回测与公式源码参考 origin/dev 62e4835，关键路径为 app/formula/infrastructure/evaluator 下 blocks.go、section.go 以及 app/backtest/internal/svc 下 replay_snapshot.go、index_history.go。未验证部署二进制或发起回测。

---

# 168 个函数的生产数据核查

2026-12-26 北京时间 00:37 起，直查 QuantLab 生产 quantlab_market_data，连接均返回 transaction_read_only=on。最后完整日 2026-12-25。以下按[清单](audit.md)的组和名称映射。源码路径对照 2663413，未核验线上运行二进制与该提交完全相同。没有提交回测、写库或读取账户内容。

## 先判断数据能否供给

|对应范围|生产证据|对回测的影响|
|---|---|---|
|A 47、B 40|日历与主日线同步记录对齐 2,912 个开市日，详见下文|87 项优先用常量、代码、日期和原始日线验证。表达式继承输入依赖，零周期、动态偏移、复权和嵌套外部数据另验|
|C 30|主日线从 2015 年开始，主档上市日全空|EMA、MACD 等能取得长序列，仍需证明初值和首日状态。FILTER 现有上市日起算路径缺必要字段。不能统一承诺 30 项通过|
|D 34|普通排名可取当日行情。行业、板块、跨标的和指数各有不同缺口|RANK 等先核对历史样本与停牌。SECURITY、INDEX_CLOSE 即使标真也需单独验证。INSORT、INSUM、CALCSTOCKINDEX 还需被引指标版本与依赖|
|E 12|股本、限价有值，名称、分红、主营披露等证据不齐|FINANCE、DYNAINFO 按参数验收。其余见下表，不能以表有行判定可回放|
|F 5 及 MY. 分支|market_account_formula_snapshot 与 market_account_formula_access 均 0 行|没有可供历史回放的账户快照，禁止用当前值回填|

## 原始日线及上市起点

- public.market_sync_day 的 tushare-daily-raw-v1 从 2015-01-05 至 2026-12-25，累计申报 12,110,150 行，2,912 个开市日均有正数批次。这是批次汇总，未逐日逐股验证。
- 以 security 关联 market_bar，末日 5,851 个主档中 5,577 个有日线、成交额及正开收盘、正低价、高价不低于低价、正成交量。其余 274 个未区分停牌、退市、未上市或数据缺失。该日正 adj_factor 为 0 个。
- 000001、600519 各有 2,912 条，300750 有 2,075 条（始于 2018-06-11），三者成交额均非空，adj_factor 全空。market_adjustment_factor 为空。external_adjustment_event 有 45,929 条、3,602 个代码，不能证明与分红明细或日线因子语义相同。
- security 上市日、退市日、行业均为 0/5,851 非空。app/backtest/internal/svc/replay_snapshot.go 的 PrepareSnapshot 直接按上市日匹配交易日和首日成交，loadEquity 也要求交易日不早于上市日。这两条查询按当前数据无法得到相应有效日线。普通行情覆盖另有 supplement.go 补充逻辑，不能推断所有回测都失败。
- market_ingest.security_reference 的 stock_basic 有 5,940 行、5,932 个代码，按代码及交易所匹配主档后去重为 5,585 个，266 个未对上。其中 2,363 个早于主日线起点，3,222 个在起点及之后。bao_history_v1.listings 另可匹配 5,223 个，不能相加。全量首日联查两次超时，按代码排序取前 100 个起点及以后样本，100 个均有首日正成交量，不能外推。300750 上市日有行情，000001 上市于 1991 年，首日不在库内。

## 扩展数据及可见时间

下表的天数按 DaoShare 完整批次统计，不表示连续。按 daily_revision 未撤回记录另算北京时间可见性。历史补录时间不能直接视为原始发布时间，15:00 仅为现有指数直接引用路径的判断标准。

|依赖及函数|现场结果|待补证据|
|---|---|---|
|daily、AMO、DYNAINFO(93/94)|2021-07-23 起 1,316 天，末日 5,577 行价量额齐全|与主日线单位、停牌及前序有效日对齐|
|daily_basic、FINANCE(1/7/40/46)|2021-12-29 起 1,208 天，末日 5,577 行总股本、流通股本、流通市值、自由流通股本均非空|仅 10 个日期有当日或更早可见的修订，逐日验证真实可用时间|
|stk_limit、DYNAINFO(26/27)、涨停统计|1,371 天，末日 5,662 行，日线 5,577 个代码均匹配上下限|原始限价与复权行情分开，只有 10 天有当日或更早可见修订|
|INDEX_CLOSE、INDEXA、MAINZSHQ|index_daily 的沪指、沪深300、深成指、创业板各 1,210 天，中证500、1000 各 10 天。15:00 前可见修订为 0 天|loadIndex 可能给出 NOT_PUBLISHED。研究模式另有 index_history.go 重建，六个指数分别有 1,693 天历史，前四各 370 天、后两各 7 天标为 INDEX_MATCH。hs300_pair 有 2,122 行。未逐日验证 latest、版本、收盘价及配对，不能当作可用天数|
|行业、板块、涨跌家数及估值|dc_member 有 488 天，sw_daily 1,451 天，index_member_all 10 天。未见 tdx_index、tdx_member、tdx_daily、index_weight 未撤回修订|东方财富板块不能直接替代通达信。行业排名、板块归属、指数成分及统计需要逐日完整成分和相应口径|
|DIVFACTOR、SPLIT、SPLITBARS|adj_factor 完整批次 1,490 天，8 天有当日或更早可见修订，未见 dividend 修订|核对复权锚点、实际生效日和每股分红送转，禁止从复权变化猜事件|
|名称系列、MAINBUSINESS|未见 namechange、fina_mainbz 分证券修订，stock_basic 仅 12 个批次日期|当前名称无法证明历次更名及主营披露时点|

## 验收边界

本次证明数据存在性、部分字段完整性、部分关联与时间限制。未对生产提交 168 个任务，未验证全部参数、全部年度、回测真实读取或逐日数值。后续按相同代码、版本、日期、复权、决策时点逐项记录可取数、可计算、可复现三项结果。对于回填数据须区分当时实际可见与事后研究重建，分别给出依据。
