package research

import (
	"github.com/agoXQ/QuantLab/app/formula/domain/ast"
	"strings"
)

// Public coverage and private, authorized histories have separate contracts.
func privateBlock(n string) bool {
	switch n {
	case "INBLOCK", "BLOCKSETNUM", "HORCALC", "INSUM", "INSORT":
		return true
	}
	return false
}
func partial(n string) bool { return privateBlock(n) || n == "FINANCE" || n == "TOTALHQINFO" }
func admissionHint(n string) string {
	if privateBlock(n) {
		return "仅 MY. 按授权历史核验，公开板块成员及历史覆盖待核验"
	}
	switch n {
	case "FINANCE":
		return "FINANCE(1) 缺少可验证的生效总股本，7、40、46 仍需逐日核验"
	case "TOTALHQINFO":
		return "TOTALHQINFO(6) 成交额口径待验收，1 至 5 独立核验"
	case "ADVANCE", "DECLINE", "INDEXADV", "ADVANCE_RATIO", "LIMIT_UP_COUNT":
		return "市场统计分母及口径待核验"
	case "GNBKZSCODE", "GNBLOCK", "GNBLOCKNUM":
		return "东财全概念成分和顺序待核验"
	case "HYBLOCK", "HYZSCODE", "DYBLOCK":
		return "东财行业或地域归属待核验"
	case "LEVEL1HYBLOCK", "MOREHYBLOCK", "INDUSTRY_AVG", "INDUSTRY_RANK", "HYSJL", "HYSYL":
		return "申万历史归属及同口径数据待核验"
	case "FGBKZSCODE", "FGBLOCK", "FGBLOCKNUM", "ZSBLOCK", "ZSBLOCKNUM":
		return "风格或指数完整调样记录缺失"
	case "MAINZSHQ":
		return "指定指数收盘仅有局部窗口诊断，尚未验收"
	case "INDEXA":
		return "指数金额单位和市场映射待核验"
	case "DIVFACTOR", "SPLIT", "SPLITBARS":
		return "权益分派及复权证据待核验"
	case "GETNAMEOFCODE", "NAMEINCLUDE", "NAMELIKE", "STKNAME":
		return "历史名称和身份区间待验收"
	case "MAINBUSINESS":
		return "主营业务原版及披露日期待核验"
	}
	return ""
}
func deferred(n string, args []ast.Node) string {
	hint := admissionHint(n)
	if hint == "" {
		return ""
	}
	if privateBlock(n) && len(args) > 0 {
		if label, ok := args[0].(*ast.StringLiteral); ok && strings.HasPrefix(label.Value, "MY.") {
			return ""
		}
	}
	if len(args) == 1 {
		if x, ok := args[0].(*ast.NumberLiteral); ok {
			if n == "FINANCE" && (x.Value == 7 || x.Value == 40 || x.Value == 46) {
				return ""
			}
			if n == "TOTALHQINFO" && x.Value >= 1 && x.Value <= 5 && float64(int(x.Value)) == x.Value {
				return ""
			}
		}
	}
	return hint + "。核验并发布后请重新预检"
}
