package function

func TDXDailyAccount() []FunctionDefinition {
	dependencies := []string{"account_formula_snapshot"}
	return []FunctionDefinition{
		{Name: "ZHBLOCK", Category: CategoryMarketData, ReturnType: TypeStringSeries, Description: "调用账户的当前证券所在股票组合名称，以逗号分隔。", DataDependencies: dependencies},
		{Name: "ZDBLOCK", Category: CategoryMarketData, ReturnType: TypeStringSeries, Description: "调用账户的当前证券所在自定义板块名称，以逗号分隔。", DataDependencies: dependencies},
		{Name: "ZHBLOCKNUM", Category: CategoryMarketData, ReturnType: TypeSeries, Description: "调用账户的当前证券所属股票组合数量。", DataDependencies: dependencies},
		{Name: "ZDBLOCKNUM", Category: CategoryMarketData, ReturnType: TypeSeries, Description: "调用账户的当前证券所属自定义板块数量。", DataDependencies: dependencies},
		{Name: "TOKENWORD", Category: CategoryMarketData, ReturnType: TypeStringSeries, Description: "调用账户为当前证券设置的标识。", DataDependencies: dependencies},
	}
}

func IsTDXAccount(name string) bool {
	switch name {
	case "ZHBLOCK", "ZDBLOCK", "ZHBLOCKNUM", "ZDBLOCKNUM", "TOKENWORD":
		return true
	}
	return false
}
