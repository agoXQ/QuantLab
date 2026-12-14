package breadth

import (
	"context"
	"database/sql"
	domain "github.com/agoXQ/QuantLab/app/market/domain/breadth"
	"github.com/lib/pq"
	"time"
)

// Shared revisions replace an entire date, including omitted pools.
func publishedRosters(ctx context.Context, tx *sql.Tx, to string) ([]domain.Snapshot, error) {
	rows, e := tx.QueryContext(ctx, `with current_weights as (
 select distinct on(trade_date) id,trade_date,withdrawn,row_count from `+sourceSchema+`.daily_revision
 where dataset='index_weight' and source='daoshare' and trade_date<=$1 order by trade_date,id desc)
 select object_code,trade_date::text,id,array_agg(payload->>'con_code' order by ordinal)
 from current_weights join `+sourceSchema+`.daily_revision_row on revision_id=id
 where not withdrawn and object_code=any($2) and row_count=(select count(*) from `+sourceSchema+`.daily_revision_row where revision_id=id)
 group by object_code,trade_date,id having bool_and(coalesce((payload->>'weight')::numeric>0 and (payload->>'weight')::numeric<'Infinity'::numeric,false))`, to, pq.Array(indices[1:]))
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var out []domain.Snapshot
	for rows.Next() {
		var s domain.Snapshot
		if e = rows.Scan(&s.Pool, &s.Day, &s.Revision, pq.Array(&s.Codes)); e != nil {
			return nil, e
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func monthlyPlan(ctx context.Context, tx *sql.Tx, p *Plan) error {
	snaps, e := publishedRosters(ctx, tx, p.To)
	if e != nil {
		return e
	}
	tl, e := domain.Resolve(snaps)
	if e != nil {
		return e
	}
	first, _ := time.Parse(time.DateOnly, p.DisplayFrom[:7]+"-01")
	for _, code := range indices[1:] {
		start := first
		// Request one preceding month when no local anchor exists. Extend only
		// within the audited dates, never on the provider's own initiative.
		if tl.At(code, p.DisplayFrom).Day == "" {
			start = first.AddDate(0, -1, 0)
		}
		for m := start; m.Format(time.DateOnly) <= p.To; m = m.AddDate(0, 1, 0) {
			day := m.Format(time.DateOnly)
			end := min(p.To, m.AddDate(0, 1, -1).Format(time.DateOnly))
			if tl.At(code, end).Day >= day && !(m.Equal(first) && tl.At(code, p.DisplayFrom).Day == "") {
				continue
			}
			p.Gaps = append(p.Gaps, Gap{Day: day, End: end, Code: code, Dataset: "index_weight", Pages: 1})
			p.Estimate++
		}
	}
	return nil
}
