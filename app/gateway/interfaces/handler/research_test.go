package handler

import (
	bt "github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/gin-gonic/gin"
	"testing"
)

func TestResearchRoutes(t *testing.T) {
	r := gin.New()
	NewHandler(nil).registerPortfolios(r.Group("/api/v1"))
	for _, path := range []string{"/api/v1/research/assets", "/api/v1/portfolios/versions", "/api/v1/portfolios/:id/versions/:version"} {
		found := false
		for _, v := range r.Routes() {
			if v.Path == path {
				found = true
			}
		}
		if !found {
			t.Errorf("missing %s", path)
		}
	}
}

func TestResearchGlobalSort(t *testing.T) {
	var all []researchAsset
	for i := 1; i <= 100; i++ {
		all = append(all, researchAsset{Kind: "strategy", ID: int64(i), Summary: &bt.RunSummary{HasReport: true, TotalReturn: float64(i) - 101}})
	}
	all = append(all, researchAsset{Kind: "portfolio", ID: 1, Updated: 100})
	got, next := assetPage(all, true, 20, 20)
	if got[0].ID != 80 || next != "40" || all[100].Kind != "portfolio" {
		t.Fatal(got, next)
	}
}
