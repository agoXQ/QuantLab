package svc

import (
	"context"
	"encoding/json"
	"math"
	"slices"
	"strings"
	"time"

	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	ingest "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"github.com/lib/pq"
)

type column struct {
	key, field string
	scale      float64
}

func freezeInputs(ctx context.Context, db snapshotReader, j *job.BacktestJob, data *replaydata.Snapshot, fields []string, required int, frontier int64) (string, error) {
	columns := map[string][]column{}
	var totals []string
	for _, f := range fields {
		name, ok := strings.CutPrefix(f, "snapshot:")
		if !ok {
			continue
		}
		family, arg, _ := strings.Cut(name, ":")
		switch family {
		case "extended":
			continue
		case "CALCSTOCKINDEX":
			if data.Indicators == nil {
				return "INDICATOR_VERSION_REQUIRED", nil
			}
		case "TOTALHQINFO":
			totals = append(totals, arg)
		case "INDUSTRY_AVG", "INDUSTRY_RANK", "LEVEL1HYBLOCK", "MOREHYBLOCK":
			columns["index_member_all"] = append(columns["index_member_all"], column{field: family})
		case "ADVANCE_RATIO":
			columns["daily"] = append(columns["daily"], column{"pre_close", "pre_close", 1}, column{"close", "raw_close", 1})
		case "LIMIT_UP_COUNT":
			columns["stk_limit"] = append(columns["stk_limit"], column{"up_limit", "upper", 1})
			columns["daily"] = append(columns["daily"], column{"close", "raw_close", 1})
		case "DIVFACTOR":
			if arg != "0" || data.Adjustment != "none" {
				columns["adj_factor"] = []column{{"adj_factor", "factor", 1}}
			}
		default:
			ds, key, scale, ok := dataport.ReplayDailyColumn(name)
			if !ok {
				return "UNKNOWN_FIELD", nil
			}
			columns[ds] = append(columns[ds], column{key, name, scale})
		}
	}
	if len(columns)+len(totals) == 0 {
		return "", nil
	}
	if frontier <= 0 {
		return "DAILY_SNAPSHOT_REQUIRED", nil
	}
	prior := max(0, required-1)
	if len(data.HistoryStart) > 0 {
		prior = data.Warmup
	}
	start, end := j.Range.Start.Format(time.DateOnly), j.Range.End.Format(time.DateOnly)
	rows, err := db.QueryContext(ctx, `select trade_date::text from trading_calendar where is_open and trade_date between coalesce((select min(d) from (select trade_date d from trading_calendar where is_open and trade_date<$1 order by trade_date desc limit $3) p),$1::date) and $2 order by trade_date`, start, end, prior)
	if err != nil {
		return "", err
	}
	var days []string
	for rows.Next() {
		var day string
		if e := rows.Scan(&day); e != nil {
			rows.Close()
			return "", e
		}
		days = append(days, day)
	}
	rows.Close()
	if rows.Err() != nil {
		return "", rows.Err()
	}
	if len(days) == 0 {
		return "CALENDAR_GAP", nil
	}
	if len(totals) > 0 {
		why, e := freezeTotals(ctx, db, data, frontier, days, totals, j.DataVersion)
		if e != nil || why != "" {
			return why, e
		}
	}
	if len(columns) == 0 {
		return "", nil
	}
	datasets := []string{}
	for ds := range columns {
		datasets = append(datasets, ds)
	}
	slices.Sort(datasets)
	// Select the winning revision before testing withdrawal and field presence.
	// One row per active symbol / day / dataset, even for a missing revision.
	rows, err = db.QueryContext(ctx, `
 with target as materialized (
 select b.stock_code,b.trade_date,b.stock_code||'.'||case s.exchange when 'SZSE' then 'SZ' when 'SSE' then 'SH' when 'BSE' then 'BJ' end symbol
 from market_bar b join security s using(stock_code)
 where b.stock_code=any($1) and b.trade_date=any($2::date[]) and b.data_version=$3 and b.period='day' and b.volume>0 and s.asset_type='STOCK'),
 revisions as materialized (
 select d,ds,r.id,(r.withdrawn or r.revision_scope is distinct from 'full') withdrawn from unnest($2::date[]) d cross join unnest($4::text[]) ds
 left join lateral(select id,withdrawn,revision_scope from market_ingest.daily_revision where source='daoshare'
 and dataset=ds and id<=$5 and (trade_date=d or (ds='index_member_all' and trade_date<=d))
 and visible_at<((d+1)::timestamp at time zone 'Asia/Shanghai')
 order by trade_date desc,visible_at desc,id desc limit 1) r on true)
 select t.stock_code,t.trade_date::text,r.ds,coalesce(r.id,0),o.payload
 from target t join revisions r on r.d=t.trade_date left join market_ingest.daily_revision_row o
 on o.revision_id=r.id and not r.withdrawn and o.object_code=t.symbol
 and (r.ds!='index_member_all' or ((o.payload->>'in_date')::date<=r.d and coalesce((o.payload->>'out_date')::date,'infinity')>r.d))
 order by 1,2,3`, pq.Array(j.Universe), pq.Array(days), j.DataVersion, pq.Array(datasets), frontier)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	data.Daily = map[string]map[string]*replaydata.Observation{}
	for rows.Next() {
		var code, day, ds string
		var id int64
		var raw []byte
		if e := rows.Scan(&code, &day, &ds, &id, &raw); e != nil {
			return "", e
		}
		if data.Daily[code] == nil {
			data.Daily[code] = map[string]*replaydata.Observation{}
		}
		x := data.Daily[code][day]
		if x == nil {
			x = &replaydata.Observation{Values: map[string]float64{}, Revisions: map[string]int64{}}
			data.Daily[code][day] = x
		}
		var payload map[string]json.RawMessage
		if x.Revisions[ds] != 0 || json.Unmarshal(raw, &payload) != nil {
			return "FIELD_GAP:" + ds + ":" + code + ":" + day, nil
		}
		x.Revisions[ds] = id
		for _, col := range columns[ds] {
			if ds == "index_member_all" {
				if !readIndustry(x, payload, col.field) {
					return "INDUSTRY_GAP", nil
				}
				continue
			}
			var value *float64
			if json.Unmarshal(payload[col.key], &value) != nil || value == nil || math.IsInf(*value*col.scale, 0) || *value < 0 || (*value == 0 && ds != "daily_basic") {
				return "FIELD_GAP:" + ds + "." + col.key + ":" + code + ":" + day, nil
			}
			x.Values[col.field] = *value * col.scale
		}
	}
	if rows.Err() != nil {
		return "", rows.Err()
	}
	if len(data.Daily) == 0 {
		return "FIELD_GAP", nil
	}
	return "", nil
}

func readIndustry(x *replaydata.Observation, p map[string]json.RawMessage, f string) bool {
	key, dst := "l1_code", &x.Industry
	switch f {
	case "LEVEL1HYBLOCK":
		key, dst = "l1_name", &x.Level1
	case "MOREHYBLOCK":
		key, dst = "l3_name", &x.Level3
	}
	return json.Unmarshal(p[key], dst) == nil && *dst != ""
}

func freezeTotals(ctx context.Context, db snapshotReader, data *replaydata.Snapshot, frontier int64, days, fields []string, version string) (string, error) {
	data.Market = map[string]map[string]float64{}
	// Verify the previous trading session too. A nonempty partial batch
	// would otherwise silently undercount yesterday's advancing securities.
	for len(days) > 0 {
		batch := days[:min(len(days), 16)]
		days = days[len(batch):]
		previous := slices.Contains(fields, "5")
		var complete bool
		err := db.QueryRowContext(ctx, `with requested as (select unnest($1::date[]) d),
 needed as materialized (select d from requested union select (select max(trade_date) from trading_calendar where is_open and trade_date<r.d) from requested r where $4),
 rev as materialized (select d,r.id from needed left join lateral(
 select id,withdrawn,revision_scope from market_ingest.daily_revision where source='daoshare' and dataset='daily' and trade_date=d and id<=$2 and visible_at<((d+1)::timestamp at time zone 'Asia/Shanghai') order by visible_at desc,id desc limit 1
 ) r on not r.withdrawn and r.revision_scope='full'),
 published as (select d,object_code from rev join market_ingest.daily_revision_row on revision_id=id where object_code ~ '^((60|68)[0-9]{4}\.SH|(00|30)[0-9]{4}\.SZ|[0-9]{6}\.BJ)$' and (payload->>'vol')::numeric>0 and (payload->>'close')::numeric>0),
 expected as (select d,stock_code||'.'||case exchange when 'SSE' then 'SH' when 'BSE' then 'BJ' when 'SZSE' then 'SZ' end object_code from security join market_bar using(stock_code) join needed on trade_date=d where data_version=$3 and period='day' and volume>0 and asset_type='STOCK')
 select count(distinct p.d)=(select count(*) from needed) and count(*)=count(p.object_code) and count(*)=count(e.object_code) and count(*)=count(distinct (p.d,p.object_code)) from published p full join expected e using(d,object_code)`, pq.Array(batch), frontier, version, previous).Scan(&complete)
		if err != nil {
			return "", err
		}
		if !complete {
			return "MARKET_SAMPLE_GAP", nil
		}
		var points []ingest.BlockPoint
		for _, d := range batch {
			day, _ := time.Parse(time.DateOnly, d)
			points = append(points, ingest.BlockPoint{Date: d, Cutoff: ingest.VisibilityCutoff(day)})
			data.Market[d] = map[string]float64{}
		}
		observations, e := ingest.MarketObservations(ctx, db, frontier, points, slices.Contains(fields, "3") || slices.Contains(fields, "4"), previous, false)
		if e != nil {
			return "", e
		}
		for _, o := range observations {
			values := data.Market[o.Date]
			var nums map[string]*float64
			if err := json.Unmarshal(o.Payload, &nums); err != nil {
				return "", err
			}
			for k, v := range nums {
				if v == nil {
					continue
				}
				if o.Dataset == "market_previous" {
					if k == "up" {
						values["previous"] = *v
					}
					continue
				}
				values[k] = *v
			}
		}
		for _, d := range batch {
			for _, f := range fields {
				if _, ok := data.Market[d][map[string]string{"1": "up", "2": "down", "3": "upper", "4": "lower", "5": "previous", "6": "amount"}[f]]; !ok {
					return "MARKET_FIELD_GAP", nil
				}
			}
		}
	}
	return "", nil
}
