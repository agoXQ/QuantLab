package transport

import (
	"encoding/json"
	"math/big"
	"strconv"
	"strings"
)

// Convert exactly before signing. Bound the exponent before passing it to big.Rat.
func parseFen(raw json.RawMessage) (int64, bool) {
	if len(raw) == 0 || len(raw) > 64 || raw[0] < '0' || raw[0] > '9' || !json.Valid(raw) {
		return 0, false
	}
	s := string(raw)
	if i := strings.IndexAny(s, "eE"); i >= 0 {
		exp, err := strconv.Atoi(s[i+1:])
		if err != nil || exp < -64 || exp > 64 {
			return 0, false
		}
	}
	v, ok := new(big.Rat).SetString(s)
	if !ok {
		return 0, false
	}
	v.Mul(v, big.NewRat(100, 1))
	if !v.IsInt() || !v.Num().IsInt64() {
		return 0, false
	}
	n := v.Num().Int64()
	return n, n > 0 && n <= 100_000_000_000_000
}

func capitalConfirmed(data object, fen int64) bool {
	sources, _ := data["sources"].(object)
	return sources["capital"] == "options" && data["capital"] == float64(fen)/100
}
