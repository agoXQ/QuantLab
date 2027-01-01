package server

import (
	"context"
	"log"
	"time"

	db "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"github.com/agoXQ/QuantLab/app/market/pb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *DashboardServer) BatchStockPolls(ctx context.Context, r *pb.PollBatch) (*pb.PollResults, error) {
	if err := s.check(""); err != nil {
		return nil, err
	}
	user, _ := dashboardCaller(ctx)
	today := time.Now().In(predictionTimezone).Format(time.DateOnly)
	bad := status.Error(codes.InvalidArgument, "无效的投票日期或股票")
	if len(r.Keys) == 0 || len(r.Keys) > 100 {
		return nil, bad
	}
	keys := make([]db.PollKey, 0, len(r.Keys))
	seen := map[string]bool{}
	for _, k := range r.Keys {
		day := k.VoteDate
		if day == "" {
			day = today
		}
		_, err := time.Parse(time.DateOnly, day)
		if err != nil || day > today || len(k.Code) != 6 || k.Code == "000000" || normalizedStockCode(k.Code) != k.Code || len(k.Authors) > 100 || seen[k.Code+day] {
			return nil, bad
		}
		seen[k.Code+day] = true
		keys = append(keys, db.PollKey{Code: k.Code, Day: day, Authors: k.Authors})
	}
	rows, err := s.repo.DailyPolls(ctx, keys, user)
	if err != nil {
		log.Printf("poll read: %v", err)
		return nil, status.Error(codes.Unavailable, "暂时无法读取投票")
	}
	out := &pb.PollResults{}
	now := time.Now().In(predictionTimezone)
	for _, p := range rows {
		start, _ := time.ParseInLocation(time.DateOnly, p.Day, predictionTimezone)
		close := start.AddDate(0, 0, 1)
		out.Items = append(out.Items, &pb.StockPoll{Code: p.Code, Name: p.Name, VoteDate: p.Day, Authors: p.Authors, Mine: p.Mine, UpTenths: p.Up, Closed: !now.Before(close), ServerTime: now.Format(time.RFC3339Nano), ClosesAt: close.Format(time.RFC3339)})
	}
	return out, nil
}

func (s *DashboardServer) CastDailyVote(ctx context.Context, r *pb.DailyVote) (*pb.StockPoll, error) {
	user, err := dashboardCaller(ctx)
	if err != nil {
		return nil, err
	}
	k := r.Key
	if k == nil || k.VoteDate == "" || r.Direction != "up" && r.Direction != "down" {
		return nil, status.Error(codes.InvalidArgument, "请确认日期与方向")
	}
	closed := status.Error(codes.FailedPrecondition, "POLL_CLOSED")
	if k.VoteDate != time.Now().In(predictionTimezone).Format(time.DateOnly) {
		return nil, closed
	}
	read := func() (*pb.StockPoll, error) {
		out, err := s.BatchStockPolls(ctx, &pb.PollBatch{Keys: []*pb.PollKey{k}})
		if err != nil {
			return nil, err
		}
		if len(out.Items) != 1 {
			return nil, status.Error(codes.NotFound, "未找到股票")
		}
		return out.Items[0], nil
	}
	if _, err = read(); err != nil {
		return nil, err
	}
	if err = s.repo.InsertDailyVote(ctx, k.Code, k.VoteDate, user, r.Direction); err == db.ErrPollClosed {
		log.Print("daily vote crossed database date boundary")
		return nil, closed
	} else if err != nil {
		return nil, status.Error(codes.Unavailable, "请重新核对投票")
	}
	return read()
}
