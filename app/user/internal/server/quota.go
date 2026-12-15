package server

import (
	"context"
	"database/sql"
	"github.com/agoXQ/QuantLab/app/user/pb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"os"
	"strconv"
	"strings"
)

// Resolve only the immutable ID. Never send a profile or an email in the response.
func (s *UserServiceServer) ResolveQuotaTarget(ctx context.Context, req *pb.QuotaEmail) (*pb.QuotaTarget, error) {
	admin, e := strconv.ParseInt(os.Getenv("MCP_QUOTA_ADMIN_ID"), 10, 64)
	caller := metadata.ValueFromIncomingContext(ctx, "x-user-id")
	if e != nil || admin <= 0 || len(caller) != 1 || caller[0] != strconv.FormatInt(admin, 10) {
		return nil, status.Error(codes.PermissionDenied, "denied")
	}
	email := strings.TrimSpace(req.GetEmail())
	if email == "" || len(email) > 254 || strings.Count(email, "@") != 1 {
		return nil, status.Error(codes.InvalidArgument, "invalid email")
	}
	if s.svcCtx.DB == nil {
		return nil, status.Error(codes.Unavailable, "user store unavailable")
	}
	var id sql.NullInt64
	e = s.svcCtx.DB.QueryRowContext(ctx, `SELECT CASE WHEN count(*)=1 THEN min(id) END FROM app_user
 WHERE lower(email)=lower($1) AND EXISTS(SELECT 1 FROM app_user WHERE id=$2 AND status=1)`, email, admin).Scan(&id)
	if e != nil {
		return nil, status.Error(codes.Unavailable, "user store unavailable")
	}
	if !id.Valid {
		return nil, status.Error(codes.NotFound, "no unique account")
	}
	return &pb.QuotaTarget{Id: id.Int64}, nil
}
