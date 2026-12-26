package postgres

import (
	"context"
	"database/sql"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
)

func TestCoverageRawEquivalent(t *testing.T) {
	db, q := coverageBatchFixture(t, 1001)
	execCoverage(t, db, `DELETE FROM market_bar WHERE stock_code IN ('000001','000129','001001');
        UPDATE market_bar SET open_price=NULL, high_price=NULL,amount=NULL, volume=-1,adj_factor=0 WHERE stock_code='000128';
        UPDATE market_bar SET close_price=0,low_price=NULL WHERE stock_code='000131';
        UPDATE market_bar SET volume=0,adj_factor=0,amount=NULL WHERE stock_code='000132';
        UPDATE market_bar SET amount=NULL WHERE stock_code='000133';
        UPDATE market_bar SET open_price=99999999999999.999999,amount=-9999999999999999.9999,adj_factor='NaN',volume=-9223372036854775808 WHERE stock_code='000134';
        UPDATE market_bar SET high_price=-1, low_price=0 WHERE stock_code='000135';
        UPDATE market_bar SET volume=NULL, amount=NULL WHERE stock_code='000136';
        UPDATE market_bar SET adj_factor=NULL WHERE stock_code='000137';
        UPDATE market_bar SET stock_code='带,符号' WHERE stock_code='000138';
        UPDATE security SET stock_code='带,符号' WHERE id=138;
        UPDATE security SET listing_date='2000-01-03' WHERE id=130;
        UPDATE security SET delisting_date='2000-01-03' WHERE id=141;
        UPDATE trading_calendar SET trade_date=trade_date-1;
        UPDATE market_bar SET trade_date=trade_date-1 WHERE trade_date='2000-01-01';
        UPDATE market_bar SET trade_date=trade_date-1 WHERE trade_date='2000-01-02';
        UPDATE market_bar SET trade_date=trade_date-1 WHERE trade_date='2000-01-03';
        ALTER TABLE market_bar ALTER COLUMN high_price TYPE numeric(20,20) USING high_price/10;
        UPDATE market_bar SET high_price=-0.99999999999999999999 WHERE stock_code='000135';
        CREATE INDEX shuffled_bar ON market_bar((md5(stock_code||volume::text)));
        CLUSTER market_bar USING shuffled_bar;`)
	q.Codes[137] = "带,符号"
	q.Start, q.End = "2000-01-02", "2000-01-02"
	slices.Reverse(q.Codes)
	tx := coverageView(t, db)
	for _, required := range [][]string{nil, {"amount"}, {"adjustment"}, {"amount", "adjustment"}} {
		q.Required = required
		ctx, base := replaymetrics.Observe(t.Context())
		raw, metrics := replaymetrics.Observe(replaymetrics.WithTrial(t.Context(), "raw"))
		legacy, ref := replaymetrics.Observe(replaymetrics.Without(t.Context(), "packed"))
		var a, b, c coverageRecorder
		wantLegacy, e := PreviewWithRows(legacy, db, tx, q, false, &c)
		if e != nil {
			t.Fatal(e)
		}
		want, e := PreviewWithRows(ctx, db, tx, q, false, &a)
		if e != nil {
			t.Fatal(e)
		}
		if !reflect.DeepEqual(want, wantLegacy) || !reflect.DeepEqual(a, c) || ref.Snapshot()["source_canonical_bytes"] != base.Snapshot()["source_canonical_bytes"] || ref.Snapshot()["source_path_legacy"] != 1 {
			t.Fatalf("bounded numeric output changed original bytes or fingerprint for %v", required)
		}
		got, e := PreviewWithRows(raw, db, tx, q, false, &b)
		if e != nil {
			t.Fatal(e)
		}
		if !reflect.DeepEqual(got, want) || !reflect.DeepEqual(a, b) {
			t.Fatalf("raw and packed differ for %v: %v vs %v", required, got.CoverageResult, want.CoverageResult)
		}
		v, w := metrics.Snapshot(), base.Snapshot()
		if v["source_path_raw"] != 1 || w["source_path_packed"] != 1 || v["source_canonical_bytes"] != w["source_canonical_bytes"] || v["source_rows"] != w["source_rows"] || v["source_sql"] != 8 || v["source_completed"] != 1 || v["source_field_bytes"] <= 0 || v["source_raw_reserved"] != v["source_raw_released"] {
			t.Fatalf("expected one complete raw read: %v", v)
		}
	}
}

func TestCoverageRawCancel(t *testing.T) {
	db, q := coverageBatchFixture(t, 1000)
	tx := coverageView(t, db)
	ctx, m := replaymetrics.Observe(replaymetrics.WithTrial(t.Context(), "raw"))
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	sink := &stoppingRows{action: func() error { cancel(); return nil }}
	out, e := PreviewWithRows(ctx, db, tx, q, false, sink)
	if e == nil || out != nil || m.Snapshot()["source_path_raw"] != 1 || m.Snapshot()["source_completed"] != 0 || m.Snapshot()["source_sql"] != 2 || coverageInUse.Load() != 0 {
		t.Fatalf("cancel leak or secondary query: %v err=%v", m.Snapshot(), e)
	}
}
func TestCoverageRawSlots(t *testing.T) {
	w := acquireCoverageWorkspace(t.Context(), -1, 3, 8<<20)
	if w == nil {
		t.Fatal("reservation failed")
	}
	defer w.release(t.Context())
	w.index["A"] = 0
	fields := coverageFields{[]byte("A"), []byte("1"), []byte("amount|01"), []byte("1.100"), nil, []byte("2"), []byte("3"), []byte("0"), nil, []byte("NaN")}
	if e := w.store(&fields); e != nil {
		t.Fatal(e)
	}
	if e := w.store(&fields); e == nil {
		t.Fatal("duplicate accepted")
	}
	fields[3][0] = '9'
	for _, v := range []string{"-2", "2", "-9999999999999999999999", "unknown"} {
		fields[1] = []byte(v)
		if e := w.store(&fields); e == nil {
			t.Errorf("invalid offset %s", v)
		}
	}
	fields[1] = []byte("-1")
	fields[0] = []byte("B")
	if e := w.store(&fields); e == nil {
		t.Fatal("unexpected stock")
	}
	fields[0] = []byte("A")
	if e := w.store(&fields); e != nil {
		t.Fatal(e)
	}
	fields[1] = []byte("0")
	fields[3] = sql.RawBytes(strings.Repeat("9", coverageSlot))
	if e := w.store(&fields); e == nil {
		t.Fatal("oversized row accepted")
	}
	if v := w.packed(0); v != "-1|amount|019.100,,2,3,0,,NaN);1|amount|011.100,,2,3,0,,NaN)" {
		t.Fatalf("scratch aliased driver or dates unordered: %s", v)
	}
}
