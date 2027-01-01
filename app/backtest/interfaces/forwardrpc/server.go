package forwardrpc

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/agoXQ/QuantLab/pkg/researchref"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"strconv"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/agoXQ/QuantLab/app/backtest/application/forward"
	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/pkg/privatecommand"
)

type ForwardServer struct {
	pb.UnimplementedForwardServiceServer
	Backend *forward.Service
}

func (s *ForwardServer) WaitForwardCreates(ctx context.Context, in *pb.ForwardBarrier) (*pb.ForwardResult, error) {
	if !researchref.Local(ctx) {
		return nil, status.Error(codes.PermissionDenied, "internal only")
	}
	if in.GetStrategyId() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "无效策略编号")
	}
	if err := s.Backend.WaitForwardCreates(ctx, in.StrategyId); err != nil {
		return nil, status.Error(codes.Unavailable, "等待模拟盘创建完成后重试")
	}
	return &pb.ForwardResult{}, nil
}

func (s *ForwardServer) call(ctx context.Context, in *pb.ForwardRequest, op string) (*pb.ForwardResult, error) {
	var p forward.M
	if in.Operation != op || json.Unmarshal(in.Body, &p) != nil || p == nil {
		return nil, status.Error(codes.InvalidArgument, "请求不匹配")
	}
	var owner int64
	if op != "board" && op != "entry" && op != "seasons" {
		v := metadata.ValueFromIncomingContext(ctx, "x-user-id")
		if len(v) == 1 {
			owner, _ = strconv.ParseInt(v[0], 10, 64)
		}
		if owner <= 0 || !privatecommand.Valid(ctx, owner, in) {
			return nil, status.Error(codes.Unauthenticated, "登录信息无效")
		}
	}
	out, e := s.Backend.Call(ctx, owner, op, in.Key, p)
	if errors.Is(e, forward.Forbidden) {
		return nil, status.Error(codes.PermissionDenied, "无赛事管理权限")
	}
	if e != nil && (op == "preview" || op == "create" || op == "preview_season" || op == "create_season" || op == "remove") {
		problem := forward.ProblemFor(e)
		if problem != nil {
			kind := codes.InvalidArgument
			switch problem.HTTP {
			case 409:
				kind = codes.AlreadyExists
			case 503:
				kind = codes.Unavailable
			case 404:
				kind = codes.NotFound
			}
			st, err := status.New(kind, problem.Error()).WithDetails(&errdetails.ErrorInfo{Domain: "forward", Reason: strconv.Itoa(problem.Code), Metadata: map[string]string{"slot": problem.Slot}})
			if err == nil {
				return nil, st.Err()
			}
		}
	}
	switch {
	case errors.Is(e, forward.Invalid):
		return nil, status.Error(codes.InvalidArgument, "请求参数无效，请检查当前操作的必填项")
	case errors.Is(e, forward.Conflict):
		return nil, status.Error(codes.AlreadyExists, "请重新预览或检查报名状态")
	case errors.Is(e, sql.ErrNoRows):
		return nil, status.Error(codes.NotFound, "记录不存在")
	case e != nil:
		return nil, status.Error(codes.Unavailable, "模拟盘暂不可用")
	}
	raw, e := json.Marshal(out)
	if e != nil {
		return nil, status.Error(codes.Internal, "结果不可用")
	}
	return &pb.ForwardResult{Body: raw}, nil
}

func (s *ForwardServer) Preview(ctx context.Context, in *pb.ForwardRequest) (*pb.ForwardResult, error) {
	return s.call(ctx, in, "preview")
}

func (s *ForwardServer) Create(ctx context.Context, in *pb.ForwardRequest) (*pb.ForwardResult, error) {
	return s.call(ctx, in, "create")
}

func (s *ForwardServer) List(ctx context.Context, in *pb.ForwardRequest) (*pb.ForwardResult, error) {
	return s.call(ctx, in, "list")
}

func (s *ForwardServer) Detail(ctx context.Context, in *pb.ForwardRequest) (*pb.ForwardResult, error) {
	return s.call(ctx, in, "detail")
}

func (s *ForwardServer) Orders(ctx context.Context, in *pb.ForwardRequest) (*pb.ForwardResult, error) {
	return s.call(ctx, in, "orders")
}

func (s *ForwardServer) Daily(ctx context.Context, in *pb.ForwardRequest) (*pb.ForwardResult, error) {
	return s.call(ctx, in, "daily")
}

func (s *ForwardServer) Stop(ctx context.Context, in *pb.ForwardRequest) (*pb.ForwardResult, error) {
	return s.call(ctx, in, "stop")
}

func (s *ForwardServer) Seasons(ctx context.Context, in *pb.ForwardRequest) (*pb.ForwardResult, error) {
	return s.call(ctx, in, "seasons")
}

func (s *ForwardServer) Board(ctx context.Context, in *pb.ForwardRequest) (*pb.ForwardResult, error) {
	return s.call(ctx, in, "board")
}

func (s *ForwardServer) Entry(ctx context.Context, in *pb.ForwardRequest) (*pb.ForwardResult, error) {
	return s.call(ctx, in, "entry")
}
func (s *ForwardServer) Remove(ctx context.Context, in *pb.ForwardRequest) (*pb.ForwardResult, error) {
	return s.call(ctx, in, "remove")
}
func (s *ForwardServer) AdminSeasons(ctx context.Context, in *pb.ForwardRequest) (*pb.ForwardResult, error) {
	return s.call(ctx, in, "admin_seasons")
}
func (s *ForwardServer) PreviewSeason(ctx context.Context, in *pb.ForwardRequest) (*pb.ForwardResult, error) {
	return s.call(ctx, in, "preview_season")
}
func (s *ForwardServer) CreateSeason(ctx context.Context, in *pb.ForwardRequest) (*pb.ForwardResult, error) {
	return s.call(ctx, in, "create_season")
}
func (s *ForwardServer) SeasonRequest(ctx context.Context, in *pb.ForwardRequest) (*pb.ForwardResult, error) {
	return s.call(ctx, in, "season_request")
}
