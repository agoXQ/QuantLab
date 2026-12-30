package main

import (
	"encoding/json"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/provider/tushare"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestPlanningCalendar(t *testing.T) {
	for _, bad := range []string{"", "gap", "conflict", "venue", "status", "bounds"} {
		rows := [][]any{{"SSE", "20261231", 1}, {"SSE", "20270101", 0}}
		switch bad {
		case "gap":
			rows = rows[:1]
		case "conflict":
			rows = append(rows, []any{"SSE", "20270101", 1})
		case "venue":
			rows[1][0] = "SZSE"
		case "status":
			rows[1][2] = 2
		case "bounds":
			rows = append(rows, []any{"SSE", "20270102", 1})
		}
		client, err := tushare.NewClient("fixture", tushare.WithHTTPClient(&http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
			var q tushare.Request
			if json.NewDecoder(r.Body).Decode(&q) != nil || q.APIName != "trade_cal" || q.Fields != "exchange,cal_date,is_open" {
				t.Fatal("unexpected provider request")
			}
			b, _ := json.Marshal(map[string]any{"code": 0, "data": map[string]any{"fields": strings.Split(q.Fields, ","), "items": rows}})
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(b)))}, nil
		})}))
		if err != nil {
			t.Fatal(err)
		}
		from := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
		got, e := (source{client: client}).calendarSegment(t.Context(), from, from.AddDate(0, 0, 1), true)
		if (e != nil) != (bad != "") || e == nil && (len(got) != 1 || !got[0].Equal(from)) {
			t.Errorf("case=%s days=%v err=%v", bad, got, e)
		}
	}
}
