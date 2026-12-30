package marketingest

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

// ChartUniverse uses traded stocks (or traded funds known to be ETFs) on
// the session itself. Margin eligibility is narrower than the stock universe:
// require participating exchanges, never every stock on an exchange.
func (s *Store) ChartUniverse(ctx context.Context, dataset string, day time.Time) ([]string, error) {
	prices := "daily"
	if dataset == "etf_share_size" {
		prices = "fund_daily"
	}
	rows, err := s.lock.QueryContext(ctx, `select p.ts_code from market_ingest.daily_price p
 where p.source=$1 and p.dataset=$2 and p.trade_date=$3 and
 -- Beijing Exchange margin lending opened on 2023-02-13.
 ($4<>'margin_detail' or p.trade_date>=date '2023-02-13' or p.ts_code not like '%.BJ') and
 ($2<>'fund_daily' or exists (select 1 from market_ingest.security_reference r
 where r.source=p.source and r.dataset='etf_basic' and r.ts_code=p.ts_code and r.list_date<=p.trade_date
 and right(r.ts_code,3) in ('.SH','.SZ')
 -- DaoShare etf_basic also contains Shenzhen 16xxxx and Shanghai 50xxxx
 -- listed funds (LOF, closed-end funds and REITs) outside etf_share_size.
 -- Preserve an explicit ETF classification if a new series is introduced.
 and (r.ts_code not like '16____.SZ' and r.ts_code not like '50____.SH'
      or (r.name ilike '%ETF%' and r.name not ilike '%LOF%' and r.name not like '%联接%'))))`, s.source, prices, day.Format(time.DateOnly), dataset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var codes []string
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			return nil, err
		}
		codes = append(codes, code)
	}
	return codes, rows.Err()
}

// RepairDataset also includes formula inputs which have independent daily
// publication schedules. Their audits are explicit so a delayed daily feed
// cannot stop the ordinary factor refresh.
func RepairDataset(dataset string) bool {
	return ChartDataset(dataset) || dataset == "daily_basic" || dataset == "stk_limit" || dataset == "adj_factor"
}
func ChartDataset(dataset string) bool {
	switch dataset {
	case "margin_detail", "cyq_perf", "bak_daily", "etf_share_size":
		return true
	}
	return false
}

func chartGap(dataset string, expected []string, got map[string]bool) string {
	if len(expected) == 0 {
		return "no applicable same-day reference"
	}
	missing := map[string]bool{}
	if dataset == "margin_detail" {
		markets := map[string]bool{}
		for code := range got {
			if _, market, ok := strings.Cut(code, "."); ok {
				markets[market] = true
			}
		}
		for _, code := range expected {
			_, market, ok := strings.Cut(code, ".")
			if ok && !markets[market] {
				missing[market] = true
			}
		}
	} else {
		for _, code := range expected {
			if !got[code] {
				missing[code] = true
			}
		}
	}
	if len(missing) == 0 {
		return ""
	}
	keys := make([]string, 0, len(missing))
	for code := range missing {
		keys = append(keys, code)
	}
	sort.Strings(keys)
	return fmt.Sprintf("missing %d: %s", len(keys), strings.Join(keys[:min(len(keys), 10)], ","))
}

// Only require both trade directions for traded securities. Providers may
// include suspended symbols as extra rows with no direction observations.
func chartValuesPresent(dataset string, row map[string]any) bool {
	switch dataset {
	case "daily_basic":
		for _, key := range []string{"total_share", "float_share", "circ_mv", "free_share"} {
			n, ok := row[key].(float64)
			if !ok || n < 0 {
				return false
			}
		}
		return true
	case "stk_limit":
		up, _ := row["up_limit"].(float64)
		down, _ := row["down_limit"].(float64)
		return up > 0 && down > 0 && up >= down
	case "adj_factor":
		n, _ := row["adj_factor"].(float64)
		return n > 0
	case "bak_daily":
		return row["buying"] != nil && row["selling"] != nil
	case "etf_share_size":
		return row["total_share"] != nil
	default:
		return true
	}
}

func (s *Store) CheckChartBatch(ctx context.Context, dataset string, day time.Time, rows []map[string]any) (string, error) {
	expected, err := s.ChartUniverse(ctx, dataset, day)
	if err != nil {
		return "", err
	}
	got := make(map[string]bool, len(rows))
	for _, row := range rows {
		code, _ := row["ts_code"].(string)
		if _, duplicate := got[code]; duplicate {
			return "duplicate observation: " + code, nil
		}
		got[code] = chartValuesPresent(dataset, row)
	}
	if gap := chartGap(dataset, expected, got); gap != "" {
		return gap, nil
	}
	// Never silently remove an existing same-day observation on a retry.
	payload, err := json.Marshal(rows)
	if err != nil {
		return "", err
	}
	var lost string
	err = s.lock.QueryRowContext(ctx, `with current_day as (
 select id,withdrawn from market_ingest.daily_revision where source=$1 and dataset=$2 and trade_date=$3
 order by visible_at desc,id desc limit 1
 ), incoming as materialized (select value->>'ts_code' code,value from jsonb_array_elements($4::jsonb))
 select coalesce((select o.object_code from current_day r join market_ingest.daily_revision_row o on o.revision_id=r.id
 left join incoming i on i.code=o.object_code
 where not r.withdrawn and (i.code is null or exists(
 select from jsonb_each(jsonb_strip_nulls(o.payload)) f where f.key=any($5::text[]) and (i.value->>f.key) is null
 )) limit 1),'')`, s.source, dataset, day.Format(time.DateOnly), string(payload), "{rzye,rzmre,rzche,cost_15pct,cost_50pct,cost_85pct,winner_rate,buying,selling,total_share,total_size,float_share,circ_mv,free_share,up_limit,down_limit,adj_factor}").Scan(&lost)
	if err != nil {
		return "", err
	}
	if lost != "" {
		return "previous observation missing: " + lost, nil
	}
	return "", nil
}

// ChartAudit describes a single revision, including historical batches whose
// checkpoints already say complete. OpenExisting holds the ingestion lock.
type ChartAudit struct {
	Source   string
	Dataset  string
	Date     string
	Revision int64
	Gap      string
}

func (s *Store) AuditChartDay(ctx context.Context, dataset string, day time.Time) (ChartAudit, error) {
	a := ChartAudit{Source: s.source, Dataset: dataset, Date: day.Format(time.DateOnly)}
	if !RepairDataset(dataset) {
		return a, fmt.Errorf("unsupported chart dataset %s", dataset)
	}
	var withdrawn bool
	var scope string
	err := s.lock.QueryRowContext(ctx, `select id,withdrawn,revision_scope from market_ingest.daily_revision
 where source=$1 and dataset=$2 and trade_date=$3 order by visible_at desc,id desc limit 1`, s.source, dataset, a.Date).Scan(&a.Revision, &withdrawn, &scope)
	if err != nil && err != sql.ErrNoRows {
		return a, err
	}
	if scope == "partial" {
		return a, fmt.Errorf("partial correction %d requires separate review", a.Revision)
	}
	if withdrawn {
		return a, fmt.Errorf("withdrawn revision %d requires separate review", a.Revision)
	}
	expected, err := s.ChartUniverse(ctx, dataset, day)
	if err != nil {
		return a, err
	}
	rows, err := s.lock.QueryContext(ctx, `select object_code,case when $2 in ('bak_daily','etf_share_size','daily_basic','stk_limit','adj_factor') then payload else null end from market_ingest.daily_revision_row where revision_id=$1`, a.Revision, dataset)
	if err != nil {
		return a, err
	}
	defer rows.Close()
	got := map[string]bool{}
	for rows.Next() {
		var code string
		var data []byte
		if err := rows.Scan(&code, &data); err != nil {
			return a, err
		}
		var row map[string]any
		if data != nil {
			if err := json.Unmarshal(data, &row); err != nil {
				return a, err
			}
		}
		got[code] = chartValuesPresent(dataset, row)
	}
	a.Gap = chartGap(dataset, expected, got)
	return a, rows.Err()
}

func (s *Store) ChartSession(ctx context.Context, day time.Time) (bool, error) {
	var open bool
	err := s.lock.QueryRowContext(ctx, "select is_open from market_ingest.session where source=$1 and trade_date=$2", s.source, day.Format(time.DateOnly)).Scan(&open)
	if err != nil {
		return false, fmt.Errorf("verify calendar at %s: %w", day.Format(time.DateOnly), err)
	}
	return open, nil
}
