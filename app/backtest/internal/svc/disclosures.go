package svc

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	domain "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	ingest "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"github.com/lib/pq"
)

// Pick before filtering. A correction, withdrawal or incomplete latest period
// invalidates the proof and must never resurrect an older observation.
const disclosureSQL = `
with req as (
 select * from unnest($2::text[],$3::date[],$4::text[]) with ordinality as p(symbol,decision,kind,n)
)
select p.n,r.id,r.trade_date::text,r.observed_at,r.visible_at,r.fingerprint,o.payload,coalesce(cal.id,0),(select jsonb_agg(z.payload) from market_ingest.daily_revision_row z where z.revision_id=r.id)
from req p
cross join lateral (
 select * from market_ingest.daily_revision
 where source='daoshare' and id<=$1 and dataset=p.kind
 and trade_date<=p.decision
 order by trade_date desc,id desc limit 1
) r
join market_ingest.daily_revision_row o on o.revision_id=r.id and o.object_code=p.symbol
left join lateral (
 select c.id from market_ingest.daily_revision c
 join market_ingest.daily_revision_row a on a.revision_id=c.id
 where p.kind='dividend' and c.source='daoshare' and c.dataset='trade_cal'
 and c.trade_date=p.decision and c.id<=$1 and not c.withdrawn and c.row_count=1
 and c.revision_scope='full' and c.field_version=1 and a.payload='{"is_open":true}'::jsonb
 and not exists(select from market_ingest.daily_revision b where b.source=c.source and b.dataset=c.dataset and b.trade_date=c.trade_date and b.id<=$1 and b.id<>c.id)
) cal on true
where not r.withdrawn and r.revision_scope='full' and r.field_version=1
and r.fingerprint ~ '^[0-9a-f]{64}$'
and (p.kind<>'dividend' or (r.trade_date=p.decision and cal.id is not null))
and not exists(select from market_ingest.daily_revision b where b.source=r.source and b.dataset=r.dataset and b.trade_date=r.trade_date and b.id<=$1 and b.id<>r.id)
and (select count(*) from market_ingest.daily_revision_row z where z.revision_id=r.id)=r.row_count
and (select count(*) from market_ingest.daily_revision_row z where z.revision_id=r.id and z.object_code=p.symbol)=1
order by p.n`

func reconstructDisclosures(ctx context.Context, db snapshotReader, frontier int64, q domain.CompanyQuery, v *domain.CompanyData, s *replaydata.Snapshot) error {
	singleCode := true
	for _, pt := range q.Points {
		if pt.Code != q.Points[0].Code {
			singleCode = false
			break
		}
	}
	var points []domain.CompanyPoint
	var codes, days, kinds []string
	for _, pt := range q.Points {
		code := v.Aliases[pt.Code]
		if code == "" {
			code = pt.Code
		}
		day := pt.Day.Format(time.DateOnly)
		add := func(kind string) {
			points = append(points, pt)
			codes = append(codes, code)
			days = append(days, day)
			kinds = append(kinds, kind)
		}
		if q.Reports && v.Reports[pt] == "" {
			add("fina_mainbz/" + code)
		}
		// Only reconstruct a confirmed positive entitlement on its own ex-date.
		// No inferred absence on other dates, or across unrelated securities.
		if q.Events && len(v.Events[day]) == 0 && len(v.Calendar[day]) == 0 && singleCode {
			add("dividend")
		}
	}
	if len(points) == 0 {
		return nil
	}
	rows, err := db.QueryContext(ctx, disclosureSQL, frontier, pq.Array(codes), pq.Array(days), pq.Array(kinds))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var i int
		var p replaydata.DisclosureProof
		var raw, full []byte
		if err = rows.Scan(&i, &p.Revision, &p.Period, &p.Observed, &p.Visible, &p.Fingerprint, &raw, &p.CalendarRevision, &full); err != nil {
			return err
		}
		if !ingest.MatchesRevision(full, p.Fingerprint) {
			continue
		}
		i--
		pt := points[i]
		p.Symbol = codes[i]
		p.Decision = days[i]
		p.Dataset = strings.Split(kinds[i], "/")[0]
		if p.Dataset == "dividend" {
			event, when, ok := provedDividend(raw, p.Symbol, p.Decision)
			if !ok {
				continue
			}
			p.Published = when.Format(time.DateOnly)
			// Date-only announcements can first be used the following day.
			v.Calendar[p.Decision] = []domain.CompanySession{{Open: true, VisibleAt: pt.Day}}
			v.Events[p.Decision] = []domain.DividendRevision{{VisibleAt: when.AddDate(0, 0, 1), Entitlements: map[string]domain.Dividend{p.Symbol: event}}}
			if v.EventStart == "" || v.EventStart > p.Decision {
				v.EventStart = p.Decision
			}
		} else {
			display, published := provedBusiness(raw, p.Symbol, p.Period, p.Decision)
			if display == "" {
				continue
			}
			v.Reports[pt] = display
			p.Published = published
		}
		s.Disclosures = append(s.Disclosures, p)
	}
	return rows.Err()
}

func provedBusiness(raw []byte, code, period, day string) (string, string) {
	var x struct {
		Code     string `json:"ts_code"`
		Date     string `json:"actual_date"`
		Segments []struct {
			Code   string `json:"ts_code"`
			Period string `json:"end_date"`
			Flag   string `json:"update_flag"`
			Name   string `json:"bz_item"`
			Kind   string `json:"segment_type"`
		} `json:"segments"`
	}
	if json.Unmarshal(raw, &x) != nil || x.Code != code || x.Date <= period || x.Date >= day {
		return "", ""
	}
	if _, e := time.Parse(time.DateOnly, x.Date); e != nil {
		return "", ""
	}
	for _, a := range x.Segments {
		if a.Code != code || a.Period != strings.ReplaceAll(period, "-", "") || a.Flag != "0" || a.Name == "" || (a.Kind != "I" && a.Kind != "P" && a.Kind != "D") {
			return "", ""
		}
	}
	name, _ := dataport.MainBusinessDisplay(raw)
	return name, x.Date
}

func provedDividend(raw []byte, code, day string) (domain.Dividend, time.Time, bool) {
	var x struct {
		Code   string   `json:"ts_code"`
		Ex     string   `json:"ex_date"`
		Status string   `json:"div_proc"`
		Ann    string   `json:"imp_ann_date"`
		Record string   `json:"record_date"`
		Cash   *float64 `json:"cash_per_share"`
		Stock  *float64 `json:"stock_per_share"`
		Tax    *float64 `json:"cash_div_tax"`
		Shares *float64 `json:"stk_div"`
	}
	bad := domain.Dividend{}
	if json.Unmarshal(raw, &x) != nil || x.Code != code || x.Ex != strings.ReplaceAll(day, "-", "") || x.Status != "实施" || x.Cash == nil || x.Stock == nil || x.Tax == nil || x.Shares == nil || *x.Cash != *x.Tax || *x.Stock != *x.Shares || *x.Stock < 0 || *x.Cash < 0 || (*x.Stock == 0 && *x.Cash == 0) {
		return bad, time.Time{}, false
	}
	when, e := time.Parse(time.DateOnly, x.Ann)
	_, re := time.Parse(time.DateOnly, x.Record)
	return domain.Dividend{Cash: *x.Cash, Stock: *x.Stock}, when, e == nil && re == nil && x.Ann <= x.Record && x.Record < day
}
