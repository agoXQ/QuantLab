package server

import (
	"encoding/json"
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/report"
	store "github.com/agoXQ/QuantLab/app/backtest/infrastructure/frozen"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"github.com/google/uuid"
	"reflect"
	"testing"
)

func TestCompactComparison(t *testing.T) {
	j := &job.BacktestJob{Config: job.DefaultConfig(), Universe: []string{"A"}, DataVersion: "v", FormulaProfile: "tdx_daily_v1", Formula: "C", InitialCapital: 1, Benchmark: "000300"}
	c := &j.Config
	c.CoverageDigest = "market"
	c.Adjustment = "none"
	c.ComparisonProof = "original"
	c.Sessions = &replaydata.Sessions{History: &replaydata.History{SHA: "history", Matched: 3}, Opening: &replaydata.Opening{Checked: 7, Up: 3, Unknown: 1, HistorySHA: "prior", Hits: map[string]map[string]int{"A": {"2024-02-02": 1}}}, Halts: map[string]map[string]replaydata.Halt{"A": {"2024-01-01": {ID: 3, Close: 8}}}, Listing: map[string]string{"A": "2020-01-01"}}
	c.ReplayData = &replaydata.Snapshot{IndexEvidence: map[string]map[string]int64{"index:000300": {"2024-02-02": 9007199254740993}}}
	a := &evidence{j: j, complete: true, engine: engine, report: &report.PerformanceReport{EquityCurve: []report.EquityPoint{{}}}}
	b := *a
	cp := *j
	b.j = &cp
	recordProjection(&cp.Config)
	cp.Config.Sessions = nil
	cp.Config.ReplayData = nil
	raw, err := json.Marshal(cp.Config)
	if err != nil {
		t.Fatal(err)
	}
	cp.Config = job.Config{}
	if err = json.Unmarshal(raw, &cp.Config); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a.summary(), b.summary()) {
		reasons, _ := compareInputs(a, &b, nil)
		t.Fatalf("lost summary fields %v", reasons)
	}
	if reasons, _ := compareInputs(a, &b, nil); comparisonLevel(a, &b, reasons) != "full" {
		t.Fatal(reasons)
	}
	if !cp.Config.EvidenceValid() {
		t.Fatal("valid typed projection rejected")
	}
	cp.Config.Evidence.ListingCount++
	if cp.Config.EvidenceValid() {
		t.Fatal("modified counts accepted")
	}
	cp.Config.Evidence.ListingCount--
	cp.Config.LookbackBars++
	if reasons, _ := compareInputs(a, &b, nil); comparisonLevel(a, &b, reasons) != "conditional" {
		t.Fatal(reasons)
	}
	cp.Config.ComparisonProof = "changed"
	if reasons, _ := compareInputs(a, &b, nil); comparisonLevel(a, &b, reasons) != "incomparable" {
		t.Fatal(reasons)
	}
}

func TestCompactRelease(t *testing.T) {
	db, run := previewDatabase(t)
	ctx := t.Context()
	cfg := job.Config{CoverageDigest: "source", ReplayData: &replaydata.Snapshot{References: map[string]map[string]float64{"index:X": {"2024-01-01": 75}}}, Sessions: &replaydata.Sessions{Halts: map[string]map[string]replaydata.Halt{"A": {"2024-01-01": {ID: 1, Close: 15}}}}}
	recordProjection(&cfg)
	raw, e := json.Marshal(cfg)
	if e != nil {
		t.Fatal(e)
	}
	run("INSERT INTO replay_block VALUES('block','raw'); INSERT INTO replay_manifest(snapshot_id,owner_id,manifest) VALUES('manifest',7,'manifest');INSERT INTO replay_part VALUES('manifest','block')")
	for i, state := range []string{"CANCELLED", "RUNNING", "FAILED", "COMPLETED", "COMPLETED"} {
		id := int64(i + 1)
		run("INSERT INTO backtest_job(id,user_id,formula,universe,initial_capital,start_date,end_date,status,config,finished_at) VALUES($1,7,'C','{A}',100,current_date,current_date,$2,$3,now()-interval '3 minutes')", id, state, string(raw))
		if id == 4 {
			continue
		} // Existing unmarked job must not be rewritten.
		cmd := uuid.NewString()
		run("INSERT INTO backtest_preflight(id,owner_id,client_id,grant_id,digest,body,expires_at,command_id,delivery) VALUES($1,7,'c',$2,'h','sealed',now(),$3,2)", uuid.NewString(), uuid.NewString(), cmd)
		run("INSERT INTO backtest_command_receipt(command_id,owner_id,fingerprint,job_id,job_status,reason,action) VALUES($1,7,'hash',$2,'QUEUED','','backtest_run')", cmd, id)
		if id != 5 {
			run("INSERT INTO replay_ref VALUES('job',$1,'manifest')", id)
		}
	}
	check := func(details, refs, bodies, blocks int) {
		t.Helper()
		if err := (store.Store{DB: db}).Collect(ctx); err != nil {
			t.Fatal(err)
		}
		for q, want := range map[string]int{"backtest_job WHERE config ? 'verified_sessions' OR config ? 'replay_data'": details, "replay_ref": refs, "backtest_preflight WHERE body IS NOT NULL": bodies, "replay_block": blocks, "backtest_job WHERE config ? 'evidence_v1'": 5} {
			var n int
			if err := db.QueryRow("SELECT count(*) FROM " + q).Scan(&n); err != nil || n != want {
				t.Fatalf("%s got %d want %d err %v", q, n, want, err)
			}
		}
	}
	t.Setenv("QL_REPLAY_RETRY_TTL", "")
	check(3, 2, 2, 1)
	run("UPDATE backtest_job SET status='COMPLETED' WHERE id=2")
	check(2, 1, 1, 1)
	t.Setenv("QL_REPLAY_RETRY_TTL", "bad")
	check(2, 1, 1, 1)
	t.Setenv("QL_REPLAY_RETRY_TTL", "1s")
	check(1, 0, 0, 0)
	check(1, 0, 0, 0)
}
