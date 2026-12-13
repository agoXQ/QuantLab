## 用户目标与非目标

在 QuantLab 中运行通达信 A 股盘后选股和日线回测公式。范围承接用户指定的两组函数，包含现有日线可计算项，以及可由 DaoShare 和 QuantLab 自有数据维护的项目。既有 `FINANCE`、`DYNAINFO` 和历史 ST 作为回归项。分时、实时盘口、筹码、事后回画及客户端绘图属于本变更范围之外。

## 主流程与异常

1. 用户在公式编辑器搜索函数，查看日线口径、参数、单位及所需数据，使用补全录入表达式。
2. 用户在试算、选股或回测指定交易日。同一证券、日期、复权口径与数据快照得到一致的函数值。回放只读取该日期当时可见的资料。
3. 日线、板块成分、历史名称或事件缺失时，保留未知并提示缺失原因。停牌、无效数值、预热不足和合法空名单能被区分。
4. 维护任务按交易日或事件时间增量执行，记录覆盖，失败重试后恢复，历史补录可续跑。数据源和口径随结果可追溯。

## 验收条件与编号

| 编号 | 用户可验收的范围 |
|---|---|
| AC-1.1 | 基础与数学。支持 `AMO DATE REVERSE RANGE BETWEEN MAX6 MIN6 ACOS ASIN ATAN COS SIN TAN EXP LN LOG SQRT POW CEILING FLOOR INTPART FRACPART ROUND ROUND2 ZTPRICE DTPRICE`。验证日期编码、金额单位、舍入、边界、数学定义域和官方限价与理论限价的区别。 |
| AC-1.2 | 日期、位置与窗口。支持 `REFV REFDATE BARSLASTS BARSSINCEN BARSSINCE BARSLASTCOUNT TFILT HOD LOD HHVLLV MULAR SUMBARS SUMBARSX TOPRANGE LOWRANGE FINDHIGH FINDHIGHBARS FINDLOW FINDLOWBARS`。日线 TFILT 支持纯日期区间。验证目标日期不可见、并列、零窗口、动态参数和不足预热。 |
| AC-1.3 | 条件、递推和流程。支持 `UPDOWN UPNDAY DOWNNDAY NDAY EXISTR LAST ISVALID IFN VALUEWHEN TMA MEMA EXPMA EXPMEMA DMA AMA SAR SARTURN FILTER TFILTER TTFILTER IFC TESTSKIP`。验证分支、提前结束、状态连续性、初值、同日信号冲突及历史截断。 |
| AC-1.4 | 已有 `AMOUNT HHV HHVBARS LLV LLVBARS SUM TR SMA EMA WMA CROSS LONGCROSS EXIST EVERY NOT MAX MIN ABS` 支持兼容验收。通达信兼容口径下修正 `LONGCROSS` 和适用的零窗口语义，核对递推与边界。既有保存公式和策略沿用其原有语义，用户能显式选择迁移。 |
| AC-2.1 | 证券历史属性。支持 `CODE STKNAME CODELIKE NAMELIKE NAMEINCLUDE GETNAMEOFCODE`，按日期验证曾用名及同代码跨市场识别。回归 `DAILY_IS_ST` 的命中、非 ST 和名单缺失三个状态。 |
| AC-2.2 | 历史板块归属和盘后市场指标。支持 `HYBLOCK DYBLOCK MOREHYBLOCK LEVEL1HYBLOCK GNBLOCK FGBLOCK ZSBLOCK GNBLOCKNUM FGBLOCKNUM ZSBLOCKNUM HYZSCODE GNBKZSCODE FGBKZSCODE INBLOCK BLOCKSETNUM ADVANCE DECLINE HYSYL HYSJL INDEXA INDEXADV MAINZSHQ TOTALHQINFO`。后两个函数仅纳入可由可信日线或盘后统计获得、且口径已核验的编号。验证成分增删、成分排序、指定板块与全市场的统计差异。 |
| AC-2.3 | 跨证券和横截面。支持 `CALCSTOCKINDEX HORCALC INSORT INSUM`。验证在同日的实有成分内引用指标输出、排名、加权聚合及缺数。循环引用给出可诊断错误。 |
| AC-2.4 | 主营及公司行为。支持 `MAINBUSINESS SPLIT SPLITBARS DIVFACTOR`。验证公告可见日前后、分红送转的生效日、不同复权方式与暂停交易时的周期计数。 |
| AC-2.5 | 字符与用户数据。支持 `CON2STR VAR2STR STR2CON STRLEN STRCAT STRCAT6 STRSPACE SUBSTR VARCAT VARCAT6 STRCMP FINDSTR ZHBLOCK ZDBLOCK ZHBLOCKNUM ZDBLOCKNUM TOKENWORD`。用户板块和标识使用 QuantLab 自有数据，验证未设置、历史无快照、跨账户隔离，以及字符串比较、转换和序列对齐。 |
| AC-2.6 | 维护及恢复。用 DaoShare 验证分批拉取、重复入库、交易日补录、晚更新及回补恢复。历史名称、板块、财务和公司行为按当时可见的数据读取。来源未满足字段、口径或覆盖时，在相应范围保留未开放状态并说明原因。 |
| AC-3.1 | 试算、选股、回测与 DSL 目录联调。目录准确展示已开放的日线能力和参数。公式能通过搜索、补全、校验、保存和执行。已有 `FINANCE`、`DYNAINFO` 和价量公式回归通过。 |
| AC-3.2 | 前视和异常。验证未来日期引用、事后回画、分时和实时编号拒绝执行，截掉未来数据前后历史结果一致。错误区分未知函数、参数无效、当前场景不可用和数据不足。 |
| AC-3.3 | 批量运行。对同一个固定股票池、日期区间及多板块公式验证批量读数、取消与资源上限。技术设计阶段提交可验收的数据规模、耗时和内存目标。 |

## 本次发布的 AC-2.2 验收调整

`MAINZSHQ` 保留 M=0–5、N=0–4，`TOTALHQINFO` 保留 N=1–6。用公开编号说明、可复算夹具和 DaoShare 已采样数据核对编号、数据来源与缺失处理。两个函数的通达信客户端逐值复核不列入本次发布的必测项。已有客户端观察保留在测试报告中。

## 待确认事项

确认 PRD v1 的范围和上述行为口径。已将通达信兼容语义显式应用于迁移后的公式作为候选产品决定，以保护已保存策略的历史结果。全量历史起点、兼容模式落点、发布批次和批量性能目标在技术设计中评审。

需求依据为 2026-12-13 用户要求完善此前回复中的「已有数据，主要是补公式实现」及「已有数据或可用 DaoShare 维护」两组。供应商样本覆盖 `tdx_index`、`tdx_member`、`tdx_daily`、`index_member_all`、`sw_daily` 和 `fina_mainbz`，样本结果用于可行性判断。
