package postgres

import (
	"context"
	"encoding/json"
	"errors"
	j "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/google/uuid"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Use a private, persistent directory per deployment/database. Never serialize
// the job, its formula, the underlying driver error or the output transaction.
type failureNote struct {
	Job, Generation int64
	ID, Code, Stage string
	At              time.Time
}

func (n failureNote) valid() bool {
	d := j.Project("FAILED", 0, &j.Execution{Code: n.Code, Stage: n.Stage})
	return n.Job > 0 && n.Generation > 0 && uuid.Validate(n.ID) == nil && n.Code == d.Code && n.Stage == d.Stage && !n.At.IsZero()
}
func spoolDir() string { return os.Getenv("QL_BACKTEST_DIAGNOSTICS_DIR") }
func private(dir string) bool {
	info, e := os.Lstat(dir)
	return e == nil && info.IsDir() && info.Mode().Perm()&0077 == 0
}
func (n failureNote) save() error {
	dir := spoolDir()
	if !n.valid() || !filepath.IsAbs(dir) {
		return errors.New("invalid spool configuration")
	}
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	if !private(dir) {
		return errors.New("unsafe spool permissions")
	}
	f, e := os.CreateTemp(dir, ".attempt-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	e = json.NewEncoder(f).Encode(n)
	if e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	if e = os.Rename(f.Name(), filepath.Join(dir, n.ID+".failure")); e != nil {
		return e
	}
	d, e := os.Open(dir)
	if e != nil {
		return e
	}
	defer d.Close()
	return d.Sync()
}
func deferFailure(job *j.BacktestJob) {
	x := job.Config.Execution
	if x == nil || job.Generation <= 0 {
		return
	}
	note := failureNote{job.ID, job.Generation, x.ID, x.Code, x.Stage, time.Now().UTC()}
	if job.Status == "COMPLETED" {
		note.Code = "RESULT_PERSIST_FAILED"
		note.Stage = "PERSISTING"
	} else if job.Status != "FAILED" {
		return
	}
	if note.save() != nil {
		log.Print("[backtest] diagnostic storage unavailable, relying on lease recovery")
	}
}
func (r *JobRepository) recoverFailures(ctx context.Context) {
	dir := spoolDir()
	if !filepath.IsAbs(dir) || !private(dir) {
		return
	}
	entries, e := os.ReadDir(dir)
	if e != nil {
		log.Print("[backtest] diagnostic scan unavailable")
		return
	}
	left := 32
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".failure") {
			continue
		}
		if left == 0 {
			return
		}
		left--
		path := filepath.Join(dir, entry.Name())
		var n failureNote
		b, e := os.ReadFile(path)
		if e != nil {
			continue
		}
		if json.Unmarshal(b, &n) != nil || !n.valid() || entry.Name() != n.ID+".failure" {
			log.Print("[backtest] invalid diagnostic record")
			continue
		}
		// A concurrent COMMIT holds the job lock. Re-evaluate status after it
		// finishes so a lost commit reply can never replace a committed report.
		res, e := r.db.ExecContext(ctx, `UPDATE backtest_job j SET status='FAILED',finished_at=$3,error_message=$4,progress=least(progress,0.99),
 config=jsonb_set(coalesce(config,'{}'),'{execution}',coalesce(config->'execution','{}')||jsonb_build_object('diagnostic_id',$5::text,'stage',$6::text,'error_code',$4::text))
 WHERE j.id=$1 AND j.status='RUNNING' AND (config->'execution'->>'diagnostic_id' IS NULL OR config->'execution'->>'diagnostic_id'=$5)
 AND EXISTS(SELECT FROM backtest_dispatch WHERE job_id=j.id AND generation=$2)`, n.Job, n.Generation, n.At, n.Code, n.ID, n.Stage)
		if e != nil {
			log.Print("[backtest] diagnostic replay deferred")
			return
		}
		if rows, _ := res.RowsAffected(); rows == 0 {
			var resolved bool
			if r.db.QueryRowContext(ctx, `SELECT j.status IN ('CANCELLED','COMPLETED','FAILED') OR d.generation<>$2 FROM backtest_job j JOIN backtest_dispatch d ON d.job_id=j.id WHERE j.id=$1`, n.Job, n.Generation).Scan(&resolved) != nil || !resolved {
				log.Printf("[backtest] diagnostic conflict id=%s", n.ID)
				continue
			}
		}
		if e = os.Remove(path); e != nil && !os.IsNotExist(e) {
			log.Print("[backtest] diagnostic cleanup deferred")
		}
	}
}
