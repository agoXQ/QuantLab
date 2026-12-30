package svc

import (
	"crypto/sha256"
	"database/sql"
	"fmt"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	provider "github.com/agoXQ/QuantLab/app/backtest/infrastructure/marketdata"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	"github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"github.com/agoXQ/QuantLab/app/backtest/infrastructure/strategy"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	ingest "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
)

// Only reviewed single-event batches. Re-fetch and hash the original
// implementation notice and the annual SZSE trading calendar before use.
type noticeCase struct {
	code, date, nextDay, record, end, publication string
	cash, stock                                   float64
	digest, fingerprint                           string
}

func TestPanelNotice(t *testing.T) {
	for _, tc := range []noticeCase{
		{"300521", "2025-02-10", "2025-02-11", "2025-02-07", "2024-09-30", "2025-01-23", 0.04, 0, "5ceae99bc235f4de9a59df531d9557391cef95f58ee5bb58abc4a9712642adca", "09a9f9af4656f3663db7250bca093912bf8c74f58ce18e84ab36fe4f9c631cce"},
		{"300976", "2025-03-14", "2025-03-17", "2025-03-13", "2024-09-30", "2025-03-06", 0.8, 0, "5d4fa53855ac8c9a8f11d18a11fd1d4eb621dcf727e4edac12d3a37a182c94fb", "11c8434cd336045ed3545e8771062fa3f354de6586bd26331114dbdcf5b89dbc"},
		{"002271", "2025-04-01", "2025-04-02", "2025-03-31", "2024-12-31", "2025-03-25", 0.925, 0, "7839635352000ab935a8817dd61b637d61c1b850ee470e604b3c5e64275763f8", "8a3065efafc81cabfdf8a8d98403a5348a08cb1a4527a6dc8315a66d957710d0"},
		{"300842", "2025-04-09", "2025-04-10", "2025-04-08", "2024-12-31", "2025-03-31", 0.3, 0, "75a67957dd192c2c4e8fad34876470fc64548ec6add60e045db43abfd7c43bc9", "189a3f3e6ffa75bb864ac5a056218404213e767ee78f670baaf295bacae3fec4"},
		{"000960", "2026-01-27", "2026-01-28", "2026-01-26", "2025-09-30", "2026-01-20", 0.11, 0, "b447f005c6ff38f674a49314023b9fd1cd12e88ac45d2ab8cd396d5d83e2212c", "b9d9592ac735f18dca72840dc7a2ac43ddfdf4b421d95fefcef05958bcb099d9"},
		{"300747", "2026-03-17", "2026-03-18", "2026-03-16", "2025-09-30", "2026-03-11", 0.032, 0, "52c734e130eebf9f1c6f41bb30225c9901212dc9551dfc776af6688409057a32", "cb20962a254a62e48430afb7e0804fd4bbc3bff11852d6231a3506d885345dac"},
		{"002937", "2024-01-02", "2024-01-03", "2023-12-29", "2023-09-30", "2023-12-25", .1, 0, "29578e348a37d25e37e17e11c41f5f35ca9ba136a9a803bbe8ada4488c0b01a7", "b1b87758ab3eb6d03d5f5055e95b2a9c334d50f640afa7ea7751562e3f961907"},
		{"002508", "2024-01-10", "2024-01-11", "2024-01-09", "2023-12-14", "2024-01-03", .5, 0, "96d2e7dcea440e26e44a67f40aed356b87b8053cb625ee518911021971a7d7c0", "1b2b4ac91e2a1ac26c9a71d5a7bd4eabbb5843cc5c07494891db0ef1585d7b77"},
		{"300708", "2024-02-28", "2024-02-29", "2024-02-27", "2023-12-31", "2024-02-21", .16, 0, "db03140ce6e29845e9f26bd1f3443a72604f5d044f01fd40ebacc2339184f574", "ffcba685f6fba8769cbc93b15e731bfa08297965c7e01a1b76894880a8fe850d"},
		{"301052", "2024-04-01", "2024-04-02", "2024-03-29", "2023-12-31", "2024-03-26", .0980816, .3467532, "db1f37c1abe88078870b7361873472c3dd2215bd6aee7f6157fd2bdc9dc2db0a", "1d75783fab1408aa8c938e01dcbefeca1c04ebc5bfc853f92de7636f8f9cf763"},
		{"002687", "2024-04-09", "2024-04-10", "2024-04-08", "2023-12-31", "2024-03-28", .2, .01, "ae3e3db56b2512479e7c98a32e6ae3ebf799ff87b2c443d04af75c2802d6bfb9", "826d751e12a0b906a33b3e36e3c3ffb077740befd4038874898375c6adfda4bc"},
		{"000661", "2024-04-18", "2024-04-19", "2024-04-17", "2023-12-31", "2024-04-12", 4.5, 0, "aedd8105c0824681744ef7a06cf6fa78b8f3351cec99bc983a67fbaf9b28d00f", "274c85b7b0ffd9f8c40f18049f64f54ada76775349c2c58807f84062c98857cf"},
	} {
		t.Run(tc.code, func(t *testing.T) { testNotice(t, tc) })
	}
}
func testNotice(t *testing.T, tc noticeCase) {
	key := "QL_NOTICE_" + tc.code
	if tc.code == "002937" {
		key = "QL39_ISSUER"
	} else if os.Getenv(key) == "" {
		t.Skip("issuer document required")
	}
	dsn := os.Getenv("QL39_NOTICE")
	if dsn == "" {
		t.Skip("isolated bars, archive and reviewed notices required")
	}
	calendarKey, calendarHash, calendarDay := "QL39_EXCHANGE", "2c9906bac2116f3bc6190f0d0a74e0be40f1e4307f71e34cc12007d411e88b13", "2023-12-26"
	switch tc.date[:4] {
	case "2025":
		calendarKey, calendarHash, calendarDay = "QL_NOTICE_CAL_2025", "1c5da711eadf27308c84f12b5908ef461fa9dc739d1476512da2754249c90c1f", "2024-12-23"
	case "2026":
		calendarKey, calendarHash, calendarDay = "QL_NOTICE_CAL_2026", "adfcdc1c285121a58ad3a55060a7125812d542cf9fdb92058aac1b1bc99c8243", "2025-12-22"
	}
	calendarTime, err := time.Parse(time.DateOnly, calendarDay)
	if err != nil {
		t.Fatal(err)
	}
	for key, digest := range map[string]string{
		key:         tc.digest,
		calendarKey: calendarHash,
	} {
		b, e := os.ReadFile(os.Getenv(key))
		if e != nil || fmt.Sprintf("%x", sha256.Sum256(b)) != digest {
			t.Fatal(key, "document mismatch", e)
		}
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
	_, e = tx.Exec(`create temp table trading_calendar as select d trade_date,true is_open from cal;
create temp table security as select code stock_code,exchange,'STOCK'::text asset_type from sec;
create temp view market_bar as select code stock_code,d trade_date,o open_price,h high_price,l low_price,c close_price,v volume,a amount,'day'::text period,'2026.06.18.135738'::text data_version from bars`)
	if e != nil {
		t.Fatal(e)
	}
	old, e := ingest.LatestSnapshot(ctx, tx, "daoshare")
	if e != nil {
		t.Fatal(e)
	}
	date, nextDay, code, dividend, fingerprint := tc.date, tc.nextDay, tc.code, tc.cash, tc.fingerprint
	published, e := time.Parse(time.DateOnly, tc.publication)
	if e != nil {
		t.Fatal(e)
	}
	co := "null"
	if tc.stock != 0 {
		co = strconv.FormatFloat(tc.stock, 'f', -1, 64)
	}
	payload := fmt.Sprintf(`{"ts_code":"%s.SZ","end_date":"%s","record_date":"%s","imp_ann_date":"%s","ex_date":"%s","div_proc":"实施","cash_per_share":%g,"stock_per_share":%g,"cash_div":%g,"cash_div_tax":%g,"stk_div":%g,"stk_bo_rate":null,"stk_co_rate":%s}`, code, tc.end, tc.record, tc.publication, strings.ReplaceAll(date, "-", ""), dividend, tc.stock, dividend, dividend, tc.stock, co)
	const version = "2026.06.18.135738"
	var b marketdata.Bar
	b.StockCode = code
	if e = tx.QueryRow("select d,o,h,l,c,v,a from bars where code=$1 and d=$2", code, date).Scan(&b.TradeDate, &b.Open, &b.High, &b.Low, &b.Close, &b.Volume, &b.Amount); e != nil {
		t.Fatal(e)
	}
	_, ev := buildFormulaStackWithDailyFields(true)
	adapter := strategy.NewFormulaExecutor(ev, dataport.NewInMemory())
	check := func(id int64, ready bool) {
		t.Helper()
		for expr, want := range map[string]float64{"SPLIT(0,1)": dividend, "SPLITBARS(0,1)": 0} {
			sid := strconv.FormatInt(id, 10)
			j := phaseJob(expr, version, sid, date)
			j.Universe = []string{code}
			_, why, e := PrepareSnapshot(ctx, tx, j, "none")
			if e != nil {
				t.Fatal(e)
			}
			if !ready {
				if why != "DIVIDEND_GAP" {
					t.Fatal("old frontier", why)
				}
				continue
			}
			if why != "" {
				t.Fatal("reviewed publication remains unavailable", why)
			}
			out, e := adapter.Execute(replaydata.With(ctx, j.Config.ReplayData), executor.Request{Archived: true, Formula: expr, Universe: j.Universe, FormulaProfile: j.FormulaProfile, AsOfDate: j.Range.End, DataVersion: version, DailySnapshotID: sid, IndicatorRevision: "0", LookbackBars: 1, Bars: map[string][]marketdata.Bar{code: {b}}})
			if e != nil || len(out.Signals) != 1 || out.Signals[0].StockCode != code || !(math.Abs(out.Signals[0].Score-want) < 1e-10) {
				t.Fatal(expr, out, e)
			}
			// The next open is for settlement only. Do not evaluate an
			// unverified second day's entitlement stream.
			var next marketdata.Bar
			next.StockCode = code
			if e = tx.QueryRow("select d,o,h,l,c,v,a from bars where code=$1 and d=$2", code, nextDay).Scan(&next.TradeDate, &next.Open, &next.High, &next.Low, &next.Close, &next.Volume, &next.Amount); e != nil {
				t.Fatal(e)
			}
			p := provider.NewInMemory()
			p.SetBars(code, []marketdata.Bar{b, next})
			result := runChainSnapshot(t, p, j.Universe, []time.Time{b.TradeDate, next.TradeDate}, expr, j.Config.ReplayData, vo.RebalanceMonthly)
			if len(result.Snapshots) != 2 || result.Report == nil {
				t.Fatal("missing settlement")
			}
			if want == 0 {
				if len(result.Orders) != 0 || len(result.Trades) != 0 || result.Snapshots[1].Cash != 1e6 {
					t.Fatal("unexpected order")
				}
			} else {
				if len(result.Orders) != 1 || len(result.Trades) != 1 {
					t.Fatal("unexpected orders", len(result.Orders), len(result.Trades))
				}
				tr := result.Trades[0]
				shares := int64(1e6/b.Close/100) * 100
				if os.Getenv("QL_CASH_PANEL") == "1" {
					for shares > 0 {
						gross := next.Open * 1.001 * float64(shares)
						if gross+max(5, gross*.0003) <= 1e6 {
							break
						}
						shares -= 100
					}
				}
				cost := next.Open * 1.001 * float64(shares)
				cash := 1e6 - cost - max(5, cost*.0003)
				if tr.Quantity != shares || tr.TradeTime.Format(time.DateOnly) != nextDay || math.Abs(tr.Price-next.Open*1.001) > 1e-9 || math.Abs(result.Snapshots[1].TotalAsset-cash-next.Close*float64(shares)) > 1e-6 {
					t.Fatal("ex-date settlement mismatch")
				}
			}
			t.Log(expr, want, len(result.Trades))
		}
	}
	check(old, false)
	// Bind each reviewed issuer notice and the applicable SZSE annual calendar to the
	// entire payload. Append only inside this rolled-back archive transaction.
	// Dates are public by local end of day. Query still requires the ex-date.
	proof := func() int64 {
		t.Helper()
		var next int64
		e := tx.QueryRow(`with batches as (
select r.*,o.ordinal,o.object_code,o.payload
from market_ingest.daily_revision r join market_ingest.daily_revision_row o on o.revision_id=r.id
where r.source='daoshare' and r.trade_date=$4
 and r.dataset in ('trade_cal','dividend')
 and r.revision_scope='full' and r.field_version=1 and not r.withdrawn and r.row_count=1 and o.ordinal=1
 and (select count(*) from market_ingest.daily_revision_row z where z.revision_id=r.id)=1
 and not exists(select from market_ingest.daily_revision h where h.source=r.source and h.trade_date=r.trade_date and h.dataset=r.dataset and h.id<>r.id)
 and ((r.dataset='trade_cal' and r.fingerprint='true' and o.object_code='' and o.payload='{"is_open":true}'::jsonb)
 or (r.dataset='dividend' and r.fingerprint=$5 and o.object_code=$6 and o.payload=$7::jsonb))
), headers as (
insert into market_ingest.daily_revision(id,source,dataset,trade_date,field_version,visible_at,observed_at,row_count,fingerprint,withdrawn,revision_scope) overriding system value
select $1::bigint+row_number() over(order by dataset),source,dataset,trade_date,field_version,
 case when dataset='trade_cal' then $2::timestamptz else $3::timestamptz end,
 clock_timestamp(),row_count,fingerprint,false,revision_scope from batches where (select count(*) from batches)=2
returning id,dataset
), copied as (
insert into market_ingest.daily_revision_row(revision_id,ordinal,object_code,payload)
select h.id,b.ordinal,b.object_code,b.payload from headers h join batches b using(dataset) returning revision_id
) select coalesce(max(revision_id),0) from copied`, old, ingest.VisibilityCutoff(calendarTime), ingest.VisibilityCutoff(published), date, fingerprint, code+".SZ", payload).Scan(&next)
		if e != nil {
			t.Fatal(e)
		}
		return next
	}
	// A second, uncovered row must invalidate the whole proposed proof.
	if _, e = tx.Exec("savepoint unverified"); e != nil {
		t.Fatal(e)
	}
	if _, e = tx.Exec(`
insert into market_ingest.daily_revision_row(revision_id,ordinal,object_code,payload)
select id,2,'unverified','{}'::jsonb from market_ingest.daily_revision
where source='daoshare' and dataset='dividend' and trade_date=$1`, date); e != nil {
		t.Fatal(e)
	}
	if proof() != 0 {
		t.Fatal("partial batch admitted")
	}
	if _, e = tx.Exec("rollback to unverified"); e != nil {
		t.Fatal(e)
	}
	next := proof()
	if next != old+2 {
		t.Fatal("unexpected archive input", next, old)
	}
	check(old+1, false)

	check(next, true)
	if proof() != 0 {
		t.Fatal("superseded batch copied")
	}
	// A later withdrawal cannot invalidate a historical as-of result.
	if _, e = tx.Exec(`insert into market_ingest.daily_revision(id,source,dataset,trade_date,field_version,visible_at,observed_at,row_count,fingerprint,withdrawn,revision_scope) overriding system value
select $1,source,dataset,trade_date,field_version,clock_timestamp(),clock_timestamp(),0,fingerprint,true,revision_scope
from market_ingest.daily_revision where id=$2 and dataset='dividend'`, next+1, old+1); e != nil {
		t.Fatal(e)
	}
	check(next+1, true)
	check(old, false)
}
