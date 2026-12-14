package breadth

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	domain "github.com/agoXQ/QuantLab/app/market/domain/breadth"
)

// Optional, local-only replay. The private sample is not part of the repository.
func savedRosters(t *testing.T) ([]domain.Listing, map[string][]domain.Listing) {
	t.Helper()
	path := os.Getenv("BREADTH_SAVED_CASES")
	if path == "" {
		t.Skip("set BREADTH_SAVED_CASES to the local v6 anomalies.json")
	}
	b, e := os.ReadFile(path)
	check(t, e)
	if fmt.Sprintf("%x", sha256.Sum256(b)) != "aeb01d37ac578fc8d23de1e9a8da0a2cb4e185100991e2f33026b2d4dfb9c177" {
		t.Fatal("unexpected fixture digest")
	}
	var doc struct {
		Cases []struct {
			Code    string
			Records map[string][]struct{ Raw map[string]string }
		}
	}
	check(t, json.Unmarshal(b, &doc))
	var refs []domain.Listing
	history := map[string][]domain.Listing{}
	var total int
	for _, c := range doc.Cases {
		for key, rows := range c.Records {
			for _, r := range rows {
				m := r.Raw
				if m["ts_code"] != c.Code {
					t.Fatal("identity mismatch")
				}
				x := domain.Listing{Code: c.Code, Name: m["name"], Status: m["list_status"], From: masterDate(m["list_date"]), Until: masterDate(m["delist_date"])}
				if key == "L" || key == "D" {
					if key != x.Status {
						t.Fatal("status mismatch")
					}
					refs = append(refs, x)
				} else {
					if key != m["trade_date"] {
						t.Fatal("date mismatch")
					}
					history[key] = append(history[key], x)
				}
				total++
			}
		}
	}
	if total != 55 || len(doc.Cases) != 20 || len(refs) != 25 {
		t.Fatal("partial fixture")
	}
	return refs, history
}

func TestSavedDelisting(t *testing.T) {
	refs, history := savedRosters(t)
	ends := map[string]string{"000016.SZ": "2026-10-23", "002731.SZ": "2026-11-13", "301139.SZ": "2026-10-28", "601059.SH": "2026-10-19", "601198.SH": "2026-10-19"}
	for range 2 {
		normalized, e := domain.NormalizeMaster(refs)
		check(t, e)
		if len(normalized) != 17 {
			t.Fatal(len(normalized))
		}
		sep, e := domain.ReconcileMaster("2026-09-11", history["20260911"], refs)
		check(t, e)
		if len(sep) != 8 {
			t.Fatal("September subset", len(sep))
		}
		for code, end := range ends {
			if !slices.ContainsFunc(sep, func(s domain.Listing) bool { return s.Code == code && s.Until == end && s.Status == "D" }) {
				t.Fatal("missing boundary", code)
			}
		}
		if !slices.ContainsFunc(sep, func(s domain.Listing) bool { return s.Code == "301139.SZ" && s.Name == "*ST元道" }) {
			t.Fatal("historical name changed")
		}
		dec := history["20261211"]
		result, e := domain.ReconcileMaster("2026-12-11", dec, refs)
		if !errors.Is(e, domain.ErrEvidence) || result != nil || strings.Count(e.Error(), "unmatched or repeated") != 3 || strings.Count(e.Error(), "bak_basic ") != 3 || strings.Contains(e.Error(), "missing historical code") {
			t.Fatal("December must remain blocked", e)
		}
		for _, code := range []string{"301639.SZ", "688815.SH", "920097.BJ"} {
			if !strings.Contains(e.Error(), code) {
				t.Fatal("unexpected unresolved code", e)
			}
		}
		t.Logf("saved rows=%d September %d/%d December %d rows blocked: %v", len(refs)+len(history["20260911"])+len(history["20261211"]), len(sep), len(history["20260911"]), len(dec), e)
		slices.Reverse(refs)
	}
}

func TestNativeDelisting(t *testing.T) {
	db, worker := directFixture(t)
	ctx := context.Background()
	var revision int64
	check(t, db.QueryRow("select max(id) from market_ingest.daily_revision where dataset='stock_basic' and trade_date=$1", lastDay).Scan(&revision))
	run := func(sql string, params ...any) { t.Helper(); _, e := db.Exec(sql, params...); check(t, e) }
	t.Cleanup(func() {
		run("delete from market_ingest.daily_revision_row where revision_id=$1 and ordinal=26", revision)
		run("update market_ingest.daily_revision set row_count=25 where id=$1", revision)
		run("insert into market_ingest.daily_price(source,dataset,trade_date,ts_code,close)values('daoshare','daily',$1,'000001.SZ',319) on conflict do nothing", lastDay)
		run("update market_ingest.batch set row_count=25,last_attempt_at=clock_timestamp() where trade_date=$1 and dataset='daily'", lastDay)
	})
	run(`insert into market_ingest.daily_revision_row values($1,26,'000001.SZ','{"list_status":"D","list_date":"20240301","delist_date":"20250104","name":"退市名称"}')`, revision)
	run("update market_ingest.daily_revision set row_count=26 where id=$1", revision)
	run("delete from market_ingest.daily_price where trade_date=$1 and dataset='daily' and ts_code='000001.SZ'", lastDay)
	run("update market_ingest.batch set row_count=24,last_attempt_at=clock_timestamp() where trade_date=$1 and dataset='daily'", lastDay)
	version, e := Daily(ctx, worker, "breadth_test", lastDay)
	check(t, e)
	if !strings.Contains(version, "-master7-") {
		t.Fatal("stale calculation rules")
	}
	for day, want := range map[string]int{"2025-01-03": 25, lastDay: 24} {
		var count int
		check(t, db.QueryRow("select count(*) from breadth.feature where version=$1 and day=$2", storageVersion(version), day).Scan(&count))
		if count != want {
			t.Fatal(day, count)
		}
	}
	run("insert into market_ingest.daily_price(source,dataset,trade_date,ts_code,close)values('daoshare','daily',$1,'000001.SZ',319)", lastDay)
	run("update market_ingest.batch set row_count=25,last_attempt_at=clock_timestamp() where trade_date=$1 and dataset='daily'", lastDay)
	if _, e = Daily(ctx, worker, "breadth_test", lastDay); e == nil || !strings.Contains(e.Error(), "000001.SZ") {
		t.Fatal("unexpected price accepted", e)
	}
	var actual string
	check(t, db.QueryRow("select version from breadth.current where id").Scan(&actual))
	if version != actual {
		t.Fatal("previous version lost")
	}
}
