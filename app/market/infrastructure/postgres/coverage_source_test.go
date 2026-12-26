package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
)

type observedRows struct {
	start string
	bars  map[string]string
	fail  error
}

func (r *observedRows) BeginDays(start string) error {
	r.start = start
	r.bars = map[string]string{}
	return nil
}

func (r *observedRows) StoreDay(code string, day int, fields string) error {
	if r.fail != nil {
		return r.fail
	}
	k := fmt.Sprintf("%s@%d", code, day)
	if _, ok := r.bars[k]; ok {
		return errors.New("repeated row")
	}
	r.bars[k] = fields
	return nil
}

func (r *observedRows) OpeningPrices(context.Context, func([]string, []int64, []string) error) error {
	return errors.New("unexpected opening query")
}

func TestCoverageSource(t *testing.T) {
	db := coverageDB(t)
	execCoverage(t, db, `INSERT INTO security VALUES(1,'A',null,null),(2,'B',null,null);
 INSERT INTO trading_calendar SELECT '2000-01-01'::date+d,d<>1 FROM generate_series(0,2003)d;
 INSERT INTO market_bar VALUES
 ('A','2000-01-01','day',1.20,4,1,2,4,NULL,1,'v'),
 ('A','2000-01-02','day',3,4,1,2,0,0,1,'v'),
 ('A','2000-01-03','day',4,4,1,2,3,8,1,'v'),
 ('B','2000-01-03','day',null,4,1,2,5,9,1,'v'),
 ('B','2000-01-03','day',5,4,1,2,6,8,1,'other')`)
	tx, err := db.BeginTx(t.Context(), &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	q := &pb.CoverageRequest{Codes: []string{"A", "B", "EMPTY"}, Start: "2000-01-03", End: "2000-01-03", Warmup: 1, DataVersion: "v"}
	for _, tc := range []struct {
		count int
		long  bool
	}{{3, false}, {999, false}, {999, true}, {1000, false}} {
		for len(q.Codes) < tc.count {
			q.Codes = append(q.Codes, fmt.Sprintf("X%04d", len(q.Codes)))
		}
		q.End = "2000-01-03"
		if tc.long {
			q.End = "2005-06-26"
		}
		t.Run(fmt.Sprintf("codes=%d/long=%v", tc.count, tc.long), func(t *testing.T) {
			want, e := PreviewInView(t.Context(), db, tx, q, false)
			if e != nil {
				t.Fatal(e)
			}
			if (want.TradingDigest == "") != tc.long {
				t.Fatalf("wrong fixture end %s", q.End)
			}
			var r observedRows
			ctx, m := replaymetrics.Observe(t.Context())
			got, e := PreviewWithRows(ctx, db, tx, q, false, &r)
			if e != nil {
				t.Fatal(e)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("coverage differs: %+v vs %+v", got.CoverageResult, want.CoverageResult)
			}
			if r.start != "2000-01-01" || len(r.bars) != 4 || r.bars["A@0"] != "1.200000,4.000000,1.000000,2.000000,4,,1.000000" || !strings.HasPrefix(r.bars["A@1"], "3.") || !strings.HasPrefix(r.bars["B@2"], ",") {
				t.Fatalf("raw day stream lost rows, precision or nulls: %v", r.bars)
			}
			if v := m.Snapshot(); v["source_scans"] != 1 || v["source_rows"] != 4 || v["source_bytes"] == 0 {
				t.Fatal(v)
			}
		})
	}
	stop := errors.New("injected write failure")
	if out, e := PreviewWithRows(t.Context(), db, tx, q, true, &observedRows{fail: stop}); !errors.Is(e, stop) || out != nil {
		t.Fatalf("receiver error discarded: %v", e)
	}
}
