# TD v1.2 逐函数结果 · 隔离环境

TD v1.3 见[新逐项清单](cash-168.md)与[开盘结算诊断](cash-evidence.md)。以下为旧版留档。

[交易账本与原始公告复核](chain-evidence.md)覆盖 65 项多年信号和 33 项组合账本。两项分红新增单日证明，仍有 24 项缺合格历史样本。资金和持仓异常阻断交易验收。下文原分类保留历史范围。

2026-12-28 增量见[3.8 多年逐日复算与证据](panel-evidence.md)。42 项增加全市场多年信号核验，原分类仍表示年度或局部回测覆盖。11,004 个缺口已查到事后状态，仍缺历史时点证明。

2026-12-28。按 PRD 序号列出 168 个函数，每项只计入一组。[验收说明](visible-at-acceptance.md)列出数据范围及阻塞原因。年度样本限 2024 年 242 个交易日。事后算术核对不能用于当日下单。表中5 日组使用生产行情只读切片。[上轮验证](production-168.md)中的旧研究配对不作为本轮历史准入。

|编号|函数|核验表达式|本轮分类|依据与限制|
|---:|---|---|---|---|
|1|ABS|`ABS(-C)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `ABS(-C)` · 1,565 日。组合账本 52 单、52 笔成交，未过资金持仓验收|
|2|ACOS|`ACOS(C/H)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `ACOS(C/H)` · 1,565 日。组合账本 875 单、874 笔成交，未过资金持仓验收|
|3|AMO|`AMO()`|年度|688348 · Python 逐日复算及成交核对。多年信号 `AMO()` · 1,565 日。组合账本 1841 单、1835 笔成交，未过资金持仓验收|
|4|ASIN|`ASIN(C/H)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `ASIN(C/H)` · 1,565 日。组合账本 2152 单、2150 笔成交，未过资金持仓验收|
|5|ATAN|`ATAN(C)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `ATAN(C)` · 1,565 日。组合账本 52 单、52 笔成交，未过资金持仓验收|
|6|BETWEEN|`BETWEEN(C,L,H)`|年度|688348 · Python 逐日复算及成交核对|
|7|CEILING|`CEILING(C+0.1)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `CEILING(C)` · 1,565 日。组合账本 52 单、52 笔成交，未过资金持仓验收|
|8|CODE|`STRCMP(CODE(),'688348')`|年度|688348 · Python 逐日复算及成交核对|
|9|CODELIKE|`CODELIKE('000')`|年度|688348 · Python 逐日复算及成交核对|
|10|CON2STR|`STRCMP(CON2STR(C,0),'5')`|年度|688348 · Python 逐日复算及成交核对|
|11|COS|`COS(C-C)=1`|年度|688348 · Python 逐日复算及成交核对。多年信号 `COS(C/H)` · 1,565 日。组合账本 875 单、874 笔成交，未过资金持仓验收|
|12|DATE|`DATE()`|年度|688348 · Python 逐日复算及成交核对。多年信号 `DATE()` · 1,565 日。组合账本 16 单、9 笔成交，未过资金持仓验收|
|13|DTPRICE|`DTPRICE(C,0.1)`|年度|688348 · Python 逐日复算及成交核对|
|14|EXP|`EXP(C-C)=1`|年度|688348 · Python 逐日复算及成交核对。多年信号 `EXP(C/H)` · 1,565 日。组合账本 2152 单、2150 笔成交，未过资金持仓验收|
|15|FINDSTR|`FINDSTR('abc','b')`|年度|688348 · Python 逐日复算及成交核对|
|16|FLOOR|`FLOOR(C+0.3)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `FLOOR(C)` · 1,565 日。组合账本 52 单、52 笔成交，未过资金持仓验收|
|17|FRACPART|`FRACPART(C+0.5)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `FRACPART(C)` · 1,565 日。组合账本 2183 单、2183 笔成交，未过资金持仓验收|
|18|IFC|`IFC(C>O,C,O)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `IFC(C>O,C,O)` · 1,565 日。组合账本 52 单、52 笔成交，未过资金持仓验收|
|19|IFN|`IFN(C>O,O,C)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `IFN(C>O,O,C)` · 1,565 日。组合账本 52 单、52 笔成交，未过资金持仓验收|
|20|INTPART|`INTPART(C+0.1)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `INTPART(C)` · 1,565 日。组合账本 52 单、52 笔成交，未过资金持仓验收|
|21|ISVALID|`ISVALID(C)`|年度|688348 · Python 逐日复算及成交核对|
|22|LN|`LN(C)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `LN(C)` · 1,565 日。组合账本 52 单、52 笔成交，未过资金持仓验收|
|23|LOG|`LOG(C)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `LOG(C)` · 1,565 日。组合账本 52 单、52 笔成交，未过资金持仓验收|
|24|MAX|`MAX(C,O)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `MAX(C,O)` · 1,565 日。组合账本 52 单、52 笔成交，未过资金持仓验收|
|25|MAX6|`MAX6(C,O,H,L,0,1)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `MAX6(C,O,H,L,0,0)` · 1,565 日。组合账本 55 单、55 笔成交，未过资金持仓验收|
|26|MIN|`MIN(C,O)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `MIN(C,O)` · 1,565 日。组合账本 36 单、36 笔成交，未过资金持仓验收|
|27|MIN6|`MIN6(C,O,H,L,H,H)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `MIN6(C,O,H,L,H,H)` · 1,565 日。组合账本 24 单、24 笔成交，未过资金持仓验收|
|28|POW|`POW(C,2)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `POW(C,2)` · 1,565 日。组合账本 52 单、52 笔成交，未过资金持仓验收|
|29|RANGE|`RANGE(C,L,H)`|年度|688348 · Python 逐日复算及成交核对|
|30|REVERSE|`REVERSE(C)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `REVERSE(C)` · 1,565 日。组合账本 0 单、0 笔成交，未过资金持仓验收|
|31|ROUND|`ROUND(C+0.2)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `ROUND(C)` · 1,565 日。组合账本 52 单、52 笔成交，未过资金持仓验收|
|32|ROUND2|`ROUND2(C+0.211,2)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `ROUND2(C,2)` · 1,565 日。组合账本 52 单、52 笔成交，未过资金持仓验收|
|33|SIN|`SIN(C-C)=0`|年度|688348 · Python 逐日复算及成交核对。多年信号 `SIN(C/H)` · 1,565 日。组合账本 2152 单、2150 笔成交，未过资金持仓验收|
|34|SQRT|`SQRT(C*C)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `SQRT(C*C)` · 1,565 日。组合账本 52 单、52 笔成交，未过资金持仓验收|
|35|STR2CON|`STR2CON('5')=C`|年度|688348 · Python 逐日复算及成交核对|
|36|STRCAT|`STRCMP(STRCAT('a','b'),'ab')`|年度|688348 · Python 逐日复算及成交核对|
|37|STRCAT6|`STRLEN(STRCAT6('a','b','c','d','e','f'))=6`|年度|688348 · Python 逐日复算及成交核对|
|38|STRCMP|`STRCMP('a','a')`|年度|688348 · Python 逐日复算及成交核对|
|39|STRLEN|`STRLEN('股')=2`|年度|688348 · Python 逐日复算及成交核对|
|40|STRSPACE|`STRLEN(STRSPACE('X'))=2`|年度|688348 · Python 逐日复算及成交核对|
|41|SUBSTR|`STRCMP(SUBSTR('abc',2,1),'b')`|年度|688348 · Python 逐日复算及成交核对|
|42|TAN|`TAN(C-C)=0`|年度|688348 · Python 逐日复算及成交核对。多年信号 `TAN(C/H)` · 1,565 日。组合账本 2152 单、2150 笔成交，未过资金持仓验收|
|43|TESTSKIP|`TESTSKIP(C<O);C>O`|年度|688348 · Python 逐日复算及成交核对|
|44|VAR2STR|`STRCMP(VAR2STR(C,0),'5')`|年度|688348 · Python 逐日复算及成交核对|
|45|VARCAT|`STRCMP(VARCAT('a','b'),'ab')`|年度|688348 · Python 逐日复算及成交核对|
|46|VARCAT6|`STRLEN(VARCAT6('a','b','c','d','e','f'))=6`|年度|688348 · Python 逐日复算及成交核对|
|47|ZTPRICE|`ZTPRICE(C,0.1)`|年度|688348 · Python 逐日复算及成交核对|
|48|AVG|`AVG(C,3)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `AVG(C,3)` · 1,563 日连续窗口|
|49|BARSSINCEN|`BARSSINCEN(C>3,3)`|年度|688348 · Python 逐日复算及成交核对|
|50|BOLL|`BOLL(C,3,2)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `BOLL(C,3,2)` · 1,563 日连续窗口|
|51|BOLL_DOWN|`BOLL_DOWN(C,3,2)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `BOLL_DOWN(C,3,2)` · 1,563 日连续窗口。组合账本 35 单、35 笔成交，未过资金持仓验收|
|52|BOLL_MID|`BOLL_MID(C,3,2)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `BOLL_MID(C,3,2)` · 1,563 日连续窗口|
|53|BOLL_UP|`BOLL_UP(C,3,2)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `BOLL_UP(C,3,2)` · 1,563 日连续窗口。组合账本 57 单、57 笔成交，未过资金持仓验收|
|54|CCI|`CCI(H,L,C,3)`|年度|688348 · Python 逐日复算及成交核对|
|55|COUNT|`COUNT(C>O,3)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `COUNT(C>O,3)` · 1,563 日连续窗口|
|56|CROSS|`CROSS(C,O)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `IFC(CROSS(C,O),1,0)` · 1,563 日连续窗口|
|57|CROSSDOWN|`CROSSDOWN(C,O)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `IFC(CROSSDOWN(C,O),1,0)` · 1,563 日连续窗口|
|58|DOWNNDAY|`DOWNNDAY(10-C,2)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `IFC(DOWNNDAY(C,2),1,0)` · 1,563 日连续窗口|
|59|EVERY|`EVERY(C>O,3)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `IFC(EVERY(C>O,3),1,0)` · 1,563 日连续窗口|
|60|EXIST|`EXIST(C>O,2)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `IFC(EXIST(C>O,2),1,0)` · 1,563 日连续窗口|
|61|FINDHIGH|`FINDHIGH(C,1,3,2)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `FINDHIGH(C,1,2,1)` · 1,563 日连续窗口|
|62|FINDHIGHBARS|`FINDHIGHBARS(C,1,3,2)`|年度|688348 · Python 逐日复算及成交核对|
|63|FINDLOW|`FINDLOW(C,1,3,1)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `FINDLOW(C,1,2,1)` · 1,563 日连续窗口|
|64|FINDLOWBARS|`FINDLOWBARS(C,1,3,1)`|年度|688348 · Python 逐日复算及成交核对|
|65|HHV|`HHV(C,3)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `HHV(C,3)` · 1,563 日连续窗口|
|66|HHVBARS|`HHVBARS(C,3)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `HHVBARS(C,3)` · 1,563 日连续窗口|
|67|HHVLLV|`HHVLLV(C,0,2,1)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `HHVLLV(C,0,2,1)` · 1,563 日连续窗口|
|68|HOD|`HOD(C,3)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `HOD(C,3)` · 1,563 日连续窗口|
|69|LLV|`LLV(C,3)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `LLV(C,3)` · 1,563 日连续窗口|
|70|LLVBARS|`LLVBARS(C,3)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `LLVBARS(C,3)` · 1,563 日连续窗口|
|71|LOD|`LOD(C,3)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `LOD(C,3)` · 1,563 日连续窗口|
|72|LONGCROSS|`LONGCROSS(C,O,2)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `IFC(LONGCROSS(C,O,2),1,0)` · 1,563 日连续窗口|
|73|MA|`MA(C,3)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `MA(C,3)` · 1,563 日连续窗口|
|74|MULAR|`MULAR(C,3)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `MULAR(C,3)` · 1,563 日连续窗口|
|75|NDAY|`NDAY(C,O,2)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `IFC(NDAY(C,O,2),1,0)` · 1,563 日连续窗口|
|76|REF|`REF(C,2)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `REF(C,2)` · 1,563 日连续窗口|
|77|REFDATE|`REFDATE(C,1240103)`|年度|688348 · Python 逐日复算及成交核对|
|78|REFV|`REFV(C,2)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `REFV(C,2)` · 1,563 日连续窗口|
|79|ROC|`ROC(C,2)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `ROC(C,2)` · 1,563 日连续窗口|
|80|STD|`STD(C,3)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `STD(C,3)` · 1,563 日连续窗口。组合账本 872 单、872 笔成交，未过资金持仓验收|
|81|SUM|`SUM(C,3)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `SUM(C,3)` · 1,563 日连续窗口|
|82|TFILT|`TFILT(C,1240101,0,1240105,0)=5`|年度|688348 · Python 逐日复算及成交核对|
|83|TR|`TR(H,L,C)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `TR(H,L,C)` · 1,563 日连续窗口|
|84|UPDOWN|`UPDOWN(C)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `UPDOWN(C)` · 1,563 日连续窗口|
|85|UPNDAY|`UPNDAY(C,2)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `IFC(UPNDAY(C,2),1,0)` · 1,563 日连续窗口|
|86|WMA|`WMA(C,3)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `WMA(C,3)` · 1,563 日连续窗口|
|87|WR|`WR(H,L,C,3)`|年度|688348 · Python 逐日复算及成交核对|
|88|AMA|`AMA(C,0.25)`|年度|688348 · Python 逐日复算及成交核对|
|89|ATR|`ATR(H,L,C,3)`|年度|688348 · Python 逐日复算及成交核对|
|90|BARSLAST|`BARSLAST(C>O)`|年度|688348 · Python 逐日复算及成交核对|
|91|BARSLASTCOUNT|`BARSLASTCOUNT(C>O)`|年度|688348 · Python 逐日复算及成交核对|
|92|BARSLASTS|`BARSLASTS(C>0,2)`|年度|688348 · Python 逐日复算及成交核对|
|93|BARSSINCE|`BARSSINCE(C>0)`|年度|688348 · Python 逐日复算及成交核对|
|94|DMA|`DMA(C,0.25)`|年度|688348 · Python 逐日复算及成交核对|
|95|EMA|`EMA(C,3)`|年度|688348 · Python 逐日复算及成交核对|
|96|EXISTR|`EXISTR(C>3,2,1)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `IFC(EXISTR(C>O,2,1),1,0)` · 1,563 日连续窗口|
|97|EXPMA|`EXPMA(C,3)`|年度|688348 · Python 逐日复算及成交核对|
|98|EXPMEMA|`EXPMEMA(C,3)`|年度|688348 · Python 逐日复算及成交核对|
|99|FILTER|`FILTER(C>0,2)`|年度|688348 · Python 逐日复算及成交核对|
|100|LAST|`LAST(C>2,2,1)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `IFC(LAST(C>O,2,1),1,0)` · 1,563 日连续窗口|
|101|LOWRANGE|`LOWRANGE(C)`|年度|688348 · Python 逐日复算及成交核对|
|102|MACD|`MACD(C,2,3,2)`|年度|688348 · Python 逐日复算及成交核对|
|103|MACD_DEA|`MACD_DEA(C,2,3,2)`|年度|688348 · Python 逐日复算及成交核对|
|104|MACD_DIF|`MACD_DIF(C,2,3,2)`|年度|688348 · Python 逐日复算及成交核对|
|105|MACD_HIST|`MACD_HIST(C,2,3,2)`|年度|688348 · Python 逐日复算及成交核对|
|106|MEMA|`MEMA(C,3)`|年度|688348 · Python 逐日复算及成交核对|
|107|RSI|`RSI(C,3)`|年度|688348 · Python 逐日复算及成交核对|
|108|SAR|`SAR(3,2,20)`|年度|688348 · Python 逐日复算及成交核对|
|109|SARTURN|`SARTURN(3,2,20)`|年度|688348 · Python 逐日复算及成交核对|
|110|SMA|`SMA(C,3,1)`|年度|688348 · Python 逐日复算及成交核对|
|111|SUMBARS|`SUMBARS(C,100)`|年度|688348 · Python 逐日复算及成交核对|
|112|SUMBARSX|`SUMBARSX(C,100)`|年度|688348 · Python 逐日复算及成交核对|
|113|TFILTER|`TFILTER(C>O,C<O,0)`|年度|688348 · Python 逐日复算及成交核对|
|114|TMA|`TMA(C,0.5,0.25)`|年度|688348 · Python 逐日复算及成交核对|
|115|TOPRANGE|`TOPRANGE(C)`|年度|688348 · Python 逐日复算及成交核对|
|116|TTFILTER|`TTFILTER(C>O,C<O,FALSE,FALSE,0)`|年度|688348 · Python 逐日复算及成交核对|
|117|VALUEWHEN|`VALUEWHEN(C>O,C)`|年度|688348 · Python 逐日复算及成交核对|
|118|ADVANCE|`ADVANCE()`|阻止|缺当时可见的 daily,tdx_daily。事后核对 10 日|
|119|ADVANCE_RATIO|`ADVANCE_RATIO()`|5 日|12 月 21–25 日 · 单股池。另事后核对 10 日|
|120|BLOCKSETNUM|`BLOCKSETNUM('GN.风沙治理')`|阻止|缺当时可见的 tdx_index,tdx_member。事后核对 10 日|
|121|CALCSTOCKINDEX|`CALCSTOCKINDEX('300750.SZ','BOLL',1)`|年度|300750 · SQL 20 日均值及成交核对|
|122|DECLINE|`DECLINE()`|阻止|缺当时可见的 daily,tdx_daily。事后核对 10 日|
|123|DYBLOCK|`STRLEN(DYBLOCK())`|阻止|缺当时可见的 tdx_index,tdx_member。事后核对 10 日|
|124|FGBKZSCODE|`STRLEN(FGBKZSCODE(1))`|阻止|缺当时可见的 tdx_index,tdx_member。事后核对 10 日|
|125|FGBLOCK|`STRLEN(FGBLOCK())`|阻止|缺当时可见的 tdx_index,tdx_member。事后核对 10 日|
|126|FGBLOCKNUM|`FGBLOCKNUM()`|阻止|缺当时可见的 tdx_index,tdx_member。事后核对 10 日|
|127|GNBKZSCODE|`STRLEN(GNBKZSCODE(1))`|阻止|缺当时可见的 tdx_index,tdx_member。事后核对 10 日|
|128|GNBLOCK|`STRLEN(GNBLOCK())`|阻止|缺当时可见的 tdx_index,tdx_member。事后核对 10 日|
|129|GNBLOCKNUM|`GNBLOCKNUM()`|阻止|缺当时可见的 tdx_index,tdx_member。事后核对 10 日|
|130|HORCALC|`HORCALC('GN.风沙治理',103,0,2)`|阻止|缺当时可见的 tdx_index,tdx_member。事后核对 10 日|
|131|HYBLOCK|`STRLEN(HYBLOCK())`|阻止|缺当时可见的 tdx_index,tdx_member。事后核对 1 日|
|132|HYZSCODE|`STRLEN(HYZSCODE())`|阻止|缺当时可见的 tdx_index,tdx_member。事后核对 1 日|
|133|INBLOCK|`INBLOCK('GN.风沙治理')`|阻止|缺当时可见的 tdx_index,tdx_member。事后核对 10 日|
|134|INDEXA|`INDEXA()`|阻止|缺 15:00 前金额及千元换算的发布证据。事后核对 10 日|
|135|INDEXADV|`INDEXADV()`|阻止|缺当时可见的 daily,index_weight。事后核对 1 日|
|136|INDEX_CLOSE|`INDEX_CLOSE('000300')`|阻止|缺 15:00 前同版收盘价的发布证据。事后核对 10 日|
|137|INDUSTRY_AVG|`INDUSTRY_AVG(C)`|5 日|12 月 21–25 日 · 单股池|
|138|INDUSTRY_RANK|`INDUSTRY_RANK(C)`|5 日|12 月 21–25 日 · 单股池|
|139|INSORT|`INSORT('GN.风沙治理','BOLL',1,0)`|阻止|缺当时可见的 tdx_index,tdx_member。事后核对 1 日|
|140|INSUM|`INSUM('GN.风沙治理','BOLL',1,0)`|阻止|缺当时可见的 tdx_index,tdx_member。事后核对 1 日|
|141|LEVEL1HYBLOCK|`STRLEN(LEVEL1HYBLOCK())`|5 日|12 月 21–25 日 · 单股池|
|142|LIMIT_UP_COUNT|`LIMIT_UP_COUNT()`|5 日|12 月 21–25 日 · 单股池，仅零值|
|143|MAINZSHQ|`MAINZSHQ(0,0)`|阻止|缺 15:00 前同版收盘价的发布证据。事后核对 10 日|
|144|MOREHYBLOCK|`STRLEN(MOREHYBLOCK())`|5 日|12 月 21–25 日 · 单股池|
|145|PERCENT_RANK|`PERCENT_RANK(C)=1`|年度|688348 · Python 逐日复算及成交核对。多年信号 `PERCENT_RANK(C)` · 1,565 日。组合账本 52 单、52 笔成交，未过资金持仓验收|
|146|RANK|`RANK(C)=1`|年度|688348 · Python 逐日复算及成交核对。多年信号 `RANK(C)` · 1,565 日。组合账本 877 单、818 笔成交，未过资金持仓验收|
|147|SECURITY|`SECURITY('300750.SZ',CLOSE)`|年度|300750 · 同版本收盘价及成交核对|
|148|TOTALHQINFO|`TOTALHQINFO(6)`|5 日|12 月 21–25 日 · 逐日核对全市场证券集合。另事后核对 10 日|
|149|UNIVERSE_AVG|`UNIVERSE_AVG(C)`|年度|688348 · Python 逐日复算及成交核对。多年信号 `UNIVERSE_AVG(C)` · 1,565 日。组合账本 16 单、9 笔成交，未过资金持仓验收|
|150|ZSBLOCK|`STRLEN(ZSBLOCK())`|阻止|缺当时可见的 index_weight。事后核对 1 日|
|151|ZSBLOCKNUM|`ZSBLOCKNUM()`|阻止|缺当时可见的 index_weight。事后核对 1 日|
|152|DIVFACTOR|`DIVFACTOR(2)`|5 日|12 月 21–25 日 · 单股池|
|153|DYNAINFO|`DYNAINFO(94)`|年度|688348 · Python 逐日复算及成交核对|
|154|FINANCE|`FINANCE(1)`|5 日|12 月 21–25 日 · 单股池|
|155|GETNAMEOFCODE|`STRLEN(GETNAMEOFCODE(1,'603360'))`|局部|603360 · 名称公告及生效日，1 日|
|156|HYSJL|`HYSJL()`|阻止|缺当时可见的 tdx_daily,tdx_index,tdx_member。事后核对 1 日|
|157|HYSYL|`HYSYL()`|阻止|缺当时可见的 tdx_daily,tdx_index,tdx_member。事后核对 1 日|
|158|MAINBUSINESS|`STRLEN(MAINBUSINESS())`|局部|300750 · 20 个分散交易日，旧上界仍拒绝|
|159|NAMEINCLUDE|`NAMEINCLUDE('百傲')`|局部|603360 · 名称公告及生效日，1 日|
|160|NAMELIKE|`NAMELIKE('ST')`|局部|603360 · 名称公告及生效日，1 日|
|161|SPLIT|`SPLIT(0,1)`|单日|002937 · 2024-01-02 公告、日历和次日结算复核，仍缺多年完整事件版本|
|162|SPLITBARS|`SPLITBARS(0,1)`|单日|002937 · 2024-01-02 公告、日历和次日结算复核，仍缺多年完整事件版本|
|163|STKNAME|`STRLEN(STKNAME())`|局部|603360 · 名称公告及生效日，1 日|
|164|TOKENWORD|`STRLEN(TOKENWORD())`|固定池年度|300750 · 隔离账户配置，存在选样偏差|
|165|ZDBLOCK|`STRLEN(ZDBLOCK())`|固定池年度|300750 · 隔离账户配置，存在选样偏差|
|166|ZDBLOCKNUM|`ZDBLOCKNUM()`|固定池年度|300750 · 隔离账户配置，存在选样偏差|
|167|ZHBLOCK|`STRLEN(ZHBLOCK())`|固定池年度|300750 · 隔离账户配置，存在选样偏差|
|168|ZHBLOCKNUM|`ZHBLOCKNUM()`|固定池年度|300750 · 隔离账户配置，存在选样偏差|
