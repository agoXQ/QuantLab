package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/market/infrastructure/provider/tushare"
)

func TestHistorySliceEvidence(t *testing.T) {
	for _, kind := range []string{"complete", "truncated", "missing", "halted", "wrong exchange", "duplicate"} {
		t.Run(kind, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req tushare.Request
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Error(err)
					return
				}
				d := tushare.ResponseData{Fields: strings.Split(req.Fields, ",")}
				switch req.APIName {
				case "trade_cal":
					d.Items = [][]any{{"20141230", 1}, {"20141231", 1}}
				case "daily":
					d.Items = [][]any{{"601226.SH", "20141230", 10, 11, 9, 11, 1.23, 45}}
					if kind == "complete" {
						d.Items = append(d.Items, []any{"601226.SH", "20141231", 11, 11, 10, 10, 1.25, 42})
					}
					if kind == "truncated" {
						d.HasMore = true
					}
					if kind == "wrong exchange" {
						d.Items[0][0] = "601226.SZ"
					}
					if kind == "duplicate" {
						d.Items = append(d.Items, d.Items[0])
					}
				case "suspend_d":
					if kind == "halted" {
						d.Items = [][]any{{"601226.SH", "20141231", "S", nil}}
					}
				}
				if err := json.NewEncoder(w).Encode(tushare.Response{Data: d}); err != nil {
					t.Error(err)
				}
			}))
			defer server.Close()
			c, err := tushare.NewClient("fixture", tushare.WithEndpoint(server.URL))
			if err != nil {
				t.Fatal(err)
			}
			first, _ := time.Parse(time.DateOnly, "2014-12-30")
			rows, err := historySlice(t.Context(), c, "601226.SH", first, first.AddDate(0, 0, 1))
			if kind != "complete" && kind != "halted" {
				if err == nil {
					t.Fatal("bad page published")
				}
				return
			}
			if err != nil || len(rows) == 0 || rows[0].Volume != 123 || rows[0].Amount != 45000 || kind == "complete" && len(rows) != 2 || kind == "halted" && len(rows) != 1 {
				t.Fatal(rows, err)
			}
		})
	}
}
