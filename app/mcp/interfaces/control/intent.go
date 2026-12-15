package control

import (
	"context"
	"database/sql"
	"github.com/agoXQ/QuantLab/app/mcp/infrastructure/oauth"
	"github.com/agoXQ/QuantLab/app/mcp/pb"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"time"
)

func (s *Service) GetIntent(ctx context.Context, in *pb.Subject) (*pb.Intent, error) {
	return s.intent(ctx, in, nil, "")
}
func (s *Service) DecideIntent(ctx context.Context, in *pb.IntentDecision) (*pb.Intent, error) {
	if in.Approve && s.StopSaves {
		// Old links cannot turn a pending intent into a command during rollback.
		// A completed decision remains readable on an idempotent retry.
		current, err := s.intent(ctx, in.Subject, nil, "")
		if err != nil {
			return nil, err
		}
		if current.State == "awaiting_confirmation" {
			return nil, unavailable
		}
		if current.Digest != in.Digest {
			return nil, status.Error(codes.FailedPrecondition, "digest changed")
		}
		return current, nil
	}
	return s.intent(ctx, in.Subject, &in.Approve, in.Digest)
}
func (s *Service) intent(ctx context.Context, in *pb.Subject, approve *bool, digest string) (*pb.Intent, error) {
	if in.GetOwner() <= 0 || uuid.Validate(in.Id) != nil {
		return nil, missing
	}
	o, e := s.Store.Intent(ctx, in.Owner, in.Id, approve, digest)
	if e == sql.ErrNoRows {
		return nil, missing
	}
	if e == oauth.Changed {
		return nil, status.Error(codes.FailedPrecondition, "digest changed")
	}
	if e != nil {
		return nil, unavailable
	}
	return &pb.Intent{ClientId: o.Client, State: o.State, Digest: o.Digest, ExpiresAt: o.Expires.UTC().Format(time.RFC3339), PreviewJson: string(o.Payload), Reason: o.Reason, StrategyId: o.Strategy, VersionId: o.Version}, nil
}
