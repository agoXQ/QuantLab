package server

import (
	"context"
	"github.com/agoXQ/QuantLab/app/user/pb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *UserServiceServer) CheckSession(ctx context.Context, r *pb.CheckSessionRequest) (*pb.CheckSessionResponse, error) {
	if r.UserId == nil || r.SessionVersion == nil || r.GetUserId() <= 0 || r.GetSessionVersion() < 0 {
		return nil, status.Error(codes.InvalidArgument, "invalid identity")
	}
	valid, err := s.svcCtx.SessionValid(ctx, r.GetUserId(), r.GetSessionVersion())
	if err != nil {
		return nil, status.Error(codes.Unavailable, "session check unavailable")
	}
	return &pb.CheckSessionResponse{Valid: &valid}, nil
}
