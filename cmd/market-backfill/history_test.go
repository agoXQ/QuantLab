package main

import (
	"testing"
	"time"
)

func TestHistoricalSessionsAdvancePastRecentFailures(t *testing.T) {
	var days []time.Time
	for _, date := range []string{"2023-07-01", "2023-07-03", "2023-07-04", "2023-07-05", "2023-07-06", "2023-07-07"} {
		day, err := time.Parse(time.DateOnly, date)
		if err != nil {
			t.Fatal(err)
		}
		days = append(days, day)
	}
	attempts := map[string]string{"2023-07-07": "cooldown", "2023-07-06": "retry", "2023-07-04": "complete"}
	first := historicalSessions(days, attempts, "2023-07-03", 2)
	if len(first) != 2 || !first[0].Equal(days[1]) || !first[1].Equal(days[3]) {
		t.Fatalf("expected untreated eligible dates in ascending execution order, got %v", first)
	}
	attempts["2023-07-03"], attempts["2023-07-05"] = "complete", "complete"
	next := historicalSessions(days, attempts, "2023-07-03", 2)
	if len(next) != 1 || !next[0].Equal(days[4]) {
		t.Fatalf("expected only the eligible retry, got %v", next)
	}
}

func TestDailyKeyAllowsOnlyRecognizedNoTradePlaceholder(t *testing.T) {
	row := map[string]any{"ts_code": "600717.SH", "trade_date": "20260610", "open": 0.0, "high": 0.0,
		"low": 0.0, "close": 4.31, "vol": 0.0, "amount": 0.0}
	if _, err := dailyKey(row, "daily", "20260610", "20260610"); err != nil {
		t.Fatal(err)
	}
	row["vol"] = 1.0
	if _, err := dailyKey(row, "daily", "20260610", "20260610"); err == nil {
		t.Fatal("accepted zero OHLC for a traded row")
	}
}
