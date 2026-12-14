package server

import (
	"context"
	"encoding/json"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/breadth"
	"github.com/agoXQ/QuantLab/app/market/pb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
	"log"
)

func (s *DashboardServer) Breadth(ctx context.Context, in *pb.BreadthRequest) (*structpb.Struct, error) {
	return s.breadth(ctx, in, false)
}
func (s *DashboardServer) BreadthDetails(ctx context.Context, in *pb.BreadthRequest) (*structpb.Struct, error) {
	return s.breadth(ctx, in, true)
}
func (s *DashboardServer) breadth(ctx context.Context, in *pb.BreadthRequest, detail bool) (*structpb.Struct, error) {
	q := breadth.Query{Scope: in.Scope, Date: in.Date, Code: in.Code, Guest: in.GuestCodes, Period: int(in.Period), Page: int(in.Page), Metric: in.Metric, Snapshot: in.Snapshot}
	if in.Scope == "watchlist" && len(metadata.ValueFromIncomingContext(ctx, "x-user-id")) > 0 {
		owner, e := dashboardCaller(ctx)
		if e != nil {
			return nil, e
		}
		q.Owner = owner
	}
	if !q.Valid(detail) {
		return nil, status.Error(codes.InvalidArgument, "市场宽度参数错误")
	}
	if s.repo.DB == nil {
		return nil, status.Error(codes.Unavailable, "市场宽度暂不可用")
	}
	data, e := breadth.Read(ctx, s.repo.DB, q)
	if e == breadth.ErrInvalid {
		return nil, status.Error(codes.InvalidArgument, "行业或参数无效")
	}
	if e == breadth.ErrConflict {
		return nil, status.Error(codes.AlreadyExists, "统计已更新，请重新查看")
	}
	if e != nil {
		log.Printf("breadth read: %v", e)
		return nil, status.Error(codes.Unavailable, "市场宽度暂不可用")
	}
	raw, e := json.Marshal(data)
	if e != nil {
		return nil, e
	}
	var out structpb.Struct
	if e = json.Unmarshal(raw, &out); e != nil {
		return nil, e
	}
	return &out, nil
}
