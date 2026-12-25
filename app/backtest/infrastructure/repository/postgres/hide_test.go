package postgres

import (
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	bterr "github.com/agoXQ/QuantLab/app/backtest/domain/errors"
)

func TestDeletionPostgres(t *testing.T) {
	dsn := os.Getenv("QL_DELETE_TEST_DSN")
	if dsn == "" {
		t.Skip("isolated postgres required")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := t.Context()
	if err = EnsureSchema(ctx, db); err != nil {
		t.Fatal(err)
	}
	owner := time.Now().UnixNano()
	repo := NewJobRepository(db)
	var ids []int64
	for i := 0; i < 22; i++ {
		var id int64
		err = db.QueryRow(`INSERT INTO backtest_job(user_id,formula,universe,initial_capital,start_date,end_date,status) VALUES($1,'CLOSE','{}',100,CURRENT_DATE,CURRENT_DATE,'COMPLETED') RETURNING id`, owner).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	id, target := ids[20], ids[21]
	exec := func(q string, args ...any) {
		if _, e := db.Exec(q, args...); e != nil {
			t.Fatal(e)
		}
	}
	exec("INSERT INTO backtest_replay_migration(source_job_id) VALUES($1)", id)
	if err = repo.Hide(ctx, id, owner); err != bterr.ErrJobNotHideable {
		t.Fatal("pending replay", err)
	}
	exec("UPDATE backtest_job SET status='RUNNING' WHERE id=$1", target)
	exec("UPDATE backtest_replay_migration SET target_job_id=$1 WHERE source_job_id=$2", target, id)
	if err = repo.Hide(ctx, id, owner); err != bterr.ErrJobNotHideable {
		t.Fatal("running replay", err)
	}
	exec("UPDATE backtest_job SET status='COMPLETED' WHERE id=$1", target)
	if err = repo.Hide(ctx, target, owner); err != bterr.ErrJobNotHideable {
		t.Fatal("internal job", err)
	}
	if err = repo.Hide(ctx, id, owner+1); err != bterr.ErrJobOwner {
		t.Fatal("wrong owner", err)
	}
	for i := 0; i < 2; i++ {
		if err = repo.Hide(ctx, id, owner); err != nil {
			t.Fatal(err)
		}
	}
	q := backtestjob.ListQuery{UserID: owner, VisibleOnly: true, OwnerOnly: true, Limit: 20}
	rows, err := repo.List(ctx, q)
	if err != nil || len(rows) != 20 || rows[0].ID != ids[19] || rows[19].ID != ids[0] {
		t.Fatal(len(rows), err)
	}
	if n, e := repo.Count(ctx, q); e != nil || n != 20 {
		t.Fatal(n, e)
	}
	q.VisibleOnly = false
	if n, e := repo.Count(ctx, q); e != nil || n != 21 {
		t.Fatal(n, e)
	}
	j, e := repo.Get(ctx, id)
	if e != nil || j.Status != "COMPLETED" || j.ReplayMigration.TargetJobID != target {
		t.Fatal(j, e)
	}
}
