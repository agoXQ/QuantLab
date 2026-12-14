package breadth

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/agoXQ/QuantLab/app/market/infrastructure/provider/tushare"
)

const bundleDigest = "ef275f3ee4fb38c195a950115af0c6dd808221284141c4d093668babe9cc64d9"
const bundleEnd = "2026-12-11"

// ImportBundle consumes only the installed, reviewed offline roster. The
// existing day reconciliation and evidence checks still run on every import.
func ImportBundle(ctx context.Context, db *sql.DB, target, day, approved string) (int, error) {
	if sourceSchema != "breadth_feed" || approved != bundleDigest || day != bundleEnd || target == "" {
		return 0, ErrInvalid
	}
	var ok bool
	if err := db.QueryRowContext(ctx, "select current_database()=$1 and digest=$2 from breadth_input.seal", target, approved).Scan(&ok); err != nil {
		return 0, err
	}
	if !ok {
		return 0, ErrConflict
	}
	if err := guardWindow(ctx, db); err != nil {
		return 0, err
	}
	p, e := Audit(ctx, db, day, 60, 1600)
	if e != nil {
		return 0, e
	}
	if len(p.Days) != 398 || p.From != "2025-04-24" || p.DisplayFrom != "2026-09-11" {
		return 0, ErrConflict
	}
	for _, g := range p.Gaps {
		if g.Dataset != "bak_basic" && g.Dataset != "index_weight" {
			return 0, fmt.Errorf("unexpected gap %v", g)
		}
	}
	fetch := func(ctx context.Context, api string, params map[string]any, _ string) (*tushare.Response, error) {
		t, err := time.Parse("20060102", fmt.Sprint(params["trade_date"]))
		if api != "bak_basic" || err != nil {
			return nil, ErrInvalid
		}
		var raw []byte
		if err = db.QueryRowContext(ctx, "select body from breadth_input.roster where day=$1", t.Format(time.DateOnly)).Scan(&raw); err != nil {
			return nil, err
		}
		var d tushare.ResponseData
		if err = json.Unmarshal(raw, &d); err != nil || d.HasMore || d.Count != len(d.Items) {
			return nil, ErrInvalid
		}
		off, limit := params["offset"].(int), params["limit"].(int)
		if off < 0 || off > d.Count || limit <= 0 {
			return nil, ErrInvalid
		}
		end := min(off+limit, d.Count)
		d.Items = d.Items[off:end]
		d.HasMore = end < d.Count
		return &tushare.Response{Data: d}, nil
	}
	return importHistory(ctx, db, target, p, p.Digest, fetch, true)
}

func guardWindow(ctx context.Context, db *sql.DB) error {
	var conflict string
	if err := db.QueryRowContext(ctx, "select breadth_feed.conflict()").Scan(&conflict); err != nil {
		return err
	}
	if conflict != "" {
		return fmt.Errorf("%w: %s", ErrConflict, conflict)
	}
	return nil
}

func verifyWindow(ctx context.Context, tx *sql.Tx) error {
	rows, e := tx.QueryContext(ctx, `select to_char(day,'YYYYMMDD')||','||code||','||array_to_string(flags,',')
 from breadth.feature where version=$1 and day between '2026-09-11' and '2026-12-11' order by day,code collate "C"`, dailyRows)
	if e != nil {
		return e
	}
	defer rows.Close()
	h := sha256.New()
	n := 0
	for rows.Next() {
		var row string
		if e = rows.Scan(&row); e != nil {
			return e
		}
		fmt.Fprintln(h, row)
		n++
	}
	if e = rows.Err(); e != nil {
		return e
	}
	if n != 334559 || fmt.Sprintf("%x", h.Sum(nil)) != "8d6e2498d2d500ee98f351694465b8d1da0cba0d7662b7679080eb9425ebb3fc" {
		return fmt.Errorf("%w: unexpected feature digest (%d rows)", ErrConflict, n)
	}
	return nil
}

func SessionOpen(ctx context.Context, db *sql.DB, day string, open *bool) error {
	return db.QueryRowContext(ctx, "select is_open from "+sourceSchema+".session where source='daoshare' and trade_date=$1", day).Scan(open)
}
