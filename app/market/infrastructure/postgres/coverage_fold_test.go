package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"reflect"
	"testing"

	"github.com/agoXQ/QuantLab/app/market/pb"
)

type coverageRecorder struct {
	observedRows
	starts int
}

func (r *coverageRecorder) BeginDays(day string) error {
	r.starts++
	return r.observedRows.BeginDays(day)
}

func coverageView(t *testing.T, db *sql.DB) *sql.Tx {
	t.Helper()
	tx, err := db.BeginTx(t.Context(), &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tx.Rollback() })
	return tx
}

func coverageCodes(count int) []string {
	codes := make([]string, count)
	for i := range codes {
		codes[i] = fmt.Sprintf("%06d", i+1)
	}
	return codes
}

// Cutting the stock axis may not reset the day digests, the first eight
// examples, or any part of the raw stream (including closed sessions).
func TestCoverageOneReducer(t *testing.T) {
	db := coverageDB(t)
	execCoverage(t, db, `INSERT INTO security SELECT s,lpad(s::text,6,'0'),null,null FROM generate_series(1,257) s;
        UPDATE security SET delisting_date='2000-01-03' WHERE id=128;
        UPDATE security SET listing_date='2000-01-03' WHERE id=129;
        INSERT INTO market_bar SELECT stock_code,'2000-01-01'::date+d,'day',CASE WHEN id=127 THEN NULL ELSE 1 END,2,1,2,CASE WHEN id=129 THEN 0 ELSE 10 END,9,1,'v' FROM security CROSS JOIN generate_series(0,2)d WHERE id<129 OR id>144`)
	tx := coverageView(t, db)
	codes := coverageCodes(258)
	dates := []string{"2000-01-01", "2000-01-03"}
	run := func(ctx context.Context, size int) (*CoverageDetails, *coverageRecorder) {
		q := &pb.CoverageRequest{Codes: codes, Start: dates[1], End: dates[1], DataVersion: "v"}
		out := &CoverageDetails{CoverageResult: &pb.CoverageResult{WarmupStart: dates[0]}}
		r := new(coverageRecorder)
		f, err := newCoverageFold(ctx, q, out, dates, dates, nil, r)
		if err != nil {
			t.Fatal(err)
		}
		for start := 0; start < len(codes); start += size {
			part := codes[start:min(start+size, len(codes))]
			if err := f.readLegacy(ctx, tx, part, false); err != nil {
				t.Fatal(err)
			}
		}
		f.finish()
		return out, r
	}
	want, stream := run(t.Context(), len(codes))
	if len(want.Examples) != 8 || stream.bars["000128@1"] == "" || stream.starts != 1 {
		t.Fatal("invalid fixture")
	}
	for _, n := range []int{128, 129, 7} {
		got, r := run(t.Context(), n)
		if !reflect.DeepEqual(got, want) || !reflect.DeepEqual(r, stream) {
			t.Fatalf("split %d starts=%d rows=%d/%d digest=%s/%s examples=%v", n, r.starts, len(r.bars), len(stream.bars), got.Fingerprint, want.Fingerprint, got.Examples)
		}
	}
}
