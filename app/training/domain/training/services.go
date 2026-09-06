package training

import (
	"math"
)

func NormalizeBarCount(count int) int {
	if count <= 0 {
		return 30
	}
	return count
}

func IsValidPriceTick(price float64) bool {
	if price <= 0 {
		return false
	}
	cents := math.Round(price * 100)
	return math.Abs(price*100-cents) < 0.000001
}

func CalculateFees(side OrderSide, amount float64, cfg FeeConfig) (commission, stampTax, transferFee, total float64) {
	rate := cfg.BuyCommissionRate
	if side == SideSell {
		rate = cfg.SellCommissionRate
	}
	commission = amount * rate
	if cfg.MinCommission > 0 && commission > 0 && commission < cfg.MinCommission {
		commission = cfg.MinCommission
	}
	if side == SideSell {
		stampTax = amount * cfg.StampTaxRate
	}
	transferFee = amount * cfg.TransferFeeRate
	total = commission + stampTax + transferFee
	return commission, stampTax, transferFee, total
}
