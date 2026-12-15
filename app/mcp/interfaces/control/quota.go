package control

import (
	"context"
	"github.com/agoXQ/QuantLab/app/mcp/infrastructure/oauth"
	"github.com/agoXQ/QuantLab/app/mcp/pb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"os"
	"strconv"
)

func (s *Service) ManageQuota(ctx context.Context, in *pb.QuotaRequest) (*pb.QuotaView, error) {
	admin, e := strconv.ParseInt(os.Getenv("MCP_QUOTA_ADMIN_ID"), 10, 64)
	if e != nil || admin <= 0 || in.GetActor() != admin || s.StopGrants {
		return nil, status.Error(codes.PermissionDenied, "denied")
	}
	var edit *oauth.QuotaEdit
	switch in.Mode {
	case "lookup":
	case "reset", "set":
		edit = &oauth.QuotaEdit{Limit: in.Limit, Version: in.Version, Reason: in.Reason, Reset: in.Mode == "reset"}
	default:
		return nil, status.Error(codes.InvalidArgument, "invalid mode")
	}
	q, e := s.Store.AccountQuota(ctx, admin, in.Target, edit)
	switch e {
	case oauth.Conflict:
		return nil, status.Error(codes.Aborted, "changed")
	case oauth.InvalidQuota:
		return nil, status.Error(codes.InvalidArgument, "invalid input")
	case nil:
		return &pb.QuotaView{Limit: q.Limit, Used: q.Used, Remaining: q.Remaining, Version: q.Version, Source: q.Source}, nil
	default:
		return nil, unavailable
	}
}

// GetMyQuota uses only the authenticated subject supplied by Gateway.
func (s *Service) GetMyQuota(ctx context.Context, subject *pb.Subject) (*pb.QuotaView, error) {
	if subject.GetOwner() <= 0 || subject.GetId() != "" {
		return nil, status.Error(codes.PermissionDenied, "invalid subject")
	}
	q, err := s.Store.MyQuota(ctx, subject.Owner)
	if err != nil {
		return nil, unavailable
	}
	return &pb.QuotaView{Limit: q.Limit, Used: q.Used, Remaining: q.Remaining, Source: q.Source}, nil
}
