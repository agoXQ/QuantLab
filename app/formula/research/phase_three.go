package research

import "os"

var phaseThreeEnabled = phaseTwoEnabled && os.Getenv("QL_FORMULA_PHASE_THREE") != "off"

func extendedCall(name string) bool {
	switch name {
	case "GETNAMEOFCODE", "STKNAME", "NAMEINCLUDE", "NAMELIKE", "SPLIT", "SPLITBARS", "MAINBUSINESS",
		"TOKENWORD", "ZDBLOCK", "ZHBLOCK", "ZDBLOCKNUM", "ZHBLOCKNUM",
		"DYBLOCK", "HYBLOCK", "HYZSCODE", "GNBLOCK", "FGBLOCK", "ZSBLOCK", "GNBKZSCODE", "FGBKZSCODE", "FGBLOCKNUM", "GNBLOCKNUM", "ZSBLOCKNUM", "HYSYL", "HYSJL",
		"MAINZSHQ", "INDEXA", "INDEXADV", "ADVANCE", "DECLINE", "INBLOCK", "BLOCKSETNUM", "HORCALC", "INSUM", "INSORT":
		return true
	}
	return false
}
