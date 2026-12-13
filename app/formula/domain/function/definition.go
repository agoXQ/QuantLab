package function

// ArgDef defines a single argument for a function.
type ArgDef struct {
	Name     string `json:"name"`
	ArgType  string `json:"arg_type"`
	Required bool   `json:"required"`
}

// FunctionDefinition defines a built-in or user-registered function.
type FunctionDefinition struct {
	Name             string   `json:"name"`
	Category         string   `json:"category"`
	ReturnType       string   `json:"return_type"`
	Description      string   `json:"description"`
	DataDependencies []string `json:"data_dependencies,omitempty"`
	Args             []ArgDef `json:"args"`
}

// Function categories.
const (
	CategoryTechnical  = "Technical"
	CategoryFinancial  = "Financial"
	CategoryLogical    = "Logical"
	CategoryMath       = "Math"
	CategoryTimeSeries = "TimeSeries"
	CategorySignal     = "Signal"
	CategoryTimeframe  = "Timeframe"
	CategoryGrowth     = "Growth"
	CategoryMarketCap  = "MarketCap"
	CategoryMarketData = "MarketData"
)

// CategoryOrder defines the stable display order for function categories.
var CategoryOrder = []string{
	CategoryTimeframe,
	CategorySignal,
	CategoryTechnical,
	CategoryTimeSeries,
	CategoryMath,
	CategoryFinancial,
	CategoryLogical,
	CategoryGrowth,
	CategoryMarketCap,
	CategoryMarketData,
}

// CategoryRank returns the stable display rank for a category.
func CategoryRank(category string) int {
	for i, known := range CategoryOrder {
		if category == known {
			return i
		}
	}
	return len(CategoryOrder)
}

// Return types.
const (
	TypeNumber  = "Number"
	TypeBoolean = "Boolean"
	TypeSeries  = "Series"
	TypeSignal  = "Signal"
	TypeAny     = "Any"
)
