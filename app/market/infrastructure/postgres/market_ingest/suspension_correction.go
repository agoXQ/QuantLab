package marketingest

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

const notice = "https://static.cninfo.com.cn/finalpage/2026-01-16/1224936821.PDF"
const badTiming = "09:30-09:30"

type SuspensionDiff struct {
	Source, Date, Symbol, Notice, Before, After string
	Original, Published                         int64
	OriginalHash, NewHash                       string
	Rows                                        int
}

// Correct688005 is deliberately restricted to one reviewed source observation.
// Zero expected revision is a read-only preview. Publishers must supply its ID.
func (s *Store) Correct688005(ctx context.Context, expected int64) (d SuspensionDiff, err error) {
	if s.source != DailySource || expected < 0 {
		return d, errors.New("invalid correction scope")
	}
	d = SuspensionDiff{Source: s.source, Date: "2026-01-16", Symbol: "688005.SH", Notice: notice, After: "全天"}
	s.writer.Lock()
	defer s.writer.Unlock()
	tx, err := s.lock.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: expected == 0})
	if err != nil {
		return d, err
	}
	defer tx.Rollback()
	query := `select r.id,r.fingerprint,r.row_count,r.withdrawn or r.revision_scope<>'full' or b.status<>'complete' or b.row_count<>r.row_count or r.field_version<>b.field_version
 from market_ingest.daily_revision r join market_ingest.batch b using(source,dataset,trade_date)
 where r.source=$1 and r.trade_date=$2 and r.dataset='suspend_d' order by r.id desc limit 1`
	if expected != 0 {
		query += " for update of r,b"
	}
	var bad bool
	err = tx.QueryRowContext(ctx, query, d.Source, d.Date).Scan(&d.Original, &d.OriginalHash, &d.Rows, &bad)
	if err != nil {
		return d, err
	}
	if bad {
		return d, errors.New("incomplete or withdrawn suspension batch")
	}
	var raw []byte
	err = tx.QueryRowContext(ctx, `with original as (
 select object_code code,payload->>'suspend_type' kind,coalesce(payload->>'suspend_timing','') timing,payload
 from market_ingest.daily_revision_row where revision_id=$1),
 live as (select ts_code code,suspend_type kind,suspend_timing timing from market_ingest.stock_suspension where source=$2 and trade_date=$3)
 select jsonb_agg(payload),exists((select code,kind,timing from original except all table live)
 union all (table live except all select code,kind,timing from original)) from original`, d.Original, d.Source, d.Date).Scan(&raw, &bad)
	if err != nil {
		return d, err
	}
	var rows []map[string]any
	if bad || !MatchesRevision(raw, d.OriginalHash) || json.Unmarshal(raw, &rows) != nil || len(rows) != d.Rows {
		return d, errors.New("suspension projection or fingerprint mismatch")
	}
	var target map[string]any
	for _, row := range rows {
		if row["ts_code"] == d.Symbol {
			if target != nil || row["suspend_type"] != "S" {
				return d, errors.New("ambiguous suspension")
			}
			target = row
		}
	}
	if target == nil {
		return d, errors.New("no target suspension")
	}
	timing, ok := target["suspend_timing"].(string)
	if !ok || timing != "" && timing != badTiming {
		return d, errors.New("unexpected timing")
	}
	d.Before = timing
	var verified bool
	err = tx.QueryRowContext(ctx, `select
 (select count(*)=5 from market_ingest.batch where source=$1 and dataset='daily' and status='complete' and trade_date in ('2026-01-13','2026-01-14','2026-01-15','2026-01-16','2026-01-19'))
 and (select count(*)=2 from market_ingest.stock_suspension x join market_ingest.batch b using(source,trade_date)
 where x.source=$1 and b.dataset='suspend_d' and b.status='complete' and x.ts_code=$2 and x.trade_date in ('2026-01-14','2026-01-15') and x.suspend_type='S' and x.suspend_timing='')
 and (select count(*)=2 and count(*) filter(where trade_date='2026-01-13' and close=37.35 and vol>0)=1
 and count(*) filter(where trade_date='2026-01-19' and close>0 and vol>0)=1 from market_ingest.daily_price
 where source=$1 and dataset='daily' and ts_code=$2 and trade_date between '2026-01-13' and '2026-01-19')`, d.Source, d.Symbol).Scan(&verified)
	if err != nil {
		return d, err
	}
	if !verified {
		return d, errors.New("price or adjacent suspension evidence mismatch")
	}
	if timing == "" {
		d.NewHash = d.OriginalHash
		d.Before = "全天"
		return d, nil
	}
	target["suspend_timing"] = ""
	_, d.NewHash, err = revisionPayload(rows)
	if err != nil || expected == 0 {
		return d, err
	}
	if expected != d.Original {
		return d, errors.New("suspension revision changed")
	}
	result, err := tx.ExecContext(ctx, `update market_ingest.stock_suspension set suspend_timing='' where source=$1 and trade_date=$2 and ts_code=$3 and suspend_type='S' and suspend_timing=$4`, s.source, d.Date, d.Symbol, badTiming)
	if err != nil {
		return d, err
	}
	if n, e := result.RowsAffected(); e != nil || n != 1 {
		return d, errors.New("projection changed")
	}
	day, _ := time.Parse(time.DateOnly, d.Date)
	if err = publishDailyRevision(ctx, tx, d.Source, "suspend_d", day, nil, rows, false); err != nil {
		return d, err
	}
	if _, err = tx.ExecContext(ctx, recordBatch, d.Source, "suspend_d", day, "complete", d.Rows, notice, fieldVersion("suspend_d")); err != nil {
		return d, err
	}
	err = tx.QueryRowContext(ctx, `insert into market_ingest.suspension_correction(old_id,new_id,old_hash,new_hash,notice,old_timing)
 select $1,id,$2,fingerprint,$3,$4 from market_ingest.daily_revision where source=$5 and dataset='suspend_d' and trade_date=$6 and id>$1 and fingerprint=$7 returning new_id`, d.Original, d.OriginalHash, notice, badTiming, s.source, d.Date, d.NewHash).Scan(&d.Published)
	if err != nil {
		return d, err
	}
	return d, tx.Commit()
}
