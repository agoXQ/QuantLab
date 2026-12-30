package svc

import (
	"database/sql"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	app "github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	events "github.com/agoXQ/QuantLab/app/backtest/infrastructure/event"
	"github.com/agoXQ/QuantLab/app/backtest/infrastructure/frozen"
	"github.com/agoXQ/QuantLab/app/backtest/infrastructure/matching"
	mem "github.com/agoXQ/QuantLab/app/backtest/infrastructure/repository/memory"
	"github.com/agoXQ/QuantLab/app/backtest/infrastructure/strategy"
	"github.com/agoXQ/QuantLab/app/backtest/migrations"
	domain "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	ingest "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"github.com/google/uuid"
	"github.com/lib/pq"
)

func TestArchiveClosePanel(t *testing.T) {
	dsn := os.Getenv("QL44_QUOTES")
	if dsn == "" {
		t.Skip("requires isolated close archive")
	}
	if !strings.HasPrefix(dsn, "postgres://postgres@127.0.0.1:") {
		t.Fatal("local only")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	ctx := t.Context()
	store, e := ingest.Open(ctx, db, ingest.DailySource)
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	rs, e := db.Query(`select c.trade_date,q.code,q.price,q.digest,q.dao,q.bao,q.sina,c.n from trading_calendar c left join archive_q q on c.trade_date=q.day where c.is_open order by 1,2`)
	if e != nil {
		t.Fatal(e)
	}
	defer rs.Close()
	var dates []time.Time
	wanted := map[time.Time][]ingest.ArchiveClose{}
	total := 0
	for rs.Next() {
		var d time.Time
		var q ingest.ArchiveClose
		var n int
		if e = rs.Scan(&d, &q.Symbol, &q.Close, &q.Digest, &q.Dao, &q.Bao, &q.Sina, &n); e != nil {
			t.Fatal(e)
		}
		if len(wanted[d]) == 0 {
			dates = append(dates, d)
			total += n
		}
		wanted[d] = append(wanted[d], q)
	}
	if rs.Err() != nil || len(dates) != 1565 || total != 7480818 {
		t.Fatal(rs.Err(), len(dates), total)
	}
	for _, day := range dates {
		if e = store.SaveArchiveClose(ctx, day, wanted[day]); e != nil {
			t.Fatal(day, e)
		}
	}
	frontier, e := ingest.LatestSnapshot(ctx, db, ingest.DailySource)
	if e != nil {
		t.Fatal(e)
	}
	gaps := map[string]string{}
	q, e := loadIndex(ctx, db, frontier, "000300.SH", "2020-01-02", "2026-06-22", 0, gaps, false, false)
	if e != nil || len(gaps) != 0 || len(q) != len(dates) {
		t.Fatal(e, len(gaps), len(q))
	}
	ctx = domain.WithDailySnapshot(ctx, strconv.FormatInt(frontier, 10))
	port := dataport.NewPublishedReader(db)
	spec := domain.BlockQuery{Days: dates, Datasets: []string{"index_daily", "index_daily_major"}}
	data, e := port.LoadReplayBlockDays(ctx, dates[len(dates)-1], spec, false)
	if e != nil {
		t.Fatal(e)
	}
	single := 0
	for _, d := range dates {
		a, b := wanted[d][0], wanted[d][1]
		expected := b.Dao
		if b.Bao != nil {
			expected = b.Bao
		}
		if expected == nil || q[d.Format(time.DateOnly)] != *expected {
			t.Fatal("CSI", d)
		}
		sh := a.Close
		if a.Dao != nil {
			sh = *a.Dao
		} else {
			single++
		}
		if data[d] == nil || data[d].Quotes["000001.SH"]["close"] != sh || len(data[d].Quotes["000001.SH"]) != 1 {
			t.Fatal("Shanghai", d)
		}
	}
	if single != 243 {
		t.Fatal(single)
	}
	end := dates[len(dates)-1]
	spec.Days = []time.Time{end}
	early, e := port.LoadReplayBlockDays(domain.WithDailyCutoff(ctx, end.Add(7*time.Hour)), end, spec, false)
	if e != nil || early[end] != nil {
		t.Fatal("early visibility", e)
	}
	t.Log("days", len(dates), "single", single, "frontier", frontier)
}

func TestIndexUniverse(t *testing.T) {
	dsn := os.Getenv("QL44_QUOTES")
	if dsn == "" {
		t.Skip("isolated quote panel required")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	frontier, e := ingest.LatestSnapshot(t.Context(), db, ingest.DailySource)
	if e != nil {
		t.Fatal(e)
	}
	rs, e := db.Query("select distinct stock_code from market_bar order by 1")
	if e != nil {
		t.Fatal(e)
	}
	defer rs.Close()
	var codes []string
	for rs.Next() {
		var c string
		if e = rs.Scan(&c); e != nil {
			t.Fatal(e)
		}
		codes = append(codes, c)
	}
	if rs.Err() != nil || len(codes) != 5520 {
		t.Fatal(rs.Err(), len(codes))
	}
	for _, expr := range []string{"MAINZSHQ(1,0)", "INDEX_CLOSE('000300')"} {
		j := phaseJob(expr, "2026.06.18.135738", strconv.FormatInt(frontier, 10), "2026-06-22")
		j.Universe = codes
		j.Range.Start, _ = time.Parse(time.DateOnly, "2020-03-09")
		r, why, err := PrepareSnapshot(t.Context(), db, j, "none")
		if err != nil || why != "" || !r.Ready || j.Config.ReplayData == nil {
			t.Errorf("%s %s %v", expr, why, err)
		}
	}
}

// Replay the common conflict-free interval through the actual frozen store.
func TestIndexExecution(t *testing.T) {
	runConstantPanel(t, os.Getenv("QL44_QUOTES"), false)
}

func TestNameExecution(t *testing.T) {
	runConstantPanel(t, os.Getenv("QL45_NAMES"), true)
}

// A fixed reference gives every eligible stock the same score. Derive
// the leader from independent input ordering before invoking the engine.
func runConstantPanel(t *testing.T, dsn string, namePanel bool) {
	count, sessions, start := 5851, 1524, "2020-03-09"
	cases := []struct{ f, code string }{{"INDEX_CLOSE('000300')", "000300.SH"}, {"MAINZSHQ(1,0)", "000001.SH"}}
	universeSQL := "select array_agg(distinct stock_code order by stock_code) from security"
	if namePanel {
		count, sessions, start = 5745, 1565, "2020-01-02"
		cases = []struct{ f, code string }{{"STRLEN(GETNAMEOFCODE(0,'300750'))", "300750.SZ"}}
		universeSQL = "select array_agg(distinct stock_code order by stock_code) from market_bar"
	}
	if dsn == "" {
		t.Skip("isolated quote panel required")
	}
	if !strings.HasPrefix(dsn, "postgres://postgres@127.0.0.1:") {
		t.Fatal("local only")
	}
	// Use a single version throughout. Do not splice the local panel
	// across the missing 000001 openings in April 2024.
	t.Setenv("QL_CASH_PANEL", "1")
	db, e := sql.Open("postgres", dsn+"&search_path=raw44,public")
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	ctx := t.Context()
	schema := "close_" + uuid.NewString()[:8]
	if _, e = db.Exec("create schema " + schema); e != nil {
		t.Fatal(e)
	}
	defer db.Exec("drop schema " + schema + " cascade")
	dst, e := sql.Open("postgres", dsn+"&search_path="+schema+",public")
	if e != nil {
		t.Fatal(e)
	}
	defer dst.Close()
	if _, e = dst.Exec(migrations.Schema()); e != nil {
		t.Fatal(e)
	}
	store := frozen.Store{DB: dst}
	frontier, e := ingest.LatestSnapshot(ctx, db, ingest.DailySource)
	if e != nil {
		t.Fatal(e)
	}
	var codes pq.StringArray
	if e = db.QueryRow(universeSQL).Scan(&codes); e != nil || len(codes) != count {
		t.Fatal(e, len(codes))
	}
	rows, e := db.Query("select distinct on (trade_date) trade_date,stock_code,close_price from market_bar where volume>0 order by trade_date,stock_code")
	if e != nil {
		t.Fatal(e)
	}
	defer rows.Close()
	var dates []time.Time
	picks := map[time.Time]planBar{}
	for rows.Next() {
		var p planBar
		if err := rows.Scan(&p.TradeDate, &p.StockCode, &p.Close); err != nil {
			t.Fatal(err)
		}
		dates = append(dates, p.TradeDate.UTC())
		picks[p.TradeDate.UTC()] = p
	}
	if rows.Err() != nil || len(picks) != sessions {
		t.Fatal("calendar", rows.Err(), len(picks))
	}
	for _, tc := range cases {
		t.Run(tc.code, func(t *testing.T) {
			query := `with active as (select trade_date,count(*) n from market_bar where volume>0 and trade_date>=$2 group by trade_date)
 select trade_date::text,(payload->>'close')::float8,n from market_ingest.daily_revision r
 join market_ingest.daily_revision_row on revision_id=r.id join active using(trade_date)
 where dataset='index_daily' and object_code=$1 and trade_date>=$2`
			if namePanel {
				// Independent GBK byte lengths from the source projections. The
				// temporary archive must contain a single raw input for each day.
				query = `with active as (select trade_date,count(*) n from market_bar where volume>0 and trade_date>=$2 group by trade_date)
 select trade_date::text,octet_length(convert_to(payload->>'name','GBK')),n from market_ingest.daily_revision r
 join market_ingest.daily_revision_row on revision_id=r.id join active using(trade_date)
 where dataset in ('bak_basic','bak_daily_name','szse_margin_name') and object_code=$1 and trade_date>=$2`
			}
			rs, err := db.Query(query, tc.code, start)
			if err != nil {
				t.Fatal(err)
			}
			defer rs.Close()
			want := map[string]float64{}
			total := 0
			for rs.Next() {
				var day string
				var price float64
				var n int
				if err = rs.Scan(&day, &price, &n); err != nil {
					t.Fatal(err)
				}
				if _, dup := want[day]; dup {
					t.Fatal("duplicate reference", day)
				}
				want[day] = price
				total += n
			}
			if rs.Err() != nil || len(want) != sessions || namePanel && total != 7663017 {
				t.Fatal(rs.Err(), len(want))
			}
			j := phaseJob(tc.f, "tushare-daily-raw-v1", strconv.FormatInt(frontier, 10), "2026-06-22")
			j.Universe = codes
			j.Range.Start, _ = vo.ParseDate(start)
			j.Config.ExecutionMode = vo.ExecutionModeRebalance
			j.Config.RebalanceFrequency = vo.RebalanceDaily
			j.Config.MaxPositionCount = 1
			j.Config.SettlementVersion = "cash_v1"
			j.Config.CommissionRate = .0003
			j.Config.StampDutyMode = "historical"
			j.Config.StampDutyVersion = job.HistoricalStampDutyVersion
			j.Config.MinCommission = 5
			j.Config.SlippageRate = .001
			j.InitialCapital = 1000000
			j.UserID = 1
			j.Status = vo.JobStatusCreated
			r, why, err := PrepareSnapshot(ctx, db, j, "none")
			if err != nil || why != "" || !r.Ready {
				t.Fatal(why, err)
			}
			j.Config.WarmupStart = start
			j.Config.CoverageDigest = r.Digest
			src, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
			if err != nil {
				t.Fatal(err)
			}
			defer src.Rollback()
			tx, err := dst.Begin()
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()
			if err = store.Capture(ctx, src, tx, j, uuid.NewString()); err != nil {
				t.Fatal(err)
			}
			if err = tx.Commit(); err != nil {
				t.Fatal(err)
			}
			src.Rollback()
			if err = store.Verify(ctx, j); err != nil {
				t.Fatal(err)
			}
			jobs := mem.NewJobRepository()
			_, ev := buildFormulaStackWithDailyFields(true)
			audit := &indexAudit{StrategyExecutor: strategy.NewFormulaExecutor(ev, dataport.NewInMemory()), expected: want}
			svc := app.NewService(app.Dependencies{Jobs: jobs, Orders: mem.NewOrderRepository(), Trades: mem.NewTradeRepository(), Portfolios: mem.NewPortfolioRepository(), Reports: mem.NewReportRepository(), Executor: audit, Matching: matching.NewNextOpenEngine(matching.EngineConfig{Now: time.Now}), OpenFrozen: store.Open, Publisher: events.Noop{}, Clock: time.Now})
			if err = jobs.Create(ctx, j); err != nil {
				t.Fatal(err)
			}
			result, err := svc.Run(ctx, j.ID)
			if err != nil {
				t.Fatal(err)
			}
			t.Log("days", audit.days, "scores", audit.values, "expected", total, "orders", len(result.Orders), "trades", len(result.Trades))
			if audit.days != len(want) || audit.values != total || len(result.Snapshots) != len(want) || len(result.Trades) == 0 || result.Report == nil {
				t.Fatal("incomplete execution")
			}
			verifyLedger(t, db, result, dates)
			verifyPlans(t, result, picks)
		})
	}
}

func TestBoardAdmissionPanel(t *testing.T) {
	dsn := os.Getenv("QL44_QUOTES")
	if dsn == "" {
		t.Skip("isolated quote panel required")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	ctx := t.Context()
	frontier, e := ingest.LatestSnapshot(ctx, db, ingest.DailySource)
	if e != nil {
		t.Fatal(e)
	}
	id := strconv.FormatInt(frontier, 10)
	for _, expr := range []string{"ADVANCE()", "DECLINE()", "BLOCKSETNUM('GN.\u50a8\u80fd')", "STRLEN(DYBLOCK())", "STRLEN(FGBKZSCODE(1))", "STRLEN(FGBLOCK())", "FGBLOCKNUM()", "STRLEN(GNBKZSCODE(1))", "STRLEN(GNBLOCK())", "GNBLOCKNUM()", "HORCALC('GN.\u50a8\u80fd',103,0,2)", "STRLEN(HYBLOCK())", "STRLEN(HYZSCODE())", "INBLOCK('GN.\u50a8\u80fd')", "INSORT('GN.\u50a8\u80fd','BOLL',1,0)", "INSUM('GN.\u50a8\u80fd','BOLL',1,0)", "HYSJL()", "HYSYL()"} {
		j := phaseJob(expr, "2026.06.18.135738", id, "2025-04-01")
		j.Range.Start, _ = time.Parse(time.DateOnly, "2025-03-28")
		r, why, err := PrepareSnapshot(ctx, db, j, "none")
		if err != nil {
			t.Errorf("%s: %v", expr, err)
			continue
		}
		if (why == "") != r.Ready || (why == "") != (j.Config.ReplayData != nil) {
			t.Error("inconsistent result", expr)
		}
		expected := ""
		switch expr {
		case "ADVANCE()", "DECLINE()":
			expected = "BLOCK_HISTORY_GAP"
		default:
			if strings.HasPrefix(expr, "HORCALC") || strings.HasPrefix(expr, "INSORT") || strings.HasPrefix(expr, "INSUM") {
				expected = "REFERENCE_GAP"
			}
		}
		if why != expected {
			t.Errorf("%s: got %s want %s", expr, why, expected)
		}
		t.Log(expr, r.Ready, why)
	}
}

// The panel exceeds one million stock-days. The fixed lookup still has
// only one key per trading day, while STKNAME is universe-dependent.
func TestNameUniverse(t *testing.T) {
	dsn := os.Getenv("QL45_NAMES")
	if dsn == "" {
		t.Skip("requires isolated names")
	}
	db, err := sql.Open("postgres", dsn+"&search_path=raw44,public")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	id, err := ingest.LatestSnapshot(t.Context(), db, ingest.DailySource)
	if err != nil {
		t.Fatal(err)
	}
	var codes pq.StringArray
	if err = db.QueryRow("select array_agg(stock_code order by stock_code) from security where exchange in ('BSE','SSE','SZSE')").Scan(&codes); err != nil || len(codes) < 5000 {
		t.Fatal(err, len(codes))
	}
	for _, expr := range []string{"STRLEN(GETNAMEOFCODE(0,'300750'))", "STRLEN(STKNAME())"} {
		j := phaseJob(expr, "tushare-daily-raw-v1", strconv.FormatInt(id, 10), "2024-12-31")
		j.Range.Start, _ = vo.ParseDate("2024-01-02")
		j.Universe = codes
		r, why, err := PrepareSnapshot(t.Context(), db, j, "none")
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(expr, "STKNAME") {
			if why != "SNAPSHOT_LIMIT" {
				t.Errorf("per-symbol guard: %s", why)
			}
		} else if why != "" || !r.Ready {
			t.Errorf("fixed lookup: %s", why)
		}
	}
}
