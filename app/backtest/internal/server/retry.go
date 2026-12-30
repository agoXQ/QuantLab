package server

import (
	"context"
	"database/sql"
	"encoding/json"
	store "github.com/agoXQ/QuantLab/app/backtest/infrastructure/frozen"
	"github.com/agoXQ/QuantLab/app/backtest/internal/svc"
	"strconv"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/google/uuid"
)

// Reissue only a sealed input from a failed job. The new credential is
// independently authorized and one-shot, even when the version is shared.
func retryPreview(ctx context.Context, db, market *sql.DB, owner int64, q *pb.ResearchPreview, version string) (*pb.PreflightResult, error) {
	reject := func() (*pb.PreflightResult, error) {
		return &pb.PreflightResult{Reason: "INPUT_SNAPSHOT_UNAVAILABLE"}, nil
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, unavailable
	}
	defer tx.Rollback()
	var old, digest, key string
	var ciphertext []byte
	err = tx.QueryRowContext(ctx, `SELECT p.id,p.digest,p.body,r.snapshot_id
 FROM backtest_job j JOIN backtest_command_receipt c ON c.job_id=j.id AND c.owner_id=j.user_id AND c.reason=''
 JOIN backtest_preflight p ON p.command_id=c.command_id AND p.owner_id=j.user_id
 JOIN replay_ref r ON r.subject_id=j.id::text AND r.kind='job'
 JOIN replay_manifest m ON m.snapshot_id=r.snapshot_id AND m.owner_id=j.user_id AND m.state='ready'
 WHERE j.id=$1 AND j.user_id=$2 AND j.status='FAILED' AND j.error_message IS DISTINCT FROM 'DELISTED_HOLDING' AND p.body IS NOT NULL
 AND ($3::bigint=0 OR j.finished_at IS NULL OR j.finished_at>now()-$3::bigint*interval '1 second')
 FOR SHARE OF r,m,j,p`, q.RetryOfJobId, owner, store.RetrySeconds()).Scan(&old, &digest, &ciphertext, &key)
	if err == sql.ErrNoRows {
		return reject()
	}
	if err != nil {
		return nil, unavailable
	}
	a, err := cryptPreview()
	if err != nil {
		return nil, unavailable
	}
	raw, err := a.Open(nil, nil, ciphertext, []byte(old+digest))
	var f frozen
	if err != nil || json.Unmarshal(raw, &f) != nil || f.Job == nil || fingerprint(f) != digest || f.Engine != engine || f.Version != version {
		return reject()
	}
	j := f.Job
	if j.UserID != owner || j.Config.CoverageDigest != f.Coverage || j.Config.SnapshotID != key || j.Config.SnapshotFormat != 2 || j.StrategyID != q.StrategyId || j.VersionID != q.VersionId || j.Range.Start.Format(time.DateOnly) != q.Start || j.Range.End.Format(time.DateOnly) != q.End {
		return reject()
	}
	ok, err := store.VerifyRetry(ctx, tx, j)
	if err != nil {
		return nil, unavailable
	}
	if !ok {
		return reject()
	}
	if svc.VerifyAccount(ctx, market, j, false) != nil {
		return reject()
	}
	j.Config.RetryOfJobID = q.RetryOfJobId
	var summary map[string]json.RawMessage
	if json.Unmarshal(f.Summary, &summary) != nil || summary == nil {
		return reject()
	}
	summary["retry_of_job_id"], _ = json.Marshal(strconv.FormatInt(q.RetryOfJobId, 10))
	f.Summary, err = json.Marshal(summary)
	if err != nil {
		return nil, unavailable
	}
	id := uuid.NewString()
	if _, err = tx.ExecContext(ctx, "INSERT INTO replay_ref(kind,subject_id,snapshot_id) VALUES('preview',$1,$2)", id, key); err != nil {
		return nil, unavailable
	}
	return sealPreview(ctx, tx, owner, q, id, f)
}

// ReleaseUnusedPreview requires the MCP side to have fenced the credential
// before requesting removal. Accepted commands and job refs remain protected.
func (s *BacktestServiceServer) ReleaseUnusedPreview(ctx context.Context, q *pb.ExpiredPreview) (*pb.PreviewRelease, error) {
	owner := s.owner(ctx, q)
	if owner <= 0 || uuid.Validate(q.PreviewId) != nil || uuid.Validate(q.GrantId) != nil {
		return nil, denied
	}
	var released bool
	err := s.svcCtx.DB.QueryRowContext(ctx, `WITH expired AS (
 UPDATE backtest_preflight SET body=NULL WHERE id=$1 AND owner_id=$2 AND grant_id=$3 AND digest=$4
 AND expires_at<=clock_timestamp() AND command_id IS NULL RETURNING id
 ), removed AS (DELETE FROM replay_ref r USING expired e WHERE r.kind='preview' AND r.subject_id=e.id::text)
 SELECT EXISTS(SELECT FROM expired)`, q.PreviewId, owner, q.GrantId, q.Digest).Scan(&released)
	if err != nil {
		return nil, unavailable
	}
	return &pb.PreviewRelease{Released: released}, nil
}
