package server

import (
	"database/sql"
	"encoding/json"
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	"github.com/agoXQ/QuantLab/app/backtest/migrations"
	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/google/uuid"
	_ "github.com/lib/pq"
	"os"
	"strings"
	"testing"
)

func TestOriginalVersionRetry(t *testing.T) {
	if os.Getenv("QL_TEST_PG") == "" {
		t.Skip("requires isolated pg")
	}
	db, e := sql.Open("postgres", os.Getenv("QL_TEST_PG"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	run := func(q string, args ...any) {
		if _, e := db.Exec(q, args...); e != nil {
			t.Fatal(e)
		}
	}
	name := "retry_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	run("CREATE SCHEMA " + name)
	defer run("DROP SCHEMA " + name + " CASCADE")
	run("SET search_path TO " + name)
	run(migrations.Schema())
	run("INSERT INTO backtest_job(id,user_id,formula,universe,initial_capital,start_date,end_date,status) VALUES(57,7,'x','{}',100,current_date,current_date,'FAILED');INSERT INTO replay_manifest(snapshot_id,owner_id,manifest) VALUES('A',7,'x'); INSERT INTO replay_ref VALUES('job','57','A')")
	q := &pb.ResearchPreview{ClientId: "c", GrantId: uuid.NewString(), RetryOfJobId: 57, StrategyId: 1, VersionId: 2, Start: "2025-01-02", End: "2025-01-02"}
	d, _ := vo.ParseDate(q.Start)
	j := &job.BacktestJob{UserID: 7, StrategyID: 1, VersionID: 2, Range: vo.DateRange{Start: d, End: d}, Config: job.Config{SnapshotFormat: 2, SnapshotID: "A"}}
	ctx := t.Context()
	tx, _ := db.Begin()
	r, e := sealPreview(ctx, tx, 7, q, uuid.NewString(), frozen{j, "cov", "v", engine, json.RawMessage(`{"snapshot_id":"A"}`)})
	if e != nil {
		t.Fatal(e)
	}
	cmd := uuid.NewString()
	run("update backtest_preflight set command_id=$1", cmd)
	run("INSERT INTO backtest_command_receipt(command_id,owner_id,fingerprint,job_id,job_status,reason,action) VALUES($1,7,'x',57,'QUEUED','','create')", cmd)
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
