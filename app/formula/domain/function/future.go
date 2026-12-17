package function

// IsFutureReference is shared by syntax validation and backtest diagnostics.
func IsFutureReference(name string) bool {
	switch name {
	case "REFX", "REFXV", "BARSNEXT", "BACKSET", "XMA", "ZIG", "ZIGA", "PEAK", "PEAKBARS", "TROUGH", "TROUGHBARS":
		return true
	}
	return false
}
