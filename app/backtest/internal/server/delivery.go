package server

import (
	"context"
	"database/sql"
	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/google/uuid"
)

// AcknowledgePreview is called after MCP has durably fenced the credential.
// After this succeeds the collector cannot infer non-use from expiry alone.
func (s *BacktestServiceServer) AcknowledgePreview(ctx context.Context, q *pb.PreviewAcknowledgement) (*pb.PreviewAcknowledged, error) {
	owner := s.owner(ctx, q)
	if owner <= 0 || q.ClientId == "" || q.Digest == "" || uuid.Validate(q.GrantId) != nil || uuid.Validate(q.PreviewId) != nil {
		return nil, denied
	}
	var id string
	err := s.svcCtx.DB.QueryRowContext(ctx, `UPDATE backtest_preflight SET delivery=2
 WHERE id=$1 AND owner_id=$2 AND client_id=$3 AND grant_id=$4 AND digest=$5
 AND command_id IS NULL AND delivery IN (1,2) AND body IS NOT NULL AND expires_at>clock_timestamp()
 RETURNING id`, q.PreviewId, owner, q.ClientId, q.GrantId, q.Digest).Scan(&id)
	if err == sql.ErrNoRows {
		return &pb.PreviewAcknowledged{}, nil
	}
	if err != nil {
		return nil, unavailable
	}
	return &pb.PreviewAcknowledged{Acknowledged: true}, nil
}
