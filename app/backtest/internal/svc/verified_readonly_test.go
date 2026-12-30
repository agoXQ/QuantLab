package svc

import (
	"database/sql"
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	market "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
	ingest "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"os"
	"strconv"
	"testing"
	"time"
)

// Opt-in production acceptance probe. No account, strategy, quota or job writes.
func TestReadOnlyVerifiedMarket(t *testing.T) {
	if os.Getenv("QL_READ_ONLY_VERIFY") != "yes" {
		t.Skip("explicit read-only acceptance only")
	}
	db, e := sql.Open("postgres", os.Getenv("MARKET_SYNC_DSN"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, e = db.Exec("SET default_transaction_read_only=on"); e != nil {
		t.Fatal(e)
	}
	ctx := t.Context()
	var ro bool
	if e = db.QueryRow("select current_setting('transaction_read_only')='on'").Scan(&ro); e != nil || !ro {
		t.Fatal("requires read-only connection")
	}
	j := &job.BacktestJob{DataVersion: "tushare-daily-raw-v1", FormulaProfile: "tdx_daily_v1", Formula: "CLOSE>0"}
	rows, e := db.Query("select stock_code from security where status='LISTED' and asset_type='STOCK' order by stock_code limit 60")
	if e != nil {
		t.Fatal(e)
	}
	for rows.Next() {
		var c string
		if e = rows.Scan(&c); e != nil {
			t.Fatal(e)
		}
		j.Universe = append(j.Universe, c)
	}
	if rows.Err() != nil || len(j.Universe) != 60 {
		t.Fatal("pool")
	}
	j.Range.Start = time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	j.Range.End = time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC)
	j.Config.Adjustment = "none"
	legacy, e := market.CheckResearchCoverage(ctx, db, Coverage(j))
	if e != nil {
		t.Fatal(e)
	}
	c, e := market.CheckOpeningCoverage(ctx, db, Coverage(j))
	if e != nil {
		t.Fatal(e)
	}
	t.Log("original missing", legacy.Missing, "verified missing", c.Missing, "halted", c.Suspended, "ready", c.Ready, c.Reason)
	if !c.Ready || c.SessionsProof == nil || c.SessionsProof.Count() != 9 || legacy.Missing != 9 {
		t.Fatal("60-stock coverage")
	}
	if o := c.SessionsProof.Opening; o == nil || o.Checked == 0 || o.Up+o.Down == 0 {
		t.Fatal("no price limits")
	} else {
		t.Log("opening", o.Checked, o.Unknown, o.Up, o.Down)
	}
	j.Config.Sessions = c.SessionsProof
	j.Config.CoverageDigest = c.Fingerprint
	j.Config.WarmupStart = c.WarmupStart
	if ok, e := VerifyFrozenCoverage(ctx, db, j); !ok || e != nil {
		t.Fatal("snapshot check", e)
	}
	var ipo string
	e = db.QueryRow("select substring(symbol,4) from bao_history_v1.listings where ipo between '2025-05-01' and '2025-11-01' order by symbol limit 1").Scan(&ipo)
	if e != nil {
		t.Fatal(e)
	}
	j.Universe = []string{ipo}
	c, e = market.CheckVerifiedCoverage(ctx, db, Coverage(j))
	if e != nil || c.Unlisted == 0 {
		t.Fatal("IPO", e)
	}
	t.Log("pre-listing days", c.Unlisted)
	j.Config = job.Config{}
	j.Formula = "CLOSE/REF(CLOSE,10)-INDEX_CLOSE('000300')/REF(INDEX_CLOSE('000300'),10)>0"
	j.Universe = []string{"000070"}
	j.Range.Start = time.Date(2025, 9, 1, 0, 0, 0, 0, time.UTC)
	j.Range.End = time.Date(2025, 9, 30, 0, 0, 0, 0, time.UTC)
	id, e := ingest.LatestSnapshot(ctx, db, ingest.DailySource)
	if e != nil {
		t.Fatal(e)
	}
	j.DailySnapshotID = strconv.FormatInt(id, 10)
	_, reason, e := PrepareSnapshot(ctx, db, j, "none")
	if e != nil || (reason != "REFERENCE_GAP" && reason != "REFERENCE_NOT_PUBLISHED_GAP" && reason != "REFERENCE_MISSING_GAP" && reason != "REFERENCE_WARMUP_GAP") {
		t.Fatal("strict", reason, e)
	}
	j.Config.ResearchIndex = true
	_, reason, e = legacySnapshot(ctx, db, j, "none")
	if e != nil || reason != "" || j.Config.ReplayData == nil {
		t.Fatal("research", reason, e)
	}
	n := len(j.Config.ReplayData.IndexEvidence["index:000300.SH"])
	t.Log("HS300 research evidence", n)
	if n < 20 {
		t.Fatal("no history")
	}
	c, e = market.CheckVerifiedCoverage(ctx, db, Coverage(j))
	if e != nil || !c.Ready {
		t.Fatal("index coverage", e, c)
	}
	j.Config.Sessions = c.SessionsProof
	j.Config.CoverageDigest = c.Fingerprint
	j.Config.WarmupStart = c.WarmupStart
	if e := VerifyCoverage(db, "none")(ctx, j); e != nil {
		t.Fatal(e)
	}
}
func TestHistoricalRange(t *testing.T) {
	if os.Getenv("QL_READ_ONLY_VERIFY") != "yes" {
		t.Skip()
	}
	db, e := sql.Open("postgres", os.Getenv("MARKET_SYNC_DSN"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, e = db.Exec("SET default_transaction_read_only=on"); e != nil {
		t.Fatal(e)
	}
	ctx := t.Context()
	j := &job.BacktestJob{DataVersion: "tushare-daily-raw-v1", FormulaProfile: "tdx_daily_v1", Formula: "CLOSE/REF(CLOSE,10)>INDEX_CLOSE('000300')/REF(INDEX_CLOSE('000300'),10) AND AMOUNT>0"}
	j.Range.Start = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	j.Range.End = time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC)
	j.Config.Adjustment = "none"
	j.Config.LookbackBars = 60
	j.Config.ResearchIndex = true
	id, e := ingest.LatestSnapshot(ctx, db, ingest.DailySource)
	if e != nil {
		t.Fatal(e)
	}
	j.DailySnapshotID = strconv.FormatInt(id, 10)
	rows, e := db.Query("select stock_code from security where status='LISTED' and asset_type='STOCK' order by stock_code")
	if e != nil {
		t.Fatal(e)
	}
	var codes []string
	for rows.Next() {
		var code string
		if e = rows.Scan(&code); e != nil {
			t.Fatal(e)
		}
		codes = append(codes, code)
	}
	if rows.Err() != nil || len(codes) < 1000 {
		t.Fatal("pool")
	}
	j.Universe = codes[:60]
	_, reason, e := legacySnapshot(ctx, db, j, "none")
	if e != nil || reason != "" {
		t.Fatal(reason, e)
	}
	evidence := j.Config.ReplayData.IndexEvidence["index:000300.SH"]
	t.Log("index", len(evidence))
	if len(evidence) != 1515 {
		t.Fatal("need 1455 + 60")
	}
	q := Coverage(j)
	c, e := market.CheckOpeningCoverage(ctx, db, q)
	if e != nil {
		t.Fatal(e)
	}
	names, _, reason := FilterSample(q.Codes, c)
	t.Log("sample", c.Reason, c.Missing, len(names))
	if reason != "" || len(names) == 0 {
		t.Fatal("no complete sample", reason)
	}
	if os.Getenv("QL_WIDE") == "yes" {
		q.Codes = codes
		start := time.Now()
		c, e = market.PreviewCoverage(ctx, db, q, true)
		if e != nil {
			t.Fatal(e)
		}
		t.Log("strict", len(codes), c.Reason, c.Missing, time.Since(start))
		start = time.Now()
		again, e := market.PreviewCoverage(ctx, db, q, true)
		if e != nil || again.Fingerprint != c.Fingerprint {
			t.Fatal("repeat mismatch", e)
		}
		t.Log("repeat", time.Since(start))
		if c.Reason != "PRICE_GAP" && !c.Ready {
			t.Fatal("bad coverage")
		}
	}
}

// TestPrepareYears populates only the bounded research_years proof table.
// Require explicit activation even when an integration DSN is present.
func TestPrepareYears(t *testing.T) {
	if os.Getenv("QL_PREPARE_YEARS") != "yes" {
		t.Skip()
	}
	db, e := sql.Open("postgres", os.Getenv("MARKET_SYNC_DSN"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx := t.Context()
	rows, e := db.QueryContext(ctx, "select stock_code from security where status='LISTED' and asset_type='STOCK' order by stock_code")
	if e != nil {
		t.Fatal(e)
	}
	var pool []string
	for rows.Next() {
		var c string
		if e = rows.Scan(&c); e != nil {
			t.Fatal(e)
		}
		pool = append(pool, c)
	}
	if rows.Err() != nil || len(pool) < 1000 {
		t.Fatal("incomplete pool")
	}
	for _, start := range []string{"2025-10-01", "2025-01-01", "2020-01-01"} {
		j := &job.BacktestJob{Universe: pool, DataVersion: "tushare-daily-raw-v1"}
		j.Range.Start, _ = time.Parse(time.DateOnly, start)
		j.Range.End, _ = time.Parse(time.DateOnly, "2025-12-31")
		j.Config.Adjustment = "none"
		j.Config.LookbackBars = 60
		j.Config.RequiresAmount = true
		for _, strict := range []bool{false, true} {
			q := Coverage(j)
			before := time.Now()
			x, e := market.PreviewCoverage(ctx, db, q, strict)
			if e != nil || x.Fingerprint == "" || (!x.Ready && x.Reason != "PRICE_GAP") {
				t.Fatal("missing proof", e)
			}
			elapsed := time.Since(before)
			before = time.Now()
			y, e := market.PreviewCoverage(ctx, db, q, strict)
			if e != nil || y.Fingerprint != x.Fingerprint {
				t.Fatal("mismatch", e)
			}
			t.Log(start, strict, x.Sessions, x.Missing, len(x.MissingCodes), elapsed, time.Since(before))
		}
	}
}

// Verify legacy and new paths against the same price history before activation.
func TestPackedHistory(t *testing.T) {
	if os.Getenv("QL_READ_ONLY_VERIFY") != "yes" || os.Getenv("QL_PACK_VERIFY") != "yes" {
		t.Skip()
	}
	db, e := sql.Open("postgres", os.Getenv("MARKET_SYNC_DSN"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, e = db.Exec("SET default_transaction_read_only=on"); e != nil {
		t.Fatal(e)
	}
	ctx := t.Context()
	rows, e := db.QueryContext(ctx, "select stock_code from security where status='LISTED' and asset_type='STOCK' order by stock_code")
	if e != nil {
		t.Fatal(e)
	}
	var pool []string
	for rows.Next() {
		var c string
		if e = rows.Scan(&c); e != nil {
			t.Fatal(e)
		}
		pool = append(pool, c)
	}
	if rows.Err() != nil || len(pool) < 1000 {
		t.Fatal("pool")
	}
	j := &job.BacktestJob{Universe: pool, DataVersion: "tushare-daily-raw-v1"}
	j.Range.Start, _ = time.Parse(time.DateOnly, "2020-02-01")
	j.Range.End, _ = time.Parse(time.DateOnly, "2020-02-29")
	j.Config.Adjustment = "none"
	j.Config.LookbackBars = 60
	j.Config.RequiresAmount = true
	q := Coverage(j)
	legacy, e := market.CheckOpeningCoverage(ctx, db, q)
	if e != nil {
		t.Fatal(e)
	}
	x, e := market.PreviewCoverage(ctx, db, q, false)
	if e != nil {
		t.Fatal(e)
	}
	old, o := legacy.SessionsProof.Opening, x.SessionsProof.Opening
	if old.HistorySHA != "" || len(o.HistorySHA) != 64 || o.Checked <= old.Checked || o.Checked+o.Unknown != old.Checked+old.Unknown || x.Missing != legacy.Missing || x.Fingerprint == legacy.Fingerprint {
		t.Fatal("evidence mismatch")
	}
	for _, v := range []*market.CoverageDetails{legacy, x} {
		j.Universe = pool
		names, selection, reason := FilterSample(pool, v)
		if reason != "" {
			t.Fatal(reason)
		}
		j.Universe = names
		j.Config.Sample = selection
		j.Config.CoverageDigest = v.Fingerprint
		j.Config.Sessions = v.SessionsProof
		j.Config.WarmupStart = v.WarmupStart
		if ok, err := VerifyFrozenCoverage(ctx, db, j); err != nil || !ok {
			t.Fatal("frozen proof", err)
		}
	}
	t.Log("checked before/after", old.Checked, o.Checked, "unknown", o.Unknown, "up", o.Up, "down", o.Down, "missing", x.Missing)
}
