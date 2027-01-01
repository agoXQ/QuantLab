# 3.8 逐函数核验 · 2026-12-28

口径、样本日期及未覆盖范围见[第三轮核验](3.8-production-audit.md)。年度使用单股，五日使用单股池，全市场总额另核对全部样本。有成交表示已核对首笔成交日与开盘价。研究区间遇缺口重新建仓。

|序号|函数|表达式|核对范围|结果或限制|
|---:|---|---|---|---|
|1|ABS|`ABS(-C)`|年度 242/242|有成交|
|2|ACOS|`ACOS(C/H)`|年度 242/242|有成交|
|3|AMO|`AMO()`|年度 242/242|有成交|
|4|ASIN|`ASIN(C/H)`|年度 242/242|有成交|
|5|ATAN|`ATAN(C)`|年度 242/242|有成交|
|6|BETWEEN|`BETWEEN(C,L,H)`|年度 242/242|有成交|
|7|CEILING|`CEILING(C+0.1)`|年度 242/242|有成交|
|8|CODE|`STRCMP(CODE(),'688348')`|年度 242/242|有成交|
|9|CODELIKE|`CODELIKE('000')`|年度 242/242|无成交|
|10|CON2STR|`STRCMP(CON2STR(C,0),'5')`|年度 242/242|无成交|
|11|COS|`COS(C-C)=1`|年度 242/242|有成交|
|12|DATE|`DATE()`|年度 242/242|有成交|
|13|DTPRICE|`DTPRICE(C,0.1)`|年度 242/242|有成交|
|14|EXP|`EXP(C-C)=1`|年度 242/242|有成交|
|15|FINDSTR|`FINDSTR('abc','b')`|年度 242/242|有成交|
|16|FLOOR|`FLOOR(C+0.3)`|年度 242/242|有成交|
|17|FRACPART|`FRACPART(C+0.5)`|年度 242/242|有成交|
|18|IFC|`IFC(C>O,C,O)`|年度 242/242|有成交|
|19|IFN|`IFN(C>O,O,C)`|年度 242/242|有成交|
|20|INTPART|`INTPART(C+0.1)`|年度 242/242|有成交|
|21|ISVALID|`ISVALID(C)`|年度 242/242|有成交|
|22|LN|`LN(C)`|年度 242/242|有成交|
|23|LOG|`LOG(C)`|年度 242/242|有成交|
|24|MAX|`MAX(C,O)`|年度 242/242|有成交|
|25|MAX6|`MAX6(C,O,H,L,0,1)`|年度 242/242|有成交|
|26|MIN|`MIN(C,O)`|年度 242/242|有成交|
|27|MIN6|`MIN6(C,O,H,L,H,H)`|年度 242/242|有成交|
|28|POW|`POW(C,2)`|年度 242/242|有成交|
|29|RANGE|`RANGE(C,L,H)`|年度 242/242|有成交|
|30|REVERSE|`REVERSE(C)`|年度 242/242|无成交|
|31|ROUND|`ROUND(C+0.2)`|年度 242/242|有成交|
|32|ROUND2|`ROUND2(C+0.211,2)`|年度 242/242|有成交|
|33|SIN|`SIN(C-C)=0`|年度 242/242|有成交|
|34|SQRT|`SQRT(C*C)`|年度 242/242|有成交|
|35|STR2CON|`STR2CON('5')=C`|年度 242/242|无成交|
|36|STRCAT|`STRCMP(STRCAT('a','b'),'ab')`|年度 242/242|有成交|
|37|STRCAT6|`STRLEN(STRCAT6('a','b','c','d','e','f'))=6`|年度 242/242|有成交|
|38|STRCMP|`STRCMP('a','a')`|年度 242/242|有成交|
|39|STRLEN|`STRLEN('股')=2`|年度 242/242|有成交|
|40|STRSPACE|`STRLEN(STRSPACE('X'))=2`|年度 242/242|有成交|
|41|SUBSTR|`STRCMP(SUBSTR('abc',2,1),'b')`|年度 242/242|有成交|
|42|TAN|`TAN(C-C)=0`|年度 242/242|有成交|
|43|TESTSKIP|`TESTSKIP(C<O);C>O`|年度 242/242|有成交|
|44|VAR2STR|`STRCMP(VAR2STR(C,0),'5')`|年度 242/242|无成交|
|45|VARCAT|`STRCMP(VARCAT('a','b'),'ab')`|年度 242/242|有成交|
|46|VARCAT6|`STRLEN(VARCAT6('a','b','c','d','e','f'))=6`|年度 242/242|有成交|
|47|ZTPRICE|`ZTPRICE(C,0.1)`|年度 242/242|有成交|
|48|AVG|`AVG(C,3)`|年度 242/242|有成交|
|49|BARSSINCEN|`BARSSINCEN(C>3,3)`|年度 242/242|有成交|
|50|BOLL|`BOLL(C,3,2)`|年度 242/242|有成交|
|51|BOLL_DOWN|`BOLL_DOWN(C,3,2)`|年度 242/242|有成交|
|52|BOLL_MID|`BOLL_MID(C,3,2)`|年度 242/242|有成交|
|53|BOLL_UP|`BOLL_UP(C,3,2)`|年度 242/242|有成交|
|54|CCI|`CCI(H,L,C,3)`|年度 242/242|有成交|
|55|COUNT|`COUNT(C>O,3)`|年度 242/242|有成交|
|56|CROSS|`CROSS(C,O)`|年度 242/242|有成交|
|57|CROSSDOWN|`CROSSDOWN(C,O)`|年度 242/242|有成交|
|58|DOWNNDAY|`DOWNNDAY(10-C,2)`|年度 242/242|有成交|
|59|EVERY|`EVERY(C>O,3)`|年度 242/242|有成交|
|60|EXIST|`EXIST(C>O,2)`|年度 242/242|有成交|
|61|FINDHIGH|`FINDHIGH(C,1,3,2)`|年度 242/242|有成交|
|62|FINDHIGHBARS|`FINDHIGHBARS(C,1,3,2)`|年度 242/242|有成交|
|63|FINDLOW|`FINDLOW(C,1,3,1)`|年度 242/242|有成交|
|64|FINDLOWBARS|`FINDLOWBARS(C,1,3,1)`|年度 242/242|有成交|
|65|HHV|`HHV(C,3)`|年度 242/242|有成交|
|66|HHVBARS|`HHVBARS(C,3)`|年度 242/242|有成交|
|67|HHVLLV|`HHVLLV(C,0,2,1)`|年度 242/242|有成交|
|68|HOD|`HOD(C,3)`|年度 242/242|有成交|
|69|LLV|`LLV(C,3)`|年度 242/242|有成交|
|70|LLVBARS|`LLVBARS(C,3)`|年度 242/242|有成交|
|71|LOD|`LOD(C,3)`|年度 242/242|有成交|
|72|LONGCROSS|`LONGCROSS(C,O,2)`|年度 242/242|有成交|
|73|MA|`MA(C,3)`|年度 242/242|有成交|
|74|MULAR|`MULAR(C,3)`|年度 242/242|有成交|
|75|NDAY|`NDAY(C,O,2)`|年度 242/242|有成交|
|76|REF|`REF(C,2)`|年度 242/242|有成交|
|77|REFDATE|`REFDATE(C,1240103)`|年度 242/242|有成交|
|78|REFV|`REFV(C,2)`|年度 242/242|有成交|
|79|ROC|`ROC(C,2)`|年度 242/242|有成交|
|80|STD|`STD(C,3)`|年度 242/242|有成交|
|81|SUM|`SUM(C,3)`|年度 242/242|有成交|
|82|TFILT|`TFILT(C,1240101,0,1240105,0)=5`|年度 242/242|无成交|
|83|TR|`TR(H,L,C)`|年度 242/242|有成交|
|84|UPDOWN|`UPDOWN(C)`|年度 242/242|有成交|
|85|UPNDAY|`UPNDAY(C,2)`|年度 242/242|有成交|
|86|WMA|`WMA(C,3)`|年度 242/242|有成交|
|87|WR|`WR(H,L,C,3)`|年度 242/242|有成交|
|88|AMA|`AMA(C,0.25)`|年度 242/242|有成交|
|89|ATR|`ATR(H,L,C,3)`|年度 242/242|有成交|
|90|BARSLAST|`BARSLAST(C>O)`|年度 242/242|有成交|
|91|BARSLASTCOUNT|`BARSLASTCOUNT(C>O)`|年度 242/242|有成交|
|92|BARSLASTS|`BARSLASTS(C>0,2)`|年度 242/242|有成交|
|93|BARSSINCE|`BARSSINCE(C>0)`|年度 242/242|有成交|
|94|DMA|`DMA(C,0.25)`|年度 242/242|有成交|
|95|EMA|`EMA(C,3)`|年度 242/242|有成交|
|96|EXISTR|`EXISTR(C>3,2,1)`|年度 242/242|有成交|
|97|EXPMA|`EXPMA(C,3)`|年度 242/242|有成交|
|98|EXPMEMA|`EXPMEMA(C,3)`|年度 242/242|有成交|
|99|FILTER|`FILTER(C>0,2)`|年度 242/242|有成交|
|100|LAST|`LAST(C>2,2,1)`|年度 242/242|有成交|
|101|LOWRANGE|`LOWRANGE(C)`|年度 242/242|有成交|
|102|MACD|`MACD(C,2,3,2)`|年度 242/242|有成交|
|103|MACD_DEA|`MACD_DEA(C,2,3,2)`|年度 242/242|有成交|
|104|MACD_DIF|`MACD_DIF(C,2,3,2)`|年度 242/242|有成交|
|105|MACD_HIST|`MACD_HIST(C,2,3,2)`|年度 242/242|有成交|
|106|MEMA|`MEMA(C,3)`|年度 242/242|有成交|
|107|RSI|`RSI(C,3)`|年度 242/242|有成交|
|108|SAR|`SAR(3,2,20)`|年度 242/242|有成交|
|109|SARTURN|`SARTURN(3,2,20)`|年度 242/242|有成交|
|110|SMA|`SMA(C,3,1)`|年度 242/242|有成交|
|111|SUMBARS|`SUMBARS(C,100)`|年度 242/242|有成交|
|112|SUMBARSX|`SUMBARSX(C,100)`|年度 242/242|有成交|
|113|TFILTER|`TFILTER(C>O,C<O,0)`|年度 242/242|有成交|
|114|TMA|`TMA(C,0.5,0.25)`|年度 242/242|有成交|
|115|TOPRANGE|`TOPRANGE(C)`|年度 242/242|有成交|
|116|TTFILTER|`TTFILTER(C>O,C<O,FALSE,FALSE,0)`|年度 242/242|有成交|
|117|VALUEWHEN|`VALUEWHEN(C>O,C)`|年度 242/242|有成交|
|118|ADVANCE|`ADVANCE()`|事后核算|10 日，缺当时可见的 daily,tdx_daily|
|119|ADVANCE_RATIO|`ADVANCE_RATIO()`|连续 5 日|单股池|
|120|BLOCKSETNUM|`BLOCKSETNUM('GN.风沙治理')`|事后核算|10 日，缺当时可见的 tdx_index,tdx_member|
|121|CALCSTOCKINDEX|`CALCSTOCKINDEX('300750.SZ','BOLL',1)`|连续 5 日|单股池|
|122|DECLINE|`DECLINE()`|事后核算|10 日，缺当时可见的 daily,tdx_daily|
|123|DYBLOCK|`STRLEN(DYBLOCK())`|事后核算|10 日，缺当时可见的 tdx_index,tdx_member|
|124|FGBKZSCODE|`STRLEN(FGBKZSCODE(1))`|事后核算|10 日，缺当时可见的 tdx_index,tdx_member|
|125|FGBLOCK|`STRLEN(FGBLOCK())`|事后核算|10 日，缺当时可见的 tdx_index,tdx_member|
|126|FGBLOCKNUM|`FGBLOCKNUM()`|事后核算|10 日，缺当时可见的 tdx_index,tdx_member|
|127|GNBKZSCODE|`STRLEN(GNBKZSCODE(1))`|事后核算|10 日，缺当时可见的 tdx_index,tdx_member|
|128|GNBLOCK|`STRLEN(GNBLOCK())`|事后核算|10 日，缺当时可见的 tdx_index,tdx_member|
|129|GNBLOCKNUM|`GNBLOCKNUM()`|事后核算|10 日，缺当时可见的 tdx_index,tdx_member|
|130|HORCALC|`HORCALC('GN.风沙治理',103,0,2)`|事后核算|10 日，缺当时可见的 tdx_index,tdx_member|
|131|HYBLOCK|`STRLEN(HYBLOCK())`|事后核算|1 日，缺当时可见的 tdx_index,tdx_member|
|132|HYZSCODE|`STRLEN(HYZSCODE())`|事后核算|1 日，缺当时可见的 tdx_index,tdx_member|
|133|INBLOCK|`INBLOCK('GN.风沙治理')`|事后核算|10 日，缺当时可见的 tdx_index,tdx_member|
|134|INDEXA|`INDEXA()`|双源研究|141/370 日，缺口拒绝|
|135|INDEXADV|`INDEXADV()`|事后核算|1 日，缺当时可见的 daily,index_weight|
|136|INDEX_CLOSE|`INDEX_CLOSE('000300')`|双源研究|1770/1773 日，缺口拒绝|
|137|INDUSTRY_AVG|`INDUSTRY_AVG(C)`|连续 5 日|单股池|
|138|INDUSTRY_RANK|`INDUSTRY_RANK(C)`|连续 5 日|单股池|
|139|INSORT|`INSORT('GN.风沙治理','BOLL',1,0)`|事后核算|1 日，缺当时可见的 tdx_index,tdx_member|
|140|INSUM|`INSUM('GN.风沙治理','BOLL',1,0)`|事后核算|1 日，缺当时可见的 tdx_index,tdx_member|
|141|LEVEL1HYBLOCK|`STRLEN(LEVEL1HYBLOCK())`|连续 5 日|单股池|
|142|LIMIT_UP_COUNT|`LIMIT_UP_COUNT()`|连续 5 日|单股池，仅零值|
|143|MAINZSHQ|`MAINZSHQ(0,0)`|双源研究|367/370 日，缺口拒绝|
|144|MOREHYBLOCK|`STRLEN(MOREHYBLOCK())`|连续 5 日|单股池|
|145|PERCENT_RANK|`PERCENT_RANK(C)=1`|年度 242/242|有成交|
|146|RANK|`RANK(C)=1`|年度 242/242|有成交|
|147|SECURITY|`SECURITY('300750.SZ',CLOSE)`|连续 5 日|单股池|
|148|TOTALHQINFO|`TOTALHQINFO(6)`|连续 5 日|逐日核对全市场证券集合|
|149|UNIVERSE_AVG|`UNIVERSE_AVG(C)`|年度 242/242|有成交|
|150|ZSBLOCK|`STRLEN(ZSBLOCK())`|事后核算|1 日，缺当时可见的 index_weight|
|151|ZSBLOCKNUM|`ZSBLOCKNUM()`|事后核算|1 日，缺当时可见的 index_weight|
|152|DIVFACTOR|`DIVFACTOR(2)`|连续 5 日|单股池|
|153|DYNAINFO|`DYNAINFO(94)`|年度 242/242|有成交|
|154|FINANCE|`FINANCE(1)`|连续 5 日|单股池|
|155|GETNAMEOFCODE|`STRLEN(GETNAMEOFCODE(1,'603360'))`|公司资料|直接 1 日|
|156|HYSJL|`HYSJL()`|事后核算|1 日，缺当时可见的 tdx_daily,tdx_index,tdx_member|
|157|HYSYL|`HYSYL()`|事后核算|1 日，缺当时可见的 tdx_daily,tdx_index,tdx_member|
|158|MAINBUSINESS|`STRLEN(MAINBUSINESS())`|公司资料|仅披露研究 1 日|
|159|NAMEINCLUDE|`NAMEINCLUDE('百傲')`|公司资料|直接 1 日|
|160|NAMELIKE|`NAMELIKE('ST')`|公司资料|直接 1 日|
|161|SPLIT|`SPLIT(0,1)`|公司资料|仅披露研究 1 日|
|162|SPLITBARS|`SPLITBARS(0,1)`|公司资料|仅披露研究 1 日|
|163|STKNAME|`STRLEN(STKNAME())`|公司资料|直接 1 日|
|164|TOKENWORD|`STRLEN(TOKENWORD())`|测试账户|创建日复放，缺历史快照|
|165|ZDBLOCK|`STRLEN(ZDBLOCK())`|测试账户|创建日复放，缺历史快照|
|166|ZDBLOCKNUM|`ZDBLOCKNUM()`|测试账户|创建日复放，缺历史快照|
|167|ZHBLOCK|`STRLEN(ZHBLOCK())`|测试账户|创建日复放，缺历史快照|
|168|ZHBLOCKNUM|`ZHBLOCKNUM()`|测试账户|创建日复放，缺历史快照|
