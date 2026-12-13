package function

const (
	TypeString       = "String"
	TypeStringSeries = "StringSeries"
)

func TDXDailyStrings() []FunctionDefinition {
	type entry struct {
		name, description, result string
		args                      []ArgDef
	}
	arg := func(name, typ string) ArgDef { return ArgDef{Name: name, ArgType: typ, Required: true} }
	num := arg("x", "Numeric")
	s := arg("text", TypeString)
	pair := []ArgDef{arg("a", TypeString), arg("b", TypeString)}
	six := []ArgDef{pair[0], pair[1], arg("c", TypeString), arg("d", TypeString), arg("e", TypeString), arg("f", TypeString)}
	entries := []entry{
		{"CON2STR", "取 X 最后一个数值，按指定小数位转成字符串。", TypeString, []ArgDef{num, arg("digits", "Numeric")}},
		{"VAR2STR", "将 X 的各期数值按指定小数位转成字符串序列。", TypeStringSeries, []ArgDef{num, arg("digits", "Numeric")}},
		{"STR2CON", "把数字字符串转为数值。无法转换时返回未知并标明证券。", TypeSeries, []ArgDef{s}},
		{"STRLEN", "返回最后一个字符串的 GBK 字节长度。", TypeNumber, []ArgDef{s}},
		{"STRCAT", "拼接两个参数各自最后一个字符串。", TypeString, pair},
		{"STRCAT6", "拼接六个参数各自最后一个字符串。", TypeString, six},
		{"STRSPACE", "在字符串末尾追加一个半角空格。", TypeString, []ArgDef{s}},
		{"SUBSTR", "按从 1 开始的 GBK 字节位置截取字符串。", TypeString, []ArgDef{s, arg("start", "Numeric"), arg("length", "Numeric")}},
		{"VARCAT", "逐期拼接两个字符串，标量广播至各期。", TypeStringSeries, pair},
		{"VARCAT6", "逐期拼接六个字符串，标量广播至各期。", TypeStringSeries, six},
		{"STRCMP", "字符串相同时返回 1，否则返回 0。", TypeBoolean, pair},
		{"FINDSTR", "A 包含 B 时返回 1，否则返回 0。", TypeBoolean, pair},
	}
	defs := make([]FunctionDefinition, 0, len(entries))
	for _, e := range entries {
		defs = append(defs, FunctionDefinition{
			Name: e.name, Category: CategoryLogical, ReturnType: e.result, Description: e.description,
			Args: append([]ArgDef(nil), e.args...),
		})
	}
	return defs
}

var tdxDailyStringDefinitions = func() map[string]FunctionDefinition {
	out := make(map[string]FunctionDefinition)
	for _, def := range TDXDailyStrings() {
		out[def.Name] = def
	}
	return out
}()

func TDXStringArity(name string) (int, bool) {
	def, ok := tdxDailyStringDefinitions[name]
	return len(def.Args), ok
}
