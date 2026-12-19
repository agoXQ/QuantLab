package server

import (
	"context"
	"database/sql"
	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/google/uuid"
	"strconv"
	"time"
)

// SettleResearch is only available to the signed internal MCP client. A
// duplicate acknowledgement can neither reverse nor replace a prior decision.
func (s *BacktestServiceServer) SettleResearch(ctx context.Context, q *pb.ResearchSettlement) (*pb.TerminalReceipt, error) {
	owner := s.owner(ctx, q)
	if owner <= 0 || q.JobId <= 0 || uuid.Validate(q.CommandId) != nil {
		return nil, denied
	}
	db := s.svcCtx.DB
	r := new(pb.TerminalReceipt)
	var at time.Time
	e := db.QueryRowContext(ctx, "SELECT generation,terminal,cause,started,occurred_at FROM backtest_terminal WHERE command_id=$1 AND owner_id=$2 AND job_id=$3", q.CommandId, owner, q.JobId).Scan(&r.Generation, &r.Terminal, &r.Cause, &r.Started, &at)
	if e == sql.ErrNoRows && q.Decision == "" {
		return r, nil
	}
	if e != nil {
		return nil, unavailable
	}
	// One immutable terminal event per original command.
	r.EventId = q.CommandId
	r.CommandId = q.CommandId
	r.OwnerId = strconv.FormatInt(owner, 10)
	r.JobId = q.JobId
	r.OccurredAt = at.UTC().Format(time.RFC3339Nano)
	if q.Decision == "" {
		return r, nil
	}
	if q.SettlementRevision <= 0 || q.Generation != r.Generation || (q.Decision != "pending" && q.Decision != "consumed" && q.Decision != "released" && q.Decision != "refunded") {
		return nil, denied
	}
	result, e := db.ExecContext(ctx, `UPDATE backtest_terminal SET quota_status=$2, settlement_revision=$3
 WHERE command_id=$1 AND job_id=$4 AND owner_id=$5 AND generation=$6
 AND ((settlement_revision<$3 AND quota_status IN ('pending',$2)) OR (settlement_revision=$3 AND quota_status=$2))`, q.CommandId, q.Decision, q.SettlementRevision, q.JobId, owner, r.Generation)
	if e != nil {
		return nil, unavailable
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return nil, denied
	}
	return r, nil
}
