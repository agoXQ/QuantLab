package svc

import (
	"database/sql"
	"math"
	"os"
	"sort"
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

// Reconcile late snapshots against raw membership joins, not against the
// evaluation library. These arithmetic checks never grant historical access.
func TestRawBoards(t *testing.T) {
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
	id, e := ingest.LatestSnapshot(ctx, tx, "daoshare")
	if e != nil {
		t.Fatal(e)
	}
	_, e = tx.Exec(`create temp table src as select dataset,trade_date::text d,object_code code,payload p from market_ingest.daily_revision r join market_ingest.daily_revision_row o on o.revision_id=r.id where source='daoshare' and id<=$1 and not withdrawn and (trade_date='2025-03-28' or trade_date>='2026-11-30') and dataset in ('tdx_index','tdx_member','tdx_daily','index_weight','daily','index_daily','index_daily_major')`, id)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = tx.Exec("create index on src(d,dataset,code); analyze src"); e != nil {
		t.Fatal(e)
	}
	input, e := os.ReadFile("../../testdata/phase_three.txt")
	if e != nil {
		t.Fatal(e)
	}
	expr := map[string]string{
		"TOTALHQINFO": "TOTALHQINFO(6)", "CALCSTOCKINDEX": "CALCSTOCKINDEX('300750.SZ','BOLL',1)",
		"INDEX_CLOSE": "INDEX_CLOSE('000300')", "SECURITY": "SECURITY('300750.SZ',CLOSE)",
		"ADVANCE_RATIO": "ADVANCE_RATIO()",
	}
	for _, line := range strings.Split(strings.TrimSpace(string(input)), "\n") {
		n, tail, _ := strings.Cut(line, " ")
		_, s, _ := strings.Cut(tail, " ")
		expr[n] = strings.ReplaceAll(s, "储能", "风沙治理")
	}
	rows, e := tx.Query(`select d,code,(p->>'close')::float8,(p->>'vol')::float8 from src where dataset='daily' and (code='300750.SZ' or code in (select p->>'con_code' from src where dataset='tdx_member' and code='880585.TDX')) order by d`)
	if e != nil {
		t.Fatal(e)
	}
	prices := map[string][]replaydata.CrossBar{}
	for rows.Next() {
		var code string
		var b replaydata.CrossBar
		var vol float64
		if e := rows.Scan(&b.Day, &code, &b.Close, &vol); e != nil {
			t.Fatal(e)
		}
		b.Volume = vol * 100
		prices[code] = append(prices[code], b)
	}
	rows.Close()
	if rows.Err() != nil {
		t.Fatal(rows.Err())
	}
	_, ev := buildFormulaStackWithDailyFields(true)
	adapter := strategy.NewFormulaExecutor(ev, dataport.NewInMemory())
	gb := func(x string) float64 {
		b, e := simplifiedchinese.GBK.NewEncoder().String(x)
		if e != nil {
			t.Fatal(e)
		}
		return float64(len(b))
	}
	seen := map[string]int{}
	for _, bar := range prices["300750.SZ"] {
		day := bar.Day
		if day != "2025-03-28" && day != "2026-11-30" && day < "2026-12-14" {
			continue
		}
		point := []ingest.BlockPoint{{Date: day, Cutoff: time.Now()}}
		obs, e := ingest.BlockObservations(ctx, tx, id, point, []string{"tdx_index", "tdx_member", "tdx_daily", "index_daily", "index_daily_major", "index_weight"}, []string{"300750.SZ", "000592.SZ"}, true, []string{"风沙治理"})
		if e != nil {
			t.Fatal(e)
		}
		market, e := ingest.MarketObservations(ctx, tx, id, point, false, false, true)
		if e != nil {
			t.Fatal(e)
		}
		b, e := dataport.DecodeBlockDay(append(obs, market...), map[string]string{"300750": "300750.SZ", "000592": "000592.SZ"})
		if e != nil {
			t.Fatal(e)
		}
		snap := &replaydata.Snapshot{Version: "sample", Extended: &replaydata.Extended{Blocks: map[string]*domain.BlockDay{day: b}}, Cross: map[string][]replaydata.CrossBar{}, Market: map[string]map[string]float64{day: b.Total}}
		for code, list := range prices {
			end := sort.Search(len(list), func(i int) bool { return list[i].Day > day })
			start := 0
			if day >= "2026-11-30" {
				start = sort.Search(end, func(i int) bool { return list[i].Day >= "2026-11-30" })
			}
			snap.Cross[code] = list[start:end:end]
		}
		check := func(name, code string, want float64) {
			t.Helper()
			date, _ := time.Parse(time.DateOnly, day)
			close := bar.Close
			volume := bar.Volume
			if code == "880585.TDX" {
				close = b.Quotes[code]["close"]
				volume = b.Quotes[code]["vol"] * 100
			} else if code == "000592" {
				p := snap.Cross[code+".SZ"]
				if len(p) == 0 || p[len(p)-1].Day != day {
					t.Fatal(day, code)
				}
				close = p[len(p)-1].Close
				volume = p[len(p)-1].Volume
			}
			out, err := adapter.Execute(replaydata.With(ctx, snap), executor.Request{Archived: true, Formula: expr[name], FormulaProfile: "tdx_daily_v1", Universe: []string{code}, AsOfDate: date, DataVersion: "sample", IndicatorRevision: "0", LookbackBars: 20, Bars: map[string][]marketdata.Bar{code: {{TradeDate: date, Close: close, Volume: int64(volume)}}}})
			if err != nil || len(out.Signals) != 1 || math.IsNaN(out.Signals[0].Score) || math.Abs(want-out.Signals[0].Score) > max(1e-8, math.Abs(want)*1e-12) {
				t.Errorf("%s %s want=%g got=%+v err=%v", day, name, want, out, err)
				return
			}
			seen[name]++
			t.Logf("raw %s %s %g", name, day, want)
		}
		number := func(q string) float64 {
			var v float64
			if e := tx.QueryRow(q, day).Scan(&v); e != nil {
				t.Fatal(day, q, e)
			}
			return v
		}
		if day == "2026-11-30" {
			names := map[string]string{"000300.SH": "沪深300", "399001.SZ": "深证成指", "399006.SZ": "创业板指", "000688.SH": "科创50", "899050.BJ": "北证50", "000905.SH": "中证500", "000852.SH": "中证1000"}
			var symbols string
			if e := tx.QueryRow(`select string_agg(code,',' order by code) from src where d=$1 and dataset='index_weight' and p->>'con_code'='300750.SZ'`, day).Scan(&symbols); e != nil {
				t.Fatal(e)
			}
			var labels []string
			for _, s := range strings.Split(symbols, ",") {
				labels = append(labels, names[s])
			}
			check("ZSBLOCK", "300750", gb(strings.Join(labels, ",")))
			check("ZSBLOCKNUM", "300750", float64(len(labels)))
			check("INDEXADV", "300750", number(`select count(*) from src m join src q on q.d=m.d and q.code=m.p->>'con_code' and q.dataset='daily' where m.d=$1 and m.dataset='index_weight' and m.code='399006.SZ' and (q.p->>'pct_chg')::numeric>0`))
			continue
		}
		groups, e := tx.Query(`select i.p->>'idx_type',string_agg(i.p->>'name',',' order by i.code),min(i.code),count(*) from src i join src m using(d,code) where i.d=$1 and i.dataset='tdx_index' and m.dataset='tdx_member' and m.p->>'con_code'='300750.SZ' group by 1`, day)
		if e != nil {
			t.Fatal(e)
		}
		type group struct {
			names, code string
			count       float64
		}
		kinds := map[string]group{}
		for groups.Next() {
			var k string
			var g group
			if e = groups.Scan(&k, &g.names, &g.code, &g.count); e != nil {
				t.Fatal(e)
			}
			kinds[k] = g
		}
		groups.Close()
		if groups.Err() != nil {
			t.Fatal(groups.Err())
		}
		if day == "2025-03-28" {
			g := kinds["行业板块"]
			if g.count != 1 {
				t.Fatal(g)
			}
			check("HYBLOCK", "300750", gb(g.names))
			check("HYZSCODE", "300750", gb(strings.Split(g.code, ".")[0]))
			for name, field := range map[string]string{"HYSYL": "pe", "HYSJL": "pb"} {
				var v float64
				if e = tx.QueryRow(`select (p->>$3)::float8 from src where d=$1 and dataset='tdx_daily' and code=$2`, day, g.code, field).Scan(&v); e != nil {
					t.Fatal(e)
				}
				check(name, "300750", v)
			}
			continue
		}
		g := kinds["地域板块"]
		if g.count == 0 {
			g = kinds["地区板块"]
		}
		check("DYBLOCK", "300750", gb(g.names))
		for prefix, kind := range map[string]string{"FG": "风格板块", "GN": "概念板块"} {
			g = kinds[kind]
			check(prefix+"BLOCK", "300750", gb(g.names))
			check(prefix+"BLOCKNUM", "300750", g.count)
			check(prefix+"BKZSCODE", "300750", gb(strings.Split(g.code, ".")[0]))
		}
		check("ADVANCE", "880585.TDX", number(`select p->>'up_num' from src where dataset='tdx_daily' and d=$1 and code='880585.TDX'`))
		check("DECLINE", "880585.TDX", number(`select p->>'down_num' from src where dataset='tdx_daily' and d=$1 and code='880585.TDX'`))
		check("INDEXA", "300750", number(`select (p->>'amount')::numeric*1000 from src where dataset='index_daily_major' and d=$1 and code='399102.SZ'`))
		check("MAINZSHQ", "300750", number(`select p->>'close' from src where dataset='index_daily' and d=$1 and code='399006.SZ'`))
		check("TOTALHQINFO", "300750", number(`select sum((p->>'amount')::numeric)/100000 from src where d=$1 and dataset='daily' and (p->>'vol')::numeric>0 and (p->>'close')::numeric>0`))
		snap.References = map[string]map[string]float64{"index:000300.SH": {day: b.Quotes["000300.SH"]["close"]}, "equity:300750.SZ": {day: bar.Close}}
		check("INDEX_CLOSE", "300750", number(`select p->>'close' from src where d=$1 and dataset='index_daily' and code='000300.SH'`))
		check("SECURITY", "300750", number(`select p->>'close' from src where d=$1 and dataset='daily' and code='300750.SZ'`))
		pre := number(`select p->>'pre_close' from src where d=$1 and dataset='daily' and code='300750.SZ'`)
		snap.Daily = map[string]map[string]*replaydata.Observation{"300750": {day: {Values: map[string]float64{"raw_close": bar.Close, "pre_close": pre}}}}
		check("ADVANCE_RATIO", "300750", number(`select ((p->>'pct_chg')::numeric>0)::int from src where d=$1 and dataset='daily' and code='300750.SZ'`))
		if day == "2026-12-25" {
			check("CALCSTOCKINDEX", "300750", number(`select avg((p->>'close')::numeric) from src where dataset='daily' and code='300750.SZ' and d between '2026-11-30' and $1 having count(*)=20`))
		}
		const members = `select p->>'con_code' from src where dataset='tdx_member' and d=$1 and code='880585.TDX'`
		check("BLOCKSETNUM", "000592", number("select count(*) from ("+members+") as x"))
		check("INBLOCK", "000592", number("select ('000592.SZ' in ("+members+"))::int"))
		check("HORCALC", "000592", number("select sum((p->>'close')::numeric) from src where d=$1 and dataset='daily' and code in ("+members+")"))
		if day == "2026-12-25" {
			const boll = `with members(code) as (` + members + `), means as (select m.code,avg(q.c) mid from members m cross join lateral(select (p->>'close')::numeric c from src where dataset='daily' and code=m.code and d between '2026-11-30' and $1 order by d desc limit 20) q group by m.code having count(*)=20) `
			check("INSUM", "000592", number(boll+"select sum(mid) from means"))
			check("INSORT", "000592", number(boll+"select rank from (select code,row_number() over(order by mid desc,code) rank from means) r where code='000592.SZ'"))
		}
	}
	if len(seen) != 28 {
		t.Fatal(seen)
	}
	for name, n := range seen {
		want := 10
		switch name {
		case "HYBLOCK", "HYZSCODE", "HYSJL", "HYSYL", "ZSBLOCK", "ZSBLOCKNUM", "INDEXADV":
			want = 1
		case "INSORT", "INSUM", "CALCSTOCKINDEX":
			want = 1
		}
		if n != want {
			t.Error(name, n, want)
		}
	}
}
