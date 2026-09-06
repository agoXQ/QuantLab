package tests

import (
	"testing"

	dom "github.com/agoXQ/QuantLab/app/training/domain/training"
)

func TestCalculateFees_SellIncludesStampTax(t *testing.T) {
	commission, stampTax, transferFee, total := dom.CalculateFees(dom.SideSell, 10000, dom.FeeConfig{
		SellCommissionRate: 0.0003,
		StampTaxRate:       0.001,
		TransferFeeRate:    0.00001,
		MinCommission:      5,
	})
	if commission != 5 {
		t.Fatalf("commission = %f, want minimum 5", commission)
	}
	if stampTax != 10 {
		t.Fatalf("stampTax = %f, want 10", stampTax)
	}
	if transferFee != 0.1 {
		t.Fatalf("transferFee = %f, want 0.1", transferFee)
	}
	if total != 15.1 {
		t.Fatalf("total = %f, want 15.1", total)
	}
}

func TestIsValidPriceTick(t *testing.T) {
	if !dom.IsValidPriceTick(10.01) {
		t.Fatal("10.01 should be a valid tick")
	}
	if dom.IsValidPriceTick(10.001) {
		t.Fatal("10.001 should be invalid for 0.01 tick")
	}
}
