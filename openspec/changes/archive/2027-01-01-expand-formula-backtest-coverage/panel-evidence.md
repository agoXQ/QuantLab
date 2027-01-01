# 3.8 · 缺口、发布时间与多年逐日复算增量

2026-12-28，PRD v2.2 / TD v1.2，Coding。保留[上一轮验收边界](visible-at-acceptance.md)与[逐项依据](visible-at-168.md)。只读使用公共行情。没有真实账户、生产写入或可见时间回填。

## 11,004 个待查股票日

在日线版本 2026.06.18.135738 内逐股检查首末报价间的市场开市日。日历取该版本所有报价日期的并集。它不能发现全市场整天缺失、整只证券缺失或上市首尾截断。原 11,021 个键中，配对归档已覆盖 8 条日线候选及 9 个停牌，复核后还剩 11,004 个唯一键。只读提取这些键的生产日线、完整修订、停复牌与补采状态。查询超时后分批重读缺少的键，按主键、集合差及行数核对。分批交易快照不保证跨批同一时点。

|互斥主证据|股票日|核对内容|
|---|---:|---|
|同代码全天停牌|9,427|DaoShare 当前完整、未撤回 suspend_d 修订，S 且无时段。原日末前可见 0 条|
|早期归档|590|2020-02-03 至 06-01 的原始压缩包与 stage.db 登记 SHA-256、2,109 行一致，按完整证券标识及日期匹配|
|北交所历史代码|109|[北交所代码映射](https://www.bse.cn/service/code_mapping.html)与[切换日期](https://www.tfzq.com/1972922256149561345.html)，只对切换前北交所缺口查原代码。15 股、17 个区间，全部匹配 S|
|长期暂停上市|876|BaoStock 不复权日线 tradestatus=0。[000670 恢复上市公告](https://static.cninfo.com.cn/finalpage/2022-08-22/1214345659.PDF)对应余下 578 日，[000792 恢复上市公告](https://static.cninfo.com.cn/finalpage/2021-08-03/1210641780.PDF)对应 298 日|
|时段特殊|2|BaoStock 非交易状态与[688766 停牌公告](https://paper.cnstock.com/html/2025-11/26/content_2150163.htm)、[688005 延期停牌公告](https://star.sse.com.cn/disclosure/listedinfo/announcement/c/new/2026-01-16/688005_20260116_ZIG4.pdf)交叉检查|

生产已有 BaoStock 非交易记录 2,359 条，本次定向查询 70 股取得 1,951 条，去重覆盖 4,171 个键。新查 668 条量额为空，其他 1,283 条为零，空值保持为空。未声称全量双源。11 个键有混合记录或冲突，其中 7 个有 CONFLICT。5 个冲突的参考价与前收减当次现金分红后按分取整一致，另外 2 个同日多种停复牌记录的参考价与前收一致。仅核对数值，不消除源冲突。

隔离事务将 7,480,818 个原始报价、8 个候选报价、11,013 个无报价状态合并为 7,491,839 行核查视图。后两组均不作为可执行日线。补齐了所查缺口的事后状态，不能据此回写历史报价或断言当时可知。未把停牌估值当成交，未跨缺口连接三日窗口。

## 26 项的原版证据

|函数|实查与仍需取得的材料|
|---|---|
|INDEX_CLOSE、MAINZSHQ、INDEXA|生产 index_daily 本轮读到 1,459 条修订，当日北京时间 15:00 前含整点为 0。隔离归档 index_daily 与 index_daily_major 各 723 日均为 0。需当时同版指数收盘和金额、单位、发布时间与更正链|
|INDEXADV、ZSBLOCK、ZSBLOCKNUM|归档 index_weight 66 日，另查生产 breadth_input 的 4 日权重，均无原日末内版本。需完整基准成分、调整生效日、发布时间及修正历史，INDEXADV 另需当日行情|
|ADVANCE、DECLINE、HYSJL、HYSYL、BLOCKSETNUM、DYBLOCK、FGBKZSCODE、FGBLOCK、FGBLOCKNUM、GNBKZSCODE、GNBLOCK、GNBLOCKNUM、HORCALC、HYBLOCK、HYZSCODE、INBLOCK、INSORT、INSUM|tdx_index、tdx_member、tdx_daily 各 11 日，日末内均为 0。需按逐项表补同日目录、成员、行情或估值的完整发布版及原时间，不能从现有板块关系倒推|
|SPLIT、SPLITBARS|dividend 706 日均晚于当日。14,520 行有实施公告日期、实施状态及匹配的除权日，原始 payload 含 published_at 的为 0。抽核[中油资本实施公告](https://file.finance.sina.com.cn/211.154.219.97%3A9494/MRGG/CNSESZ_STOCK/2025/2025-6/2025-06-25/11199702.PDF)的每 10 股派 0.57 元、无送转，与 2025-07-03 批次中每股 0.057 元一致。该日共 47 行。单条金额相同不能证明整批原版、全量更正与连续交易日历。生产外部因子也无法恢复派息明细|

上述日数有重叠。检查沿用 visible_at，不要求新增 published_at 数据库列。原始字段只是线索，需要将可信发布凭据与实际内容版本绑定。复跑 TestObservedThird 和 TestRawBoards 均通过，事后运算与拦截行为单独计，不计为历史准入。

## 全市场逐日信号复算

2020-01-02 至 2026-06-22，5,520 股。逐日将当时输入送入回测 FormulaExecutor，按代码比较每个输出，拒绝重号、漏号、非预期空值和非有限值。独立 Go 算法直接从原始日线算出期望，误差限为 1e-9 × max(1, |期望值|)。没有用引擎结果作为基准。核对的是信号值与空值，没有逐日执行全部委托、持仓、费用和净值复算。

|用例|函数数|每函数日期数|每函数股票日数|
|---|---:|---:|---:|
|TestPanelReplay 与 TestMorePanel|27|1,565|7,480,818|
|TestSectionPanel|3|1,565|7,480,818，末日 2 条零量记录必须为空且不参与排名和均值|
|TestRollingPanel|12|1,563|7,464,760，SQL 另以日期序号差和 lag(d,2) 复核|

合计 314,001,660 个输出位置，含 6 个预期空值。与年度样本覆盖重叠，不叠加为通过函数总数。其余函数的覆盖、受阻状态见逐项表。3.8 未完成。

## 隔离重跑说明

- 后端 app/backtest/testdata/stage_gaps.sql 分段执行。在一次性库恢复原 market_ingest，创建 bars、sec 后导入冻结版未复权日线及 STOCK 证券主表，再执行建索引与缺口部分。
- 以 pending 的代码、日期、带市场后缀的标识作为 g，按小批次执行 gap_lookup.sql 的只读查询模板。结果按列顺序导入 facts。根据北交所对照导入 aliases，对切换前缺口用原代码及 .BJ 后缀同法载入 legacy。生产只读，未保存连接信息。
- 从已核摘要的压缩包按证券、日期、停复牌类型、时段填入 historic，缺时段用空串。使用 BaoStock 日线 adjustflag=3，按完整证券和日期核对，填入 bao 的 OHLC、量额、交易状态和观测时间。只取缺口键，缺值保留 NULL。受来源后续修订影响，重新采集时统计可能变化。
- 开启事务依次执行 gap_evidence.sql、check_gaps.sql 并回滚。check_publication.sql 独立只读执行。QL38_PANEL 指向该隔离库运行四个 Panel 用例，QL35_SAMPLE 指向隔离归档运行 TestObservedThird、TestRawBoards。结束后销毁临时明细。
