package svc

import (
	"context"
	"math"
	"time"

	"github.com/agoXQ/QuantLab/app/formula/domain/ast"
	domain "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	ev "github.com/agoXQ/QuantLab/app/formula/infrastructure/evaluator"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"github.com/lib/pq"
)

// A close match alone never certifies an amount. Verify the exact same
// revision, units and field against the second source before exposing it.
// Keep the original 15:00 observation whenever one exists.
func pairedBlockQuotes(ctx context.Context, db snapshotReader, frontier int64, calls []*ast.FunctionCall, batch []time.Time, codes []string, aliases map[string]string, days map[time.Time]*domain.BlockDay, snap *replaydata.Snapshot) error {
	type key struct{ symbol, field string }
	needs := map[key]bool{}
	for _, call := range calls {
		if call.Name != "INDEXA" && call.Name != "MAINZSHQ" {
			continue
		}
		for _, code := range codes {
			if alias := aliases[code]; alias != "" {
				code = alias
			}
			symbol, field := ev.ReplayQuote(code, call)
			if symbol != "" {
				needs[key{symbol, field}] = true
			}
		}
	}
	if len(needs) == 0 {
		return nil
	}
	var exists bool
	if err := db.QueryRowContext(ctx, "select to_regclass('bao_history_v1.latest') is not null").Scan(&exists); err != nil || !exists {
		return err
	}
	byDay := map[string]time.Time{}
	var dates []string
	for _, d := range batch {
		date := d.Format(time.DateOnly)
		byDay[date] = d
		dates = append(dates, date)
	}
	rows, err := db.QueryContext(ctx, `
 with winners as (
 select distinct on (trade_date,dataset) trade_date,dataset,id,withdrawn,revision_scope,visible_at
 from market_ingest.daily_revision where source='daoshare' and dataset in ('index_daily','index_daily_major')
 and id<=$1 and trade_date=any($2::date[])
 order by trade_date,dataset,visible_at desc,id desc
 ), corroboration as (
 select *,count(*) over(partition by trade_date,symbol) as observations
 from bao_history_v1.latest where is_index and trade_date=any($2::date[])
 ), quotes as (
 select w.*,o.object_code,o.payload,count(*) over(partition by w.trade_date,o.object_code) copies
 from winners w join market_ingest.daily_revision_row o on o.revision_id=w.id
 )
 select q.trade_date::text,q.object_code,h.id,(h.bar->>3)::float8,
 case when q.object_code='000001.SH' and (q.payload->>'amount')::numeric=(h.evidence->'reference'->q.dataset->>'amount')::numeric
 and (h.bar->>5)::numeric=(q.payload->>'amount')::numeric*1000 then (q.payload->>'amount')::float8 end
 from quotes q join corroboration h on h.trade_date=q.trade_date and h.observations=1
 and h.symbol=lower(split_part(q.object_code,'.',2))||'.'||split_part(q.object_code,'.',1)
 where q.copies=1 and not q.withdrawn and q.revision_scope='full' and q.visible_at<=now()
 and q.visible_at>((q.trade_date+time '15:00') at time zone 'Asia/Shanghai')
 and h.verdict='INDEX_MATCH' and h.id>0
 and h.evidence#>>array['reference','revision_ids',q.dataset]=q.id::text
 and (q.payload->>'close')::numeric=(h.evidence->'reference'->q.dataset->>'close')::numeric
 and abs((q.payload->>'close')::numeric-(h.bar->>3)::numeric)<=0.0005`, frontier, pq.Array(dates))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var date, code string
		var id int64
		var close float64
		var amount *float64
		if err := rows.Scan(&date, &code, &id, &close, &amount); err != nil {
			return err
		}
		if close <= 0 || math.IsNaN(close) || math.IsInf(close, 0) {
			continue
		}
		put := func(field string, value float64) {
			if !needs[key{code, field}] || value <= 0 || math.IsInf(value, 0) || math.IsNaN(value) {
				return
			}
			d := byDay[date]
			day := days[d]
			if day == nil {
				day = &domain.BlockDay{Aliases: aliases, Quotes: map[string]map[string]float64{}}
				days[d] = day
			}
			if _, ok := day.Quotes[code][field]; ok {
				return
			}
			if day.Quotes == nil {
				day.Quotes = map[string]map[string]float64{}
			}
			if day.Quotes[code] == nil {
				day.Quotes[code] = map[string]float64{}
			}
			day.Quotes[code][field] = value
			if snap.IndexEvidence == nil {
				snap.IndexEvidence = map[string]map[string]int64{}
			}
			k := "index:" + code + ":" + field
			if snap.IndexEvidence[k] == nil {
				snap.IndexEvidence[k] = map[string]int64{}
			}
			snap.IndexEvidence[k][date] = id
		}
		put("close", close)
		if amount != nil {
			put("amount", *amount)
		}
	}
	return rows.Err()
}
