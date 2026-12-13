package function

func TDXDailySecurity() []FunctionDefinition {
	nameDependencies := []string{"stock_basic", "namechange"}
	text := []ArgDef{{Name: "text", ArgType: TypeString, Required: true}}
	return []FunctionDefinition{
		{Name: "CODE", Category: CategoryMarketData, ReturnType: TypeString, Description: "当前品种的证券代码，不含市场后缀。"},
		{Name: "STKNAME", Category: CategoryMarketData, ReturnType: TypeStringSeries, Description: "各交易日当时可见的证券名称。缺少历史名称时返回未知。", DataDependencies: nameDependencies},
		{Name: "CODELIKE", Category: CategoryMarketData, ReturnType: TypeBoolean, Description: "当前证券代码是否以指定文本开头。", Args: text},
		{Name: "NAMELIKE", Category: CategoryMarketData, ReturnType: TypeBoolean, Description: "当时可见的证券名称是否以指定文本开头。", Args: text, DataDependencies: nameDependencies},
		{Name: "NAMEINCLUDE", Category: CategoryMarketData, ReturnType: TypeBoolean, Description: "当时可见的证券名称是否包含指定文本。", Args: text, DataDependencies: nameDependencies},
		{Name: "GETNAMEOFCODE", Category: CategoryMarketData, ReturnType: TypeStringSeries, Description: "按市场及代码查询当时可见的股票名称。0 为深圳，1 为上海，-1 可带市场后缀或查询唯一匹配。", DataDependencies: nameDependencies,
			Args: []ArgDef{{Name: "market", ArgType: TypeNumber, Required: true}, {Name: "code", ArgType: TypeString, Required: true}}},
	}
}

func IsTDXSecurity(name string) bool {
	switch name {
	case "CODE", "CODELIKE":
		return true
	default:
		return NeedsSecurityNames(name)
	}
}

func NeedsSecurityNames(name string) bool {
	switch name {
	case "STKNAME", "NAMELIKE", "NAMEINCLUDE", "GETNAMEOFCODE":
		return true
	}
	return false
}
