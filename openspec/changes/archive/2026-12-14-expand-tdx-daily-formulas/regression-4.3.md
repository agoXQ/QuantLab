# 4.3 两仓对照记录

PRD 的 9 组共 139 个条目逐项核对。目录测试直接读取 PRD，验证已开放的函数入口，并核对 `AMOUNT` 字段与 `NOT` 操作符。下表给出独立可复算或 PostgreSQL 夹具的预期值。通达信手册用于核对公开语义，客户端逐标的导出对账仍待取样。 [通达信函数列表](https://help.tdx.com.cn/gspt/docs/markdown/redword/functionlist.html)

## AC-1.1

证据见 TestTDXDailyMath。

| 条目 | 夹具预期 |
|---|---|
| `AMO` | 1,250,000 元 |
| `DATE` | 1261211 对应 2026-12-11 |
| `REVERSE` | 15 取反为 −15 |
| `RANGE` | 15 位于开区间 (10,15) 得 0 |
| `BETWEEN` | 15 位于 15 与 10 的闭区间得 1 |
| `MAX6` | 六元样本最大值 15 |
| `MIN6` | 六元样本最小值 −6 |
| `ACOS` | ACOS(0) = π/2 |
| `ASIN` | ASIN(1) = π/2 |
| `ATAN` | ATAN(1) = π/4 |
| `COS` | COS(0) = 1 |
| `SIN` | SIN(0) = 0 |
| `TAN` | TAN(0) = 0 |
| `EXP` | EXP(1) = e |
| `LN` | LN(1) = 0 |
| `LOG` | LOG(100) = 2，LOG(0) 未知 |
| `SQRT` | SQRT(16) = 4，负数未知 |
| `POW` | POW(2,3) = 8 |
| `CEILING` | CEILING(−1.25) = −1 |
| `FLOOR` | FLOOR(−1.25) = −2 |
| `INTPART` | INTPART(−1.25) = −1 |
| `FRACPART` | FRACPART(−1.25) = −0.25 |
| `ROUND` | ROUND(−1.5) = −2 |
| `ROUND2` | 1.005 和 −1.005 保留两位为 1.01 和 −1.01 |
| `ZTPRICE` | 昨收 10.05、幅度 10% 的理论涨停 11.06 元，官方夹具 12.56 元 |
| `DTPRICE` | 同样本理论跌停 9.05 元，官方夹具 7.54 元 |

## AC-1.2

证据见 TestTDXRefDateAsOfAndHistory、TestTDXDailyWindows。

| 条目 | 夹具预期 |
|---|---|
| `REFV` | 动态偏移 2 得 12，无较早记录时未知 |
| `REFDATE` | 目标 2026-12-08 收盘 13，未来日、停牌无行和窗口外日期均未知 |
| `BARSLASTS` | 第二次向前命中距离 3 |
| `BARSSINCEN` | 三日窗口最早命中距离 2 |
| `BARSSINCE` | 从首次命中至末日距离 3 |
| `BARSLASTCOUNT` | 连续成立 2 根，断开归零 |
| `TFILT` | 区间内取原值 12，区间外未知 |
| `HOD` | 五日窗口得到排名 3 |
| `LOD` | 四日窗口得到排名 3 |
| `HHVLLV` | 滑动窗口高值 12、低值 9 |
| `MULAR` | 末两项积为 90，全历史积含零得 0 |
| `SUMBARS` | 达到 19 用 2 根，无法达到 500 时返回已知窗口 6 根 |
| `SUMBARSX` | 达到 19 用 2 根，无法达到 500 时未知 |
| `TOPRANGE` | 回看 2 根 |
| `LOWRANGE` | 回看 1 根 |
| `FINDHIGH` | 样本中的第二高为 12 |
| `FINDHIGHBARS` | 第二高距当日 3 根 |
| `FINDLOW` | 样本最低为 9 |
| `FINDLOWBARS` | 最低距当日 1 根 |

## AC-1.3

证据见 TestTDXDailyState、TestTDXControlFlow。

| 条目 | 夹具预期 |
|---|---|
| `UPDOWN` | 持平为 0，下跌为 −1，无前值时未知 |
| `UPNDAY` | 两日上涨为 1，持平后为 0 |
| `DOWNNDAY` | 两日下跌为 1 |
| `NDAY` | 连续两日高于 11 得 1 |
| `EXISTR` | 指定历史区间存在命中得 1 |
| `LAST` | 指定历史区间条件全成立得 1 |
| `ISVALID` | 历史引用无前值为 0，后来有效为 1 |
| `IFN` | 条件真返回 10，假返回 5 |
| `VALUEWHEN` | 未触发前未知，触发后保持 14 |
| `TMA` | 样本次日 8 |
| `MEMA` | 样本第三日 12.5 |
| `EXPMA` | 样本第三日 12.5 |
| `EXPMEMA` | 样本第二日未知、第三日 12 |
| `DMA` | 权重 0.25 的第三日为 11.375 |
| `AMA` | 权重 0.25 的第三日为 11.375 |
| `SAR` | 完成初始化后样本值 9 |
| `SARTURN` | 反向转换依次为 −1、1 |
| `FILTER` | N=0 时首个信号为 1，后续为 0 |
| `TFILTER` | 双信号夹具保留顺序 1、2 |
| `TTFILTER` | 四类信号输出 1、2、3、4，同日冲突样本为 0 |
| `IFC` | 真分支返回 7，未选分支的负偏移不执行 |
| `TESTSKIP` | 真值中止并返回未知，假值继续得到 42 |

## AC-1.4

证据见 TestTDXDailyMath、TestTDXDailyWindows、TestTDXPriceVolumeCompatibilityFixture 与双仓浏览器回归。

| 条目 | 夹具预期 |
|---|---|
| `AMOUNT` | 金额 1,250,000 元 |
| `HHV` | 零窗口从首条覆盖记录得到 12 |
| `HHVBARS` | 零窗口高值距今 2 根 |
| `LLV` | 零窗口最低值为有效的 0 |
| `LLVBARS` | 零窗口低值距今 4 根 |
| `SUM` | 零窗口累加为 51 |
| `TR` | 最后日区间 4、相对昨收最大跳空 7，结果 7 |
| `SMA` | 样本收盘 10、12、9、13，SMA(C,3,1) = 299/27 |
| `EMA` | 同四根样本 EMA(C,3) = 11.5 |
| `WMA` | 同四根样本 WMA(C,3) = 11.5 |
| `CROSS` | 最后日收盘从开盘价下方上穿，结果 1 |
| `LONGCROSS` | 同一 K 线夹具，兼容口径 2025-06-05 触发，旧口径 2025-06-09 触发 |
| `EXIST` | 末两日至少一次收盘高于开盘得 1 |
| `EVERY` | 末两日并非均高于开盘得 0 |
| `NOT` | 末日上涨条件取反得 0 |
| `MAX` | 收盘 13、开盘 10 时得 13 |
| `MIN` | 同样本得 10 |
| `ABS` | 同样本价差绝对值为 3 |

## AC-2.1

证据见 TestPostgres_TDXSecurityHistoryAndST。

| 条目 | 夹具预期 |
|---|---|
| `CODE` | 沪市同号夹具返回不带市场后缀的代码 |
| `STKNAME` | 深市旧名、ST 深市新名按交易日和公告可见性变化 |
| `CODELIKE` | 同号证券筛选匹配代码的指定前缀 |
| `NAMELIKE` | ST 前缀筛选在公告生效后命中深市证券 |
| `NAMEINCLUDE` | 与 ST 属性及代码联用时仅命中深市证券 |
| `GETNAMEOFCODE` | 指定沪市返回沪市同号名称，无法唯一确定市场时未知 |

## AC-2.2

证据见 TestPostgres_TDXBlockHistoryAndMarketNumbers。

| 条目 | 夹具预期 |
|---|---|
| `HYBLOCK` | 银行 |
| `DYBLOCK` | 广东 |
| `MOREHYBLOCK` | 新三级 |
| `LEVEL1HYBLOCK` | 当前新一级、上一日原一级 |
| `GNBLOCK` | 科技概念更新为航运概念、科技概念 |
| `FGBLOCK` | 完整后返回低估值 |
| `ZSBLOCK` | 成分完整后返回科创50 |
| `GNBLOCKNUM` | 2 |
| `FGBLOCKNUM` | 缺页未知，补齐后为 1 |
| `ZSBLOCKNUM` | 不完整未知，补齐 50 只成分后为 1 |
| `HYZSCODE` | 880101 |
| `GNBKZSCODE` | 顺序为 880104、880105 |
| `FGBKZSCODE` | 880103 |
| `INBLOCK` | 航运概念的相同股票因固定快照和最新快照不同产生 1、0 |
| `BLOCKSETNUM` | 成分完整的空板块为 0，缺页板块未知 |
| `ADVANCE` | 科创50完全成分的上涨家数 31 |
| `DECLINE` | 科创50完全成分的下跌家数 19 |
| `HYSYL` | 银行板块盘后市盈率 12.25 |
| `HYSJL` | 银行板块盘后市净率 0.75 |
| `INDEXA` | 深市综合指数夹具成交额 6,000,000 元 |
| `INDEXADV` | 科创50 完整后为 31 |
| `MAINZSHQ` | 逐一验证 M=0–5 与 N=0–4 的 30 个组合，基准收盘 B 下字段依次为 B、B−1、B+2、B+5、B−4 |
| `TOTALHQINFO` | N=1–6 逐一验证，期望 2、1、1、1、3、10 |

## AC-2.3

证据见 TestTDXCrossSectionAlignmentAndDeduplication、TestPostgres_TDXCrossSectionSnapshotAndCancellation。

| 条目 | 夹具预期 |
|---|---|
| `CALCSTOCKINDEX` | 池外证券的嵌套指标输出 36，停牌断行未知 |
| `HORCALC` | 同日等权均值 80/3，缺权重时保留诊断 |
| `INSORT` | 等值定序后降序首位 1，升序下样本排名 2 |
| `INSUM` | 合计 80、均值 80/3、极值 30 和 20、极值位置 1 和 3 |

## AC-2.4

证据见 TestPostgres_TDXCorporateActionsVisibilityAndAnchors。

| 条目 | 夹具预期 |
|---|---|
| `MAINBUSINESS` | 公告可见前旧主营，可见后新主营乙、新主营甲 |
| `SPLIT` | 最新送转比例 0.5、最新每股税前现金 1.8 |
| `SPLITBARS` | 送转事件距当前 2 根实际日 K，现金事件距当前 1 根 |
| `DIVFACTOR` | 前复权历史因子 2/2.5，末端归一为 1 |

## AC-2.5

证据见 TestTDXStringFunctions、TestPostgres_TDXAccountSnapshotAndAccess。

| 条目 | 夹具预期 |
|---|---|
| `CON2STR` | 两位格式转换后可还原 20.13 和 30.38 |
| `VAR2STR` | 取上一样本的一位文本再转数字得到 20.1 |
| `STR2CON` | 无法转换的文本保持未知 |
| `STRLEN` | 中文样本通达信为 6 个 GBK 字节 |
| `STRCAT` | A 与 股 拼接后长度为 3 字节 |
| `STRCAT6` | 六段拼接样本长度 8 字节 |
| `STRSPACE` | 中 后补空格长度为 3 字节 |
| `SUBSTR` | 从第 2 字节截取 4 字节有效，跨字符边界未知 |
| `VARCAT` | C 为 30.375 时拼接结果回转数值为 300 |
| `VARCAT6` | 六段拼接可转回 10.25 |
| `STRCMP` | 相同字符串返回条件成立 |
| `FINDSTR` | 多头开仓 中搜索 开仓 返回条件成立 |
| `ZHBLOCK` | 排序返回 A组合,B组合 |
| `ZDBLOCK` | 返回观察，其他账号独立 |
| `ZHBLOCKNUM` | 2，未设置时 0 |
| `ZDBLOCKNUM` | 1，未设置时 0 |
| `TOKENWORD` | 两账户分别返回甲、乙，未设置为空，历史缺快照未知 |

## 执行与数据隔离

| 检查 | 实测 |
|---|---|
| 通达信日线 | 2025-06-05 的试算与选股均命中 000001，选股公式哈希与试算一致。回测于 2025-06-06 09:30 北京时间成交。 |
| 旧策略 | 版本创建省略口径，回读为 `quantlab_v1`。同一 LONGCROSS 价量序列在 2025-06-09 命中，次日开盘成交。 |
| 未来数据 | 添加 2025-06-12 收盘价 1,000 后，2025-06-05 的试算与选股不变，REFDATE 对未来日期仍返回未知。REFX 返回明确的拒绝信息。 |
| 固定快照 | 旧快照 16 的自由流通股本为 100，修订快照 19 为 10。最新试算、选股和新回测均无该信号。旧快照执行仍命中，失败任务重试仍用 16，逐笔成交的时间、代码、价格、数量与费用与初次成功的基准一致。 |
| 维护和恢复 | PostgreSQL 覆盖发布可见性、同日修订、成分增删、历史名称、权息和账号授权。供应商翻页、字段及回补检查使用离线 DaoShare 接口夹具。 |

附加回归覆盖 `FINANCE(1/7/40/46)`、`DYNAINFO(26/27/93/94)` 及 `DAILY_IS_ST` 的命中、非 ST、缺覆盖三态。未核验的 `MAINZSHQ` N=5–9 和 `TOTALHQINFO` 新编号保持关闭。实际 DaoShare 历史覆盖和客户端原生样本未在此次执行中取样。

## 复跑入口

浏览器用例为 QuantLab-FE 的 `scripts/formula-e2e.browser.mjs`。用新建的本机 `e2e` PostgreSQL 库启动 User、Market、Formula、Strategy、Backtest 与 Gateway，再启动 Vite。设置 `QUANTLAB_BACKEND_ROOT`、`QUANTLAB_BROWSER_URL` 和 `FORMULA_E2E_FIXTURE_DSN`。先用 `FORMULA_E2E_PHASE=seed go test ./app/formula/tests -run "^TestPostgres_FormulaE2EFixture$" -count=1` 初始化，随后用 `node --test scripts/formula-e2e.browser.mjs` 执行。浏览器程序会在同一隔离库注入一次行情读失败，并追加未来行和修订。下一次运行使用新库。
