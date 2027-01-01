package server

import (
	"context"
	"database/sql"
	marketingest "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"time"

	"github.com/agoXQ/QuantLab/app/market/pb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
)

var predictionTimezone = time.FixedZone("Asia/Shanghai", 8*60*60)

func (s *DashboardServer) StockPredictionPoll(ctx context.Context, req *pb.StockPredictionPollRequest) (*structpb.Struct, error) {
	if err := s.check(""); err != nil {
		return nil, err
	}
	user, err := dashboardCaller(ctx)
	if err != nil {
		return nil, err
	}
	code, direction := normalizedStockCode(req.GetCode()), req.GetDirection()
	if code == "" || code == "000000" || (direction != "" && direction != "up" && direction != "down") {
		return nil, status.Error(codes.InvalidArgument, "股票代码或投票方向无效")
	}
	today := time.Now().In(predictionTimezone).Format(time.DateOnly)
	raw, err := s.repo.StockPredictionPoll(ctx, code, today, user, direction)
	if err == marketingest.ErrPollClosed {
		return nil, status.Error(codes.FailedPrecondition, "POLL_CLOSED")
	}
	if err == sql.ErrNoRows {
		return nil, status.Error(codes.NotFound, "未找到该股票")
	}
	return payload(raw, err)
}
