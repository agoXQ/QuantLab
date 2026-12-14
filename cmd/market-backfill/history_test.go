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
	first := historyAt(days, attempts, "2023-07-03", 2, days[len(days)-1])
	if len(first) != 2 || !first[0].Equal(days[1]) || !first[1].Equal(days[3]) {
		t.Fatalf("expected untreated eligible dates in ascending execution order, got %v", first)
	}
	attempts["2023-07-03"], attempts["2023-07-05"] = "complete", "complete"
	next := historyAt(days, attempts, "2023-07-03", 2, days[len(days)-1])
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

func TestRecentYearBeforeOlderFresh(t *testing.T) {
	end := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	days := []time.Time{end.AddDate(-1, 0, 0), end.AddDate(-1, 0, 1), end.AddDate(0, 0, -1), end}
	attempts := map[string]string{"2025-12-15": "retry", "2026-12-13": "complete", "2026-12-14": "cooldown"}
	if got := historyAt(days, attempts, "", 120, days[len(days)-1]); len(got) != 1 || !got[0].Equal(days[1]) {
		t.Fatalf("wanted recent retry alone, got %v", got)
	}
	attempts["2025-12-15"] = "complete"
	if got := historyAt(days, attempts, "", 120, days[len(days)-1]); len(got) != 1 || !got[0].Equal(days[0]) {
		t.Fatalf("older history did not resume: %v", got)
	}
}

func TestSectorCoverageBoundary(t *testing.T) {
	for _, api := range []string{"dc_index", "dc_member"} {
		if firstFundSession[api] != "2024-12-20" {
			t.Errorf("%s unbounded", api)
		}
	}
	if firstFundSession["dc_daily"] != "" {
		t.Fatal("blocked valid daily prices")
	}
}

func TestWindowEdges(t *testing.T) {
	for _, c := range []struct {
		kind, clock string
		want        bool
	}{
		{"chart", "00:09", false}, {"chart", "00:10", true}, {"chart", "01:00", false}, {"market", "01:15", true}, {"market", "13:15", false}, {"market", "20:30", false}, {"bad", "00:10", false},
	} {
		at, _ := time.Parse("15:04 -0700", c.clock+" +0800")
		if (checkWindow(c.kind, at.UTC()) == nil) != c.want {
			t.Error(c)
		}
	}
}

func TestHistoryCapAndCoverage(t *testing.T) {
	end := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	var dates []time.Time
	for n := 180; n >= 0; n-- {
		dates = append(dates, end.AddDate(0, 0, -n))
	}
	got := historyAt(dates, nil, "", 120, end)
	if len(got) != 120 || got[0] != dates[61] || got[119] != end {
		t.Fatalf("invalid capped batch %v", got)
	}
	if len(historyAt(nil, nil, "", 120, end)) != 0 {
		t.Fatal("unexpected empty calendar request")
	}
	d := time.Date(2024, 12, 20, 0, 0, 0, 0, time.UTC)
	at := []time.Time{d.AddDate(0, 0, -1), d}
	for _, api := range []string{"dc_index", "dc_member", "dc_daily"} {
		want := 1
		if api == "dc_daily" {
			want = 2
		}
		if got := historyAt(at, nil, firstFundSession[api], 120, d); len(got) != want || got[len(got)-1] != d {
			t.Errorf("%s: %v", api, got)
		}
	}
}
