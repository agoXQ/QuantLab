package marketdata

import (
	"context"
	"database/sql"
	"encoding/json"
	dom "github.com/agoXQ/QuantLab/app/training/domain/training"
	"github.com/lib/pq"
	"strings"
	"time"
)

// Session bars are immutable. Require matching prices and two independent
// cutoffs: public at that session day, recorded before the session started.
func ChartValues(ctx context.Context, db *sql.DB, s *dom.Session, bars []dom.Bar, groups string) (map[int]map[string]float64, error) {
	result := map[int]map[string]float64{}
	if db == nil || s.BlindMode || s.CreatedAt.IsZero() || len(bars) == 0 {
		return result, nil
	}
	var available bool
	if err := db.QueryRowContext(ctx, "select to_regclass('market_ingest.daily_revision') is not null").Scan(&available); err != nil || !available {
		return result, err
	}
	keys := []string{}
	for _, g := range strings.Split(groups, ",") {
		switch g {
		case "board":
			keys = append(keys, strings.Fields("pre_close turnover_rate outer_volume inner_volume market_cap float_market_cap pe_ttm pb ps_ttm dv_ratio elg lg margin net_amount net_amount_rate")...)
		case "valuation":
			keys = append(keys, "pe", "pb", "turnover")
		case "flow":
			keys = append(keys, strings.Fields("elg lg md sm buy sell net_amount_rate")...)
		case "margin":
			keys = append(keys, "margin", "balance")
		case "chips":
			keys = append(keys, "c15", "c50", "c85", "winner")
		}
	}
	if len(keys) == 0 {
		return result, nil
	}
	dates := []string{}
	lookup := map[string]dom.Bar{}
	for _, b := range bars {
		if b.BarIndex >= s.CurrentBarIndex && s.CurrentStage == dom.StageOpen {
			continue
		}
		if _, err := time.Parse(time.DateOnly, b.TradeDate); err != nil {
			continue
		}
		dates = append(dates, b.TradeDate)
		lookup[b.TradeDate] = b
	}
	codes := []string{s.Symbol}
	if len(s.Symbol) == 6 {
		codes = []string{s.Symbol + ".SH", s.Symbol + ".SZ", s.Symbol + ".BJ"}
	}
	rows, err := db.QueryContext(ctx, `
 with chosen as (
 select distinct on(dataset,trade_date) id,dataset,trade_date,withdrawn
 from market_ingest.daily_revision where source='daoshare' and trade_date=any($1::date[])
 and dataset in ('daily','daily_basic','moneyflow_dc','bak_daily','margin_detail','cyq_perf')
 and observed_at<=$2 and visible_at<((trade_date+1)::timestamp at time zone 'Asia/Shanghai')
 order by dataset,trade_date,visible_at desc,id desc
 ), byday as (
 select trade_date,object_code,jsonb_object_agg(dataset,payload) as v from chosen c
 join market_ingest.daily_revision_row r on r.revision_id=c.id and r.object_code=any($3)
 where not withdrawn group by trade_date,object_code
 ), vals as (
 select trade_date, v->'daily' as price,v->'daily'->'pre_close' pre_close,
 v->'daily_basic'->'turnover_rate' turnover_rate,v->'daily_basic'->'turnover_rate_f' turnover,
 v->'daily_basic'->'pe_ttm' pe_ttm,v->'daily_basic'->'pe_ttm' pe,v->'daily_basic'->'pb' pb,
 v->'daily_basic'->'ps_ttm' ps_ttm,v->'daily_basic'->'dv_ratio' dv_ratio,
 (v->'daily_basic'->>'total_mv')::numeric*10000 market_cap,(v->'daily_basic'->>'circ_mv')::numeric*10000 float_market_cap,
 v->'cyq_perf'->'winner_rate' winner,v->'cyq_perf'->'cost_15pct' c15,v->'cyq_perf'->'cost_50pct' c50,v->'cyq_perf'->'cost_85pct' c85,
 (v->'margin_detail'->>'rzmre')::numeric-(v->'margin_detail'->>'rzche')::numeric margin,v->'margin_detail'->'rzye' balance,
 (v->'moneyflow_dc'->>'buy_elg_amount')::numeric*10000 elg,(v->'moneyflow_dc'->>'buy_lg_amount')::numeric*10000 lg,
 (v->'moneyflow_dc'->>'buy_md_amount')::numeric*10000 md,(v->'moneyflow_dc'->>'buy_sm_amount')::numeric*10000 sm,
 (v->'moneyflow_dc'->>'net_amount')::numeric*10000 net_amount,v->'moneyflow_dc'->'net_amount_rate' net_amount_rate,
 (v->'bak_daily'->>'buying')::numeric*100 outer_volume,(v->'bak_daily'->>'selling')::numeric*100 inner_volume,
 (v->'bak_daily'->>'buying')::numeric*100 buy,(v->'bak_daily'->>'selling')::numeric*100 sell
 from byday where v ? 'daily'
 )
 select trade_date::text,price,(select coalesce(jsonb_object_agg(key,value),'{}') from jsonb_each(to_jsonb(vals)) where key=any($4) and jsonb_typeof(value)='number') from vals`, pq.Array(dates), s.CreatedAt, pq.Array(codes), pq.Array(keys))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var day string
		var raw, price []byte
		if err := rows.Scan(&day, &price, &raw); err != nil {
			return nil, err
		}
		b := lookup[day]
		var p struct{ Open, High, Low, Close float64 }
		if json.Unmarshal(price, &p) != nil || b.Close <= 0 || p.Close != b.Close || p.Open != b.Open || p.High != b.High || p.Low != b.Low {
			continue
		}
		vals := map[string]float64{}
		if err := json.Unmarshal(raw, &vals); err != nil {
			return nil, err
		}
		result[b.BarIndex] = vals
	}
	return result, rows.Err()
}
