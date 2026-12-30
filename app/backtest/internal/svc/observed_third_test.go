package svc

import (
	"database/sql"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	"github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"github.com/agoXQ/QuantLab/app/backtest/infrastructure/strategy"
	domain "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	ingest "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"golang.org/x/text/encoding/simplifiedchinese"
)

// This optional test separates original decision-time availability from
// arithmetic using observations obtained later. It never changes revisions.
func TestObservedThird(t *testing.T) {
	dsn := os.Getenv("QL35_SAMPLE")
	if dsn == "" {
		t.Skip("isolated DaoShare sample required")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	ctx := t.Context()
	tx, e := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	_, e = tx.Exec(`create temp table trading_calendar as select distinct trade_date,true is_open from market_ingest.daily_revision where dataset='daily';
 create temp table security as select distinct left(object_code,6) stock_code,case right(object_code,2) when 'SH' then 'SSE' when 'SZ' then 'SZSE' else 'BSE' end exchange,'STOCK'::text asset_type from market_ingest.daily_revision_row o join market_ingest.daily_revision r on o.revision_id=r.id where dataset='daily'`)
	if e != nil {
		t.Fatal(e)
	}
	id, e := ingest.LatestSnapshot(ctx, tx, "daoshare")
	if e != nil {
		t.Fatal(e)
	}
	sid := strconv.FormatInt(id, 10)
	_, svc := buildFormulaStackWithDailyFields(true)
	adapter := strategy.NewFormulaExecutor(svc, dataport.NewInMemory())
	raw, e := os.ReadFile("../../testdata/phase_three.txt")
	if e != nil {
		t.Fatal(e)
	}
	prices := map[string][]replaydata.CrossBar{}
	rows, e := tx.Query(`select object_code,trade_date::text,(payload->>'open')::float8,(payload->>'high')::float8,(payload->>'low')::float8,(payload->>'close')::float8,(payload->>'vol')::float8*100,(payload->>'amount')::float8*1000
 from market_ingest.daily_revision_row o join market_ingest.daily_revision r on r.id=o.revision_id where dataset='daily' and (object_code in ('300750.SZ','603360.SH','000617.SZ') or object_code in (select payload->>'con_code' from market_ingest.daily_revision_row m join market_ingest.daily_revision d on m.revision_id=d.id where d.dataset='tdx_member' and d.trade_date='2026-12-25' and m.object_code='880585.TDX')) order by trade_date`)
	if e != nil {
		t.Fatal(e)
	}
	for rows.Next() {
		var c string
		var b replaydata.CrossBar
		if e := rows.Scan(&c, &b.Day, &b.Open, &b.High, &b.Low, &b.Close, &b.Volume, &b.Amount); e != nil {
			t.Fatal(e)
		}
		prices[c] = append(prices[c], b)
	}
	rows.Close()
	if e = rows.Err(); e != nil {
		t.Fatal(e)
	}
	observed := time.Now()
	daily := map[string]*domain.BlockDay{}
	for _, date := range []string{"2025-03-28", "2026-11-30", "2026-12-25"} {
		pts := []ingest.BlockPoint{{Date: date, Cutoff: observed}}
		obs, e := ingest.BlockObservations(ctx, tx, id, pts, []string{"tdx_index", "tdx_member", "tdx_daily", "index_daily", "index_daily_major", "index_weight"}, []string{"300750.SZ", "000592.SZ"}, true, []string{"风沙治理"})
		if e != nil {
			t.Fatal(e)
		}
		widths, e := ingest.MarketObservations(ctx, tx, id, pts, false, false, true)
		if e != nil {
			t.Fatal(e)
		}
		daily[date], e = dataport.DecodeBlockDay(append(obs, widths...), map[string]string{"300750": "300750.SZ", "000592": "000592.SZ"})
		if e != nil {
			t.Fatal(e)
		}
	}
	expected := map[string]float64{"DYBLOCK": 8, "FGBKZSCODE": 6, "FGBLOCK": 121, "FGBLOCKNUM": 14, "GNBKZSCODE": 6, "GNBLOCK": 126, "GNBLOCKNUM": 14, "HYBLOCK": 8, "HYZSCODE": 6, "HYSJL": 2.48, "HYSYL": 50.69, "ADVANCE": 1, "DECLINE": 10, "INDEXA": 304665018741.56, "INDEXADV": 88, "MAINZSHQ": 2189.3339, "ZSBLOCK": 25, "ZSBLOCKNUM": 3, "BLOCKSETNUM": 11, "HORCALC": 65.86, "INBLOCK": 1, "INSORT": 5, "INSUM": 69.2485, "GETNAMEOFCODE": 6, "STKNAME": 6, "NAMEINCLUDE": 1, "NAMELIKE": 1, "SPLIT": 0.055, "SPLITBARS": 0, "MAINBUSINESS": 20}
	// Rebuild the seven name/disclosure oracles from the original fields
	// without using the normalizer, display formatter or replay selectors.
	var current, segment string
	var cash float64
	var age int
	if err := tx.QueryRow(`select payload->>'name' from market_ingest.daily_revision r join market_ingest.daily_revision_row o on r.id=o.revision_id where dataset='namechange' and object_code='603360.SH' and trade_date<='2026-12-25' and (payload->>'start_date')::date<='2026-12-25' and not withdrawn order by trade_date desc,id desc limit 1`).Scan(&current); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(`select string_agg(distinct seg->>'bz_item','、' order by seg->>'bz_item') from market_ingest.daily_revision r join market_ingest.daily_revision_row o on o.revision_id=r.id cross join lateral jsonb_array_elements(payload->'segments') seg where r.dataset='fina_mainbz/300750.SZ' and trade_date='2026-06-30' and seg->>'segment_type'='I' and seg->>'update_flag'='0' and (payload->>'actual_date')::date<'2026-12-25' and not withdrawn`).Scan(&segment); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(`select (payload->>'cash_div_tax')::numeric,(select count(*) from market_ingest.session s where s.source=r.source and s.is_open and s.trade_date>r.trade_date and s.trade_date<='2026-12-25') from market_ingest.daily_revision r join market_ingest.daily_revision_row o on o.revision_id=r.id where dataset='dividend' and object_code='000617.SZ' and trade_date<='2026-12-25' and payload->>'div_proc'='实施' and (payload->>'cash_div_tax')::numeric>0 and not withdrawn order by trade_date desc limit 1`).Scan(&cash, &age); err != nil {
		t.Fatal(err)
	}
	size := func(name string) float64 {
		encoded, err := simplifiedchinese.GBK.NewEncoder().String(name)
		if err != nil {
			t.Fatal(err)
		}
		return float64(len(encoded))
	}
	if !strings.HasPrefix(current, "ST") || !strings.Contains(current, "百傲") || size(current) != expected["STKNAME"] || size(current) != expected["GETNAMEOFCODE"] || size(segment) != expected["MAINBUSINESS"] || cash != expected["SPLIT"] || float64(age) != expected["SPLITBARS"] {
		t.Fatal("raw corporate evidence changed")
	}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		n, rest, _ := strings.Cut(line, " ")
		_, expr, _ := strings.Cut(rest, " ")
		want, ok := expected[n]
		if !ok {
			continue
		}
		t.Run(n, func(t *testing.T) {
			day, code := "2026-12-25", "300750.SZ"
			name := false
			switch n {
			case "HYBLOCK", "HYZSCODE", "HYSJL", "HYSYL":
				day = "2025-03-28"
			case "INDEXADV", "ZSBLOCK", "ZSBLOCKNUM":
				day = "2026-11-30"
			case "ADVANCE", "DECLINE":
				code = "880585.TDX"
			case "INSORT", "INSUM", "INBLOCK", "BLOCKSETNUM", "HORCALC":
				code = "000592.SZ"
				expr = strings.ReplaceAll(expr, "储能", "风沙治理")
			case "SPLIT", "SPLITBARS":
				code = "000617.SZ"
			case "STKNAME", "NAMELIKE", "NAMEINCLUDE", "GETNAMEOFCODE":
				name = true
				code = "603360.SH"
				expr = strings.NewReplacer("宁德", "ST", "时代", "百傲", "0,'300750'", "1,'603360'").Replace(expr)
			}
			bare := strings.Split(code, ".")[0]
			if strings.HasSuffix(code, ".TDX") {
				bare = code
			}
			j := phaseJob(expr, "sample", sid, day)
			j.Universe = []string{bare}
			report, why, e := PrepareSnapshot(ctx, tx, j, "none")
			if e != nil {
				t.Fatal(e)
			}
			if n == "MAINBUSINESS" && os.Getenv("QL_RECHECKED") == "1" {
				// Rebuild the decision for every available quote after the dated
				// report. These are independent sessions, not a continuous calendar.
				var published string
				var before int64
				if err := tx.QueryRow(`select payload->>'actual_date',r.id-1 from market_ingest.daily_revision r join market_ingest.daily_revision_row o on r.id=o.revision_id where r.dataset='fina_mainbz/300750.SZ' and trade_date='2026-06-30' and visible_at<observed_at`).Scan(&published, &before); err != nil {
					t.Fatal(err)
				}
				old := phaseJob(expr, "sample", strconv.FormatInt(before, 10), day)
				if _, why, e := PrepareSnapshot(ctx, tx, old, "none"); e != nil || why != "DISCLOSURE_GAP" {
					t.Fatalf("old frontier changed %s %v", why, e)
				}
				checked := 0
				for _, b := range prices[code] {
					if b.Day < published || b.Day > day {
						continue
					}
					sample := phaseJob(expr, "sample", sid, b.Day)
					if _, why, e := PrepareSnapshot(ctx, tx, sample, "none"); e != nil || why != "" || len(sample.Config.ReplayData.Disclosures) != 0 {
						t.Fatalf("unavailable %s %v", why, e)
					}
					bars := []marketdata.Bar{{StockCode: bare, TradeDate: sample.Range.End, Open: b.Open, High: b.High, Low: b.Low, Close: b.Close, Volume: int64(b.Volume), Amount: b.Amount}}
					out, e := adapter.Execute(replaydata.With(ctx, sample.Config.ReplayData), executor.Request{Archived: true, Formula: expr, Universe: sample.Universe, FormulaProfile: sample.FormulaProfile, AsOfDate: sample.Range.End, DataVersion: "sample", DailySnapshotID: sid, IndicatorRevision: "0", LookbackBars: 1, Bars: map[string][]marketdata.Bar{bare: bars}})
					if e != nil || len(out.Signals) != 1 || out.Signals[0].Score != want {
						t.Fatalf("rechecked disclosure mismatch %v", e)
					}
					runDailyOrders(t, expr, bars, adapter, sample.Config.ReplayData, 0, 1)
					checked++
				}
				if checked == 0 {
					t.Fatal("no dated quotes")
				}
				t.Logf("disclosure sessions=%d", checked)
				name = true
			}
			if name != (why == "") {
				t.Fatalf("unexpected direct eligibility %s", why)
			}
			var bars []marketdata.Bar
			if strings.HasSuffix(code, ".TDX") {
				quote := daily[day].Quotes[code]
				bars = []marketdata.Bar{{TradeDate: j.Range.End, Close: quote["close"], Open: quote["open"], High: quote["high"], Low: quote["low"], Volume: int64(quote["vol"] * 100)}}
			} else {
				for _, b := range prices[code] {
					if b.Day == day {
						bars = append(bars, marketdata.Bar{TradeDate: j.Range.End, Open: b.Open, High: b.High, Low: b.Low, Close: b.Close, Volume: int64(b.Volume), Amount: b.Amount})
					}
				}
			}
			if len(bars) != 1 {
				t.Fatal("missing price")
			}
			bars[0].StockCode = bare
			if name {
				runDailyOrders(t, expr, bars, adapter, j.Config.ReplayData, 0, 1)
			}
			if !name {
				strict := *j
				strict.Config.ResearchIndex = true
				if _, deny, e := PrepareSnapshot(ctx, tx, &strict, "none"); e != nil || deny == "" || strict.Config.ReplayData != nil {
					t.Fatalf("research changed visibility: %s %v", deny, e)
				}
				research := *j
				research.Config.ResearchIndex = true
				_, reason, err := legacySnapshot(ctx, tx, &research, "none")
				if err != nil {
					t.Fatal(err)
				}
				if n == "SPLIT" || n == "SPLITBARS" || n == "MAINBUSINESS" {
					if reason != "" {
						t.Fatalf("missing dated disclosure research evidence %s", reason)
					}
					proof := research.Config.ReplayData.Disclosures
					if len(proof) != 1 || proof[0].Decision != day || proof[0].Symbol != code || proof[0].Published >= day || !proof[0].Visible.After(j.Range.End) || proof[0].Revision > id {
						t.Fatal(proof)
					}
					out, e := adapter.Execute(replaydata.With(ctx, research.Config.ReplayData), executor.Request{Archived: true, Formula: expr, Universe: research.Universe, FormulaProfile: research.FormulaProfile, AsOfDate: research.Range.End, DataVersion: "sample", DailySnapshotID: sid, IndicatorRevision: "0", LookbackBars: 1, Bars: map[string][]marketdata.Bar{bare: bars}})
					if e != nil || len(out.Signals) != 1 || out.Signals[0].Score != want {
						t.Fatalf("research replay %+v %v", out, e)
					}
					runDailyOrders(t, expr, bars, adapter, research.Config.ReplayData, 0, 1)
					t.Logf("research=%g", out.Signals[0].Score)
					// Exercise a new withdrawal without modifying published source rows.
					if _, e = tx.Exec("savepoint proof"); e != nil {
						t.Fatal(e)
					}
					if _, e = tx.Exec(`insert into market_ingest.daily_revision(id,source,dataset,trade_date,field_version,visible_at,observed_at,row_count,fingerprint,withdrawn,revision_scope) overriding system value
 select $1,source,dataset,trade_date,field_version,now(),now(),0,fingerprint,true,revision_scope from market_ingest.daily_revision where id=$2`, id+10000000, proof[0].Revision); e != nil {
						t.Fatal(e)
					}
					withdrawn := research
					withdrawn.DailySnapshotID = strconv.FormatInt(id+10000000, 10)
					if _, why, e := legacySnapshot(ctx, tx, &withdrawn, "none"); e != nil || why == "" {
						t.Fatalf("withdrawal accepted %s %v", why, e)
					}
					pinned := research
					if _, why, e := legacySnapshot(ctx, tx, &pinned, "none"); e != nil || why != "" || pinned.Config.ReplayData.Disclosures[0] != proof[0] {
						t.Fatalf("pinned changed %s %v", why, e)
					}
					if _, e = tx.Exec("rollback to savepoint proof"); e != nil {
						t.Fatal(e)
					}
				} else if reason == "" {
					t.Fatal("accepted unproven publication")
				} else {
					found := false
					for _, issue := range report.Issues {
						if issue.Function == n && strings.HasPrefix(issue.Reason, "LATE_PUBLICATION:") && strings.HasSuffix(issue.Reason, ":"+day) {
							found = true
							t.Log(issue.Reason)
						}
					}
					if !found {
						t.Fatalf("missing late publication detail %s %v", day, report.Issues)
					}
				}
			}
			x := &replaydata.Extended{Blocks: daily}
			snap := &replaydata.Snapshot{Extended: x, Cross: prices}
			if name {
				snap = j.Config.ReplayData
				why = "visible"
			}
			if n == "SPLIT" || n == "SPLITBARS" {
				var amount float64
				e = tx.QueryRow(`select (payload->>'cash_per_share')::float8 from market_ingest.daily_revision r join market_ingest.daily_revision_row o on r.id=o.revision_id where dataset='dividend' and trade_date=$1 and object_code=$2`, day, code).Scan(&amount)
				if e != nil {
					t.Fatal(e)
				}
				// Single event fixture for formula arithmetic only. The direct check above
				// must still reject this event because it was collected after the ex-date.
				x.Events = &replaydata.Distributions{Aliases: map[string]string{bare: code}, EventStart: day, AnchorCutoff: observed, Calendar: map[string][]domain.CompanySession{day: {{Open: true}}}, Events: map[string][]domain.DividendRevision{day: {{Entitlements: map[string]domain.Dividend{code: {Cash: amount}}}}}}
			}
			if n == "MAINBUSINESS" && !name {
				p := dataport.NewPublishedReader(tx)
				d := observed.In(time.FixedZone("Asia/Shanghai", 8*3600))
				key := domain.CompanyPoint{Code: bare, Day: d}
				result, e := p.LoadCompanyData(domain.WithDailySnapshot(ctx, sid), d, domain.CompanyQuery{Reports: true, Points: []domain.CompanyPoint{key}})
				if e != nil {
					t.Fatal(e)
				}
				x.Reports = map[string]map[string]string{day: {bare: result.Reports[key]}}
			}
			for k := 0; k < 2; k++ {
				out, e := adapter.Execute(replaydata.With(ctx, snap), executor.Request{Archived: true, Formula: expr, Universe: j.Universe, FormulaProfile: j.FormulaProfile, AsOfDate: j.Range.End, DataVersion: "sample", DailySnapshotID: sid, IndicatorRevision: "0", LookbackBars: 20, Bars: map[string][]marketdata.Bar{bare: bars}})
				if e != nil || len(out.Signals) != 1 || math.IsNaN(out.Signals[0].Score) || math.Abs(out.Signals[0].Score-want) > math.Max(1e-8, math.Abs(want)*1e-12) {
					t.Fatalf("want %g got %+v %v", want, out, e)
				}
				if k == 0 {
					t.Logf("direct=%s day=%s code=%s expr=%s value=%g", why, day, code, expr, out.Signals[0].Score)
				}
			}
		})
	}
}
