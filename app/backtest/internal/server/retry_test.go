package server

import (
	"database/sql"
	"encoding/json"
	"strings"
	"testing"

	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	store "github.com/agoXQ/QuantLab/app/backtest/infrastructure/frozen"
	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/google/uuid"
)

// A real format-2 input exercises both the original sealed-preview protocol
// and retry verification. The single connection catches a nested pool read.
func retryFixture(t *testing.T, activated bool) (*sql.DB, func(string, ...any), *pb.ResearchPreview, *pb.PreflightResult) {
	t.Helper()
	db, run := previewDatabase(t)
	run(`CREATE TEMP TABLE market_bar(stock_code text,trade_date date,period text,data_version text,open_price numeric,high_price numeric,low_price numeric,close_price numeric,volume bigint,amount numeric);
 CREATE TEMP TABLE trading_calendar(trade_date date,is_open boolean);
 INSERT INTO trading_calendar VALUES('2025-01-02',true);
 INSERT INTO market_bar VALUES('000001','2025-01-02','day','v',10,10,10,10,20,200);
 INSERT INTO backtest_job(id,user_id,formula,universe,initial_capital,start_date,end_date,status) VALUES(57,7,'x','{000001}',100,'2025-01-02','2025-01-02','FAILED')`)
	q := &pb.ResearchPreview{ClientId: "c", GrantId: uuid.NewString(), RetryOfJobId: 57, StrategyId: 1, VersionId: 2, Start: "2025-01-02", End: "2025-01-02"}
	d, _ := vo.ParseDate(q.Start)
	j := &job.BacktestJob{UserID: 7, StrategyID: 1, VersionID: 2, Universe: []string{"000001"}, DataVersion: "v", Range: vo.DateRange{Start: d, End: d}, Config: job.Config{WarmupStart: q.Start, CoverageDigest: "cov", Adjustment: "none"}}
	ctx := t.Context()
	tx, e := db.BeginTx(ctx, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	id := uuid.NewString()
	if e = (store.Store{DB: db}).Capture(ctx, tx, tx, j, id); e != nil {
		t.Fatal(e)
	}
	body, e := json.Marshal(map[string]string{"snapshot_id": j.Config.SnapshotID})
	if e != nil {
		t.Fatal(e)
	}
	r, e := sealPreview(ctx, tx, 7, q, id, frozen{j, "cov", "v", engine, body})
	if e != nil {
		t.Fatal(e)
	}
	run("UPDATE replay_ref SET kind='job', subject_id='57' WHERE subject_id=$1", id)
	cmd := uuid.NewString()
	action, delivery := "create", 0
	if activated {
		action, delivery = "backtest_run", 2
		recordProjection(&j.Config)
		cfg, err := json.Marshal(j.Config)
		if err != nil {
			t.Fatal(err)
		}
		run("UPDATE backtest_job SET config=$1 WHERE id=57", string(cfg))
	}
	run("UPDATE backtest_preflight SET command_id=$1,delivery=$2", cmd, delivery)
	run("INSERT INTO backtest_command_receipt(command_id,owner_id,fingerprint,job_id,job_status,reason,action) VALUES($1,7,'x',57,'QUEUED','',$2)", cmd, action)
	return db, run, q, r
}

func TestOriginalVersionRetry(t *testing.T) {
	db, run, q, r := retryFixture(t, false)
	ctx := t.Context()
	next, e := retryPreview(ctx, db, 7, q, "v")
	if e != nil || next.PreviewId == "" || next.PreviewId == r.PreviewId || next.Digest == r.Digest || !strings.Contains(next.SummaryJson, `"retry_of_job_id":"57"`) {
		t.Fatal(next, e)
	}
	for _, owner := range []int64{8, 7} {
		if owner == 7 {
			run("update backtest_job set status='COMPLETED'")
		}
		if r, e := retryPreview(ctx, db, owner, q, "v"); e != nil || r.PreviewId != "" {
			t.Fatal(r, e)
		}
	}
}
