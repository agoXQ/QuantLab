# 日线函数逐项审计 · PRD v1 附件

2026-12-26，源码 2663413。以 tdx_daily_v1 调用 WithDailyFieldsCapabilities 包装的 ListFunctions，再按名称读取 research.CapabilityFor。MCP 对 INDEX_CLOSE、SECURITY 单独补入并去重，两者已在清单。共 168 个唯一名称，20 个标真，148 个标否。此表为目录与依赖静态审计，未逐函数执行生产回测。

A 基础表达式、B 窗口均要求扩展或保留。C 历史状态、D 跨证券及样本、E 时点数据、F 私有历史均要求按条件开放。分组表示主要验证责任，嵌套取全部条件。当前阻点按默认分析路径列出，特殊快照可解除部分限制。入表不保证每种参数都合法。

|组|数量|当前标真|新增候选|
|---|---:|---:|---:|
|A|47|4|43|
|B|40|10|30|
|C|30|1|29|
|D|34|5|29|
|E|12|0|12|
|F|5|0|5|

## 明细

参数按目录顺序列名，具体类型与可选性沿用现有签名。状态检查优先于未验证拦截。窗口列为现有声明，不能据此推断实际预热已经充分。

|序号|函数与参数|标真|窗口|当前检查|组|开放验收重点|
|---:|---|---|---|---|---|---|
|1|ABS(x)|是|arguments|继续检查组合|A|继承所有输入依赖，核对空值、定义域、边界及舍入|
|2|ACOS(x)|否|unverified|依赖未验证|A|继承所有输入依赖，核对空值、定义域、边界及舍入|
|3|AMO()|否|unverified|依赖未验证|A|使用本证券当日字段，核对别名、单位与代码格式|
|4|ASIN(x)|否|unverified|依赖未验证|A|继承所有输入依赖，核对空值、定义域、边界及舍入|
|5|ATAN(x)|否|unverified|依赖未验证|A|继承所有输入依赖，核对空值、定义域、边界及舍入|
|6|BETWEEN(x, a, b)|否|unverified|依赖未验证|A|继承所有输入依赖，核对空值、定义域、边界及舍入|
|7|CEILING(x)|否|unverified|依赖未验证|A|继承所有输入依赖，核对空值、定义域、边界及舍入|
|8|CODE()|否|unverified|依赖未验证|A|使用本证券当日字段，核对别名、单位与代码格式|
|9|CODELIKE(text)|否|unverified|依赖未验证|A|使用本证券当日字段，核对别名、单位与代码格式|
|10|CON2STR(x, digits)|否|unverified|依赖未验证|A|允许合法文本中间值，验证编码、截取、转换及未知值|
|11|COS(x)|否|unverified|依赖未验证|A|继承所有输入依赖，核对空值、定义域、边界及舍入|
|12|DATE()|否|unverified|依赖未验证|A|使用本证券当日字段，核对别名、单位与代码格式|
|13|DTPRICE(price, rate)|否|unverified|依赖未验证|A|按传入基价和幅度核对价格精度，区别交易所公布价|
|14|EXP(x)|否|unverified|依赖未验证|A|继承所有输入依赖，核对空值、定义域、边界及舍入|
|15|FINDSTR(a, b)|否|unverified|依赖未验证|A|允许合法文本中间值，验证编码、截取、转换及未知值|
|16|FLOOR(x)|否|unverified|依赖未验证|A|继承所有输入依赖，核对空值、定义域、边界及舍入|
|17|FRACPART(x)|否|unverified|依赖未验证|A|继承所有输入依赖，核对空值、定义域、边界及舍入|
|18|IFC(condition, then, else)|否|unverified|依赖未验证|A|最后值仅到决策日，验证分支、跳过范围与证券隔离|
|19|IFN(condition, a, b)|否|unverified|依赖未验证|A|继承所有输入依赖，核对空值、定义域、边界及舍入|
|20|INTPART(x)|否|unverified|依赖未验证|A|继承所有输入依赖，核对空值、定义域、边界及舍入|
|21|ISVALID(x)|否|unverified|依赖未验证|A|继承所有输入依赖，核对空值、定义域、边界及舍入|
|22|LN(x)|否|unverified|依赖未验证|A|继承所有输入依赖，核对空值、定义域、边界及舍入|
|23|LOG(x)|否|unverified|依赖未验证|A|继承所有输入依赖，核对空值、定义域、边界及舍入|
|24|MAX(a, b)|是|arguments|继续检查组合|A|继承所有输入依赖，核对空值、定义域、边界及舍入|
|25|MAX6(a, b, c, d, e, f)|否|unverified|依赖未验证|A|继承所有输入依赖，核对空值、定义域、边界及舍入|
|26|MIN(a, b)|是|arguments|继续检查组合|A|继承所有输入依赖，核对空值、定义域、边界及舍入|
|27|MIN6(a, b, c, d, e, f)|否|unverified|依赖未验证|A|继承所有输入依赖，核对空值、定义域、边界及舍入|
|28|POW(x, y)|否|unverified|依赖未验证|A|继承所有输入依赖，核对空值、定义域、边界及舍入|
|29|RANGE(x, low, high)|否|unverified|依赖未验证|A|继承所有输入依赖，核对空值、定义域、边界及舍入|
|30|REVERSE(x)|否|unverified|依赖未验证|A|继承所有输入依赖，核对空值、定义域、边界及舍入|
|31|ROUND(x)|是|arguments|继续检查组合|A|继承所有输入依赖，核对空值、定义域、边界及舍入|
|32|ROUND2(x, digits)|否|unverified|依赖未验证|A|继承所有输入依赖，核对空值、定义域、边界及舍入|
|33|SIN(x)|否|unverified|依赖未验证|A|继承所有输入依赖，核对空值、定义域、边界及舍入|
|34|SQRT(x)|否|unverified|依赖未验证|A|继承所有输入依赖，核对空值、定义域、边界及舍入|
|35|STR2CON(text)|否|unverified|依赖未验证|A|允许合法文本中间值，验证编码、截取、转换及未知值|
|36|STRCAT(a, b)|否|unverified|依赖未验证|A|允许合法文本中间值，验证编码、截取、转换及未知值|
|37|STRCAT6(a, b, c, d, e, f)|否|unverified|依赖未验证|A|允许合法文本中间值，验证编码、截取、转换及未知值|
|38|STRCMP(a, b)|否|unverified|依赖未验证|A|允许合法文本中间值，验证编码、截取、转换及未知值|
|39|STRLEN(text)|否|unverified|依赖未验证|A|允许合法文本中间值，验证编码、截取、转换及未知值|
|40|STRSPACE(text)|否|unverified|依赖未验证|A|允许合法文本中间值，验证编码、截取、转换及未知值|
|41|SUBSTR(text, start, length)|否|unverified|依赖未验证|A|允许合法文本中间值，验证编码、截取、转换及未知值|
|42|TAN(x)|否|unverified|依赖未验证|A|继承所有输入依赖，核对空值、定义域、边界及舍入|
|43|TESTSKIP(condition)|否|unverified|依赖未验证|A|最后值仅到决策日，验证分支、跳过范围与证券隔离|
|44|VAR2STR(x, digits)|否|unverified|依赖未验证|A|允许合法文本中间值，验证编码、截取、转换及未知值|
|45|VARCAT(a, b)|否|unverified|依赖未验证|A|允许合法文本中间值，验证编码、截取、转换及未知值|
|46|VARCAT6(a, b, c, d, e, f)|否|unverified|依赖未验证|A|允许合法文本中间值，验证编码、截取、转换及未知值|
|47|ZTPRICE(price, rate)|否|unverified|依赖未验证|A|按传入基价和幅度核对价格精度，区别交易所公布价|
|48|AVG(series, n)|否|unverified|依赖未验证|B|按合法周期与嵌套输入预热，支持零周期的调用转全历史|
|49|BARSSINCEN(x, n)|否|unverified|依赖未验证|B|核对搜索范围、并列、起点与不足窗口|
|50|BOLL(series, n, k)|否|unverified|依赖未验证|B|按合法周期与嵌套输入预热，支持零周期的调用转全历史|
|51|BOLL_DOWN(series, n, k)|否|unverified|依赖未验证|B|按合法周期与嵌套输入预热，支持零周期的调用转全历史|
|52|BOLL_MID(series, n, k)|否|unverified|依赖未验证|B|按合法周期与嵌套输入预热，支持零周期的调用转全历史|
|53|BOLL_UP(series, n, k)|否|unverified|依赖未验证|B|按合法周期与嵌套输入预热，支持零周期的调用转全历史|
|54|CCI(high, low, close, period)|否|unverified|依赖未验证|B|按合法周期与嵌套输入预热，支持零周期的调用转全历史|
|55|COUNT(condition, n)|是|finite|继续检查组合|B|按合法周期与嵌套输入预热，支持零周期的调用转全历史|
|56|CROSS(a, b)|是|finite|继续检查组合|B|核对前值、偏移与连续区间，禁止向未来取值|
|57|CROSSDOWN(a, b)|否|unverified|依赖未验证|B|核对前值、偏移与连续区间，禁止向未来取值|
|58|DOWNNDAY(x, n)|否|unverified|依赖未验证|B|核对前值、偏移与连续区间，禁止向未来取值|
|59|EVERY(condition, n)|是|finite|继续检查组合|B|按合法周期与嵌套输入预热，支持零周期的调用转全历史|
|60|EXIST(condition, n)|是|finite|继续检查组合|B|按合法周期与嵌套输入预热，支持零周期的调用转全历史|
|61|FINDHIGH(x, n, m, t)|否|unverified|依赖未验证|B|核对搜索范围、并列、起点与不足窗口|
|62|FINDHIGHBARS(x, n, m, t)|否|unverified|依赖未验证|B|核对搜索范围、并列、起点与不足窗口|
|63|FINDLOW(x, n, m, t)|否|unverified|依赖未验证|B|核对搜索范围、并列、起点与不足窗口|
|64|FINDLOWBARS(x, n, m, t)|否|unverified|依赖未验证|B|核对搜索范围、并列、起点与不足窗口|
|65|HHV(series, n)|是|finite|继续检查组合|B|按合法周期与嵌套输入预热，支持零周期的调用转全历史|
|66|HHVBARS(series, n)|否|unverified|依赖未验证|B|按合法周期与嵌套输入预热，支持零周期的调用转全历史|
|67|HHVLLV(x, t, older, newer)|否|unverified|依赖未验证|B|核对搜索范围、并列、起点与不足窗口|
|68|HOD(x, n)|否|unverified|依赖未验证|B|核对搜索范围、并列、起点与不足窗口|
|69|LLV(series, n)|是|finite|继续检查组合|B|按合法周期与嵌套输入预热，支持零周期的调用转全历史|
|70|LLVBARS(series, n)|否|unverified|依赖未验证|B|按合法周期与嵌套输入预热，支持零周期的调用转全历史|
|71|LOD(x, n)|否|unverified|依赖未验证|B|核对搜索范围、并列、起点与不足窗口|
|72|LONGCROSS(a, b, n)|否|unverified|依赖未验证|B|核对前值、偏移与连续区间，禁止向未来取值|
|73|MA(series, period)|是|finite|继续检查组合|B|按合法周期与嵌套输入预热，支持零周期的调用转全历史|
|74|MULAR(x, n)|否|unverified|依赖未验证|B|核对搜索范围、并列、起点与不足窗口|
|75|NDAY(x, y, n)|否|unverified|依赖未验证|B|核对前值、偏移与连续区间，禁止向未来取值|
|76|REF(series, n)|是|finite|继续检查组合|B|核对前值、偏移与连续区间，禁止向未来取值|
|77|REFDATE(series, date)|否|unverified|依赖未验证|B|逐日限制可见日期，未来目标不得提前产值，核对非交易日|
|78|REFV(x, offset)|否|unverified|依赖未验证|B|核对前值、偏移与连续区间，禁止向未来取值|
|79|ROC(series, period)|否|unverified|依赖未验证|B|核对前值、偏移与连续区间，禁止向未来取值|
|80|STD(series, period)|是|finite|继续检查组合|B|按合法周期与嵌套输入预热，支持零周期的调用转全历史|
|81|SUM(series, n)|是|finite|继续检查组合|B|按合法周期与嵌套输入预热，支持零周期的调用转全历史|
|82|TFILT(x, start, start_time, end, end_time)|否|unverified|依赖未验证|B|逐日限制可见日期，未来目标不得提前产值，核对非交易日|
|83|TR(high, low, close)|否|unverified|依赖未验证|B|核对前值、偏移与连续区间，禁止向未来取值|
|84|UPDOWN(x)|否|unverified|依赖未验证|B|核对前值、偏移与连续区间，禁止向未来取值|
|85|UPNDAY(x, n)|否|unverified|依赖未验证|B|核对前值、偏移与连续区间，禁止向未来取值|
|86|WMA(series, period)|否|unverified|依赖未验证|B|按合法周期与嵌套输入预热，支持零周期的调用转全历史|
|87|WR(high, low, close, period)|否|unverified|依赖未验证|B|按合法周期与嵌套输入预热，支持零周期的调用转全历史|
|88|AMA(x, a)|否|state_history|状态历史|C|固定初始化及递推顺序，长短区间重叠日逐值比对|
|89|ATR(high, low, close, period)|否|unverified|依赖未验证|C|固定初始化及递推顺序，长短区间重叠日逐值比对|
|90|BARSLAST(condition)|否|unverified|依赖未验证|C|保留区间前事件、累计或连续状态，验证从未触发|
|91|BARSLASTCOUNT(x)|否|unverified|依赖未验证|C|保留区间前事件、累计或连续状态，验证从未触发|
|92|BARSLASTS(x, n)|否|unverified|依赖未验证|C|保留区间前事件、累计或连续状态，验证从未触发|
|93|BARSSINCE(x)|否|unverified|依赖未验证|C|保留区间前事件、累计或连续状态，验证从未触发|
|94|DMA(x, a)|否|state_history|状态历史|C|固定初始化及递推顺序，长短区间重叠日逐值比对|
|95|EMA(series, period)|否|state_history|状态历史|C|固定初始化及递推顺序，长短区间重叠日逐值比对|
|96|EXISTR(condition, older, newer)|否|state_history|状态历史|C|还原首日前状态或证明有界，验证跨起点触发与重置|
|97|EXPMA(x, n)|否|state_history|状态历史|C|固定初始化及递推顺序，长短区间重叠日逐值比对|
|98|EXPMEMA(x, n)|否|state_history|状态历史|C|固定初始化及递推顺序，长短区间重叠日逐值比对|
|99|FILTER(signal, n)|是|state_history|上市历史|C|还原首日前状态或证明有界，验证跨起点触发与重置|
|100|LAST(condition, older, newer)|否|state_history|状态历史|C|还原首日前状态或证明有界，验证跨起点触发与重置|
|101|LOWRANGE(x)|否|unverified|依赖未验证|C|保留区间前事件、累计或连续状态，验证从未触发|
|102|MACD(series, fast, slow, signal)|否|unverified|依赖未验证|C|固定初始化及递推顺序，长短区间重叠日逐值比对|
|103|MACD_DEA(series, fast, slow, signal)|否|unverified|依赖未验证|C|固定初始化及递推顺序，长短区间重叠日逐值比对|
|104|MACD_DIF(series, fast, slow, signal)|否|unverified|依赖未验证|C|固定初始化及递推顺序，长短区间重叠日逐值比对|
|105|MACD_HIST(series, fast, slow, signal)|否|unverified|依赖未验证|C|固定初始化及递推顺序，长短区间重叠日逐值比对|
|106|MEMA(x, n)|否|state_history|状态历史|C|固定初始化及递推顺序，长短区间重叠日逐值比对|
|107|RSI(series, period)|否|unverified|依赖未验证|C|固定初始化及递推顺序，长短区间重叠日逐值比对|
|108|SAR(n, step, limit)|否|state_history|状态历史|C|固定初始化及递推顺序，长短区间重叠日逐值比对|
|109|SARTURN(n, step, limit)|否|state_history|状态历史|C|固定初始化及递推顺序，长短区间重叠日逐值比对|
|110|SMA(series, period, weight)|否|unverified|依赖未验证|C|固定初始化及递推顺序，长短区间重叠日逐值比对|
|111|SUMBARS(x, target)|否|unverified|依赖未验证|C|保留区间前事件、累计或连续状态，验证从未触发|
|112|SUMBARSX(x, target)|否|unverified|依赖未验证|C|保留区间前事件、累计或连续状态，验证从未触发|
|113|TFILTER(buy, sell, mode)|否|state_history|状态历史|C|还原首日前状态或证明有界，验证跨起点触发与重置|
|114|TMA(x, a, b)|否|state_history|状态历史|C|固定初始化及递推顺序，长短区间重叠日逐值比对|
|115|TOPRANGE(x)|否|unverified|依赖未验证|C|保留区间前事件、累计或连续状态，验证从未触发|
|116|TTFILTER(buy_open, sell_close, sell_open, buy_close, mode)|否|state_history|状态历史|C|还原首日前状态或证明有界，验证跨起点触发与重置|
|117|VALUEWHEN(condition, x)|否|state_history|状态历史|C|还原首日前状态或证明有界，验证跨起点触发与重置|
|118|ADVANCE()|否|unverified|依赖未验证|D|按当日统计范围、日历和涨跌基准复核家数或金额|
|119|ADVANCE_RATIO()|否|unverified|依赖未验证|D|冻结当日有效样本及必要行业、涨停依据，核对并列和空集|
|120|BLOCKSETNUM(block)|否|unverified|依赖未验证|D|核对历史归属、成分完整性与变更日，账户分支另按 F|
|121|CALCSTOCKINDEX(code, indicator, output)|否|unverified|依赖未验证|D|固定被引指标版本和输出编号，递归检查依赖及样本，拒绝循环|
|122|DECLINE()|否|unverified|依赖未验证|D|按当日统计范围、日历和涨跌基准复核家数或金额|
|123|DYBLOCK()|否|unverified|依赖未验证|D|核对历史归属、成分完整性与变更日，账户分支另按 F|
|124|FGBKZSCODE(ordinal)|否|unverified|依赖未验证|D|核对历史归属、成分完整性与变更日，账户分支另按 F|
|125|FGBLOCK()|否|unverified|依赖未验证|D|核对历史归属、成分完整性与变更日，账户分支另按 F|
|126|FGBLOCKNUM()|否|unverified|依赖未验证|D|核对历史归属、成分完整性与变更日，账户分支另按 F|
|127|GNBKZSCODE(ordinal)|否|unverified|依赖未验证|D|核对历史归属、成分完整性与变更日，账户分支另按 F|
|128|GNBLOCK()|否|unverified|依赖未验证|D|核对历史归属、成分完整性与变更日，账户分支另按 F|
|129|GNBLOCKNUM()|否|unverified|依赖未验证|D|核对历史归属、成分完整性与变更日，账户分支另按 F|
|130|HORCALC(block, field, mode, weight)|否|unverified|依赖未验证|D|核对历史归属、成分完整性与变更日，账户分支另按 F|
|131|HYBLOCK()|否|unverified|依赖未验证|D|核对历史归属、成分完整性与变更日，账户分支另按 F|
|132|HYZSCODE()|否|unverified|依赖未验证|D|核对历史归属、成分完整性与变更日，账户分支另按 F|
|133|INBLOCK(block)|否|unverified|依赖未验证|D|核对历史归属、成分完整性与变更日，账户分支另按 F|
|134|INDEXA()|否|unverified|依赖未验证|D|固定引用对象、共同交易日及可见行情，缺日不前取|
|135|INDEXADV()|否|unverified|依赖未验证|D|按当日统计范围、日历和涨跌基准复核家数或金额|
|136|INDEX_CLOSE(code)|是|common_sessions|引用快照|D|固定引用对象、共同交易日及可见行情，缺日不前取|
|137|INDUSTRY_AVG(x)|否|unverified|依赖未验证|D|冻结当日有效样本及必要行业、涨停依据，核对并列和空集|
|138|INDUSTRY_RANK(x)|否|unverified|依赖未验证|D|冻结当日有效样本及必要行业、涨停依据，核对并列和空集|
|139|INSORT(block, indicator, output, direction)|否|unverified|依赖未验证|D|固定被引指标版本和输出编号，递归检查依赖及样本，拒绝循环|
|140|INSUM(block, indicator, output, mode)|否|unverified|依赖未验证|D|固定被引指标版本和输出编号，递归检查依赖及样本，拒绝循环|
|141|LEVEL1HYBLOCK()|否|unverified|依赖未验证|D|核对历史归属、成分完整性与变更日，账户分支另按 F|
|142|LIMIT_UP_COUNT()|否|unverified|依赖未验证|D|冻结当日有效样本及必要行业、涨停依据，核对并列和空集|
|143|MAINZSHQ(market, field)|否|unverified|依赖未验证|D|固定引用对象、共同交易日及可见行情，缺日不前取|
|144|MOREHYBLOCK()|否|unverified|依赖未验证|D|核对历史归属、成分完整性与变更日，账户分支另按 F|
|145|PERCENT_RANK(x)|是|as_of_universe|继续检查组合|D|冻结当日有效样本及必要行业、涨停依据，核对并列和空集|
|146|RANK(x)|是|as_of_universe|继续检查组合|D|冻结当日有效样本及必要行业、涨停依据，核对并列和空集|
|147|SECURITY(code, field)|是|common_sessions|引用快照|D|固定引用对象、共同交易日及可见行情，缺日不前取|
|148|TOTALHQINFO(ordinal)|否|unverified|依赖未验证|D|按当日统计范围、日历和涨跌基准复核家数或金额|
|149|UNIVERSE_AVG(x)|是|as_of_universe|继续检查组合|D|冻结当日有效样本及必要行业、涨停依据，核对并列和空集|
|150|ZSBLOCK()|否|unverified|依赖未验证|D|核对历史归属、成分完整性与变更日，账户分支另按 F|
|151|ZSBLOCKNUM()|否|unverified|依赖未验证|D|核对历史归属、成分完整性与变更日，账户分支另按 F|
|152|DIVFACTOR(type)|否|unverified|依赖未验证|E|复权锚点不得越过决策日，核对除权生效及停牌|
|153|DYNAINFO(code)|否|unverified|依赖未验证|E|逐参数验证 26/27 原始限价与 93/94 日线成交额，拒绝盘中含义|
|154|FINANCE(code)|否|unverified|依赖未验证|E|按字段生效或披露时间取值，区分修订前后|
|155|GETNAMEOFCODE(market, code)|否|unverified|依赖未验证|E|按当日证券身份和更名记录，歧义不猜测|
|156|HYSJL()|否|unverified|依赖未验证|E|按字段生效或披露时间取值，区分修订前后|
|157|HYSYL()|否|unverified|依赖未验证|E|按字段生效或披露时间取值，区分修订前后|
|158|MAINBUSINESS()|否|unverified|依赖未验证|E|按字段生效或披露时间取值，区分修订前后|
|159|NAMEINCLUDE(text)|否|unverified|依赖未验证|E|按当日证券身份和更名记录，歧义不猜测|
|160|NAMELIKE(text)|否|unverified|依赖未验证|E|按当日证券身份和更名记录，歧义不猜测|
|161|SPLIT(offset, type)|否|unverified|依赖未验证|E|复权锚点不得越过决策日，核对除权生效及停牌|
|162|SPLITBARS(offset, type)|否|unverified|依赖未验证|E|复权锚点不得越过决策日，核对除权生效及停牌|
|163|STKNAME()|否|unverified|依赖未验证|E|按当日证券身份和更名记录，歧义不猜测|
|164|TOKENWORD()|否|unverified|依赖未验证|F|仅限获授权且能证明当时可见的账户历史，禁止当前值倒填|
|165|ZDBLOCK()|否|unverified|依赖未验证|F|仅限获授权且能证明当时可见的账户历史，禁止当前值倒填|
|166|ZDBLOCKNUM()|否|unverified|依赖未验证|F|仅限获授权且能证明当时可见的账户历史，禁止当前值倒填|
|167|ZHBLOCK()|否|unverified|依赖未验证|F|仅限获授权且能证明当时可见的账户历史，禁止当前值倒填|
|168|ZHBLOCKNUM()|否|unverified|依赖未验证|F|仅限获授权且能证明当时可见的账户历史，禁止当前值倒填|
