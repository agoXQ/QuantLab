package server

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"github.com/agoXQ/QuantLab/app/market/pb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
)

type ResearchServer struct {
	pb.UnimplementedMarketResearchServiceServer
	repo marketingest.Dashboard
}

func NewResearchServer(db *sql.DB) *ResearchServer {
	return &ResearchServer{repo: marketingest.Dashboard{DB: db}}
}

func (s *ResearchServer) owner(ctx context.Context) (int64, error) {
	id, err := dashboardCaller(ctx)
	if err != nil {
		return 0, err
	}
	if s.repo.DB == nil {
		return 0, status.Error(codes.Unavailable, "自选与信号跟踪暂不可用")
	}
	return id, nil
}

func dashboardCaller(ctx context.Context) (int64, error) {
	values := metadata.ValueFromIncomingContext(ctx, "x-user-id")
	if len(values) == 1 {
		id, err := strconv.ParseInt(values[0], 10, 64)
		if err == nil && id > 0 {
			return id, nil
		}
	}
	return 0, status.Error(codes.Unauthenticated, "请先登录")
}

var stockCode = regexp.MustCompile(`^[0-9]{6}(\.(SH|SZ|BJ))?$`)
var signalHash = regexp.MustCompile(`^[0-9a-f]{64}$`)

func normalizedStockCode(raw string) string {
	v := strings.ToUpper(strings.TrimSpace(raw))
	if !stockCode.MatchString(v) {
		return ""
	}
	return v[:6]
}

func researchStocks(input []*pb.DashboardResearchStock, importLocal bool) ([]marketingest.ResearchStock, error) {
	if len(input) == 0 || len(input) > 1000 {
		return nil, status.Error(codes.InvalidArgument, "每次可提交 1 至 1000 只股票")
	}
	out := make([]marketingest.ResearchStock, 0, len(input))
	seen := make(map[string]bool, len(input))
	now := time.Now()
	for _, row := range input {
		code := normalizedStockCode(row.GetStockCode())
		if code == "" || len(row.GetStockName()) > 384 || len(row.GetExchange()) > 64 || len(row.GetIndustry()) > 384 {
			return nil, status.Error(codes.InvalidArgument, "股票资料格式无效")
		}
		if seen[code] {
			continue
		}
		seen[code] = true
		item := marketingest.ResearchStock{
			Code: code, Name: row.GetStockName(), Exchange: row.GetExchange(), Industry: row.GetIndustry(), Rank: row.GetRank(), Score: row.Score,
		}
		if importLocal && row.GetAddedAt() != "" {
			date, err := time.Parse(time.RFC3339, row.GetAddedAt())
			if err == nil && !date.After(now.Add(time.Minute)) && date.Year() >= 2020 {
				at := date.Format(time.RFC3339Nano)
				item.AddedAt = &at
			}
		}
		out = append(out, item)
	}
	return out, nil
}

func researchResult(values map[string]any, err error) (*structpb.Struct, error) {
	if err != nil {
		log.Printf("[market research] write: %v", err)
		return nil, status.Error(codes.Unavailable, "操作暂未完成，请重试")
	}
	return structpb.NewStruct(values)
}

func (s *ResearchServer) Watchlist(ctx context.Context, in *pb.DashboardWatchlistRequest) (*structpb.Struct, error) {
	id, err := s.owner(ctx)
	if err != nil {
		return nil, err
	}
	if !validDate(in.GetDate()) {
		return nil, status.Error(codes.InvalidArgument, "交易日格式无效")
	}
	horizon := in.GetHorizon()
	if horizon == 0 {
		horizon = 10
	}
	if horizon < 1 || horizon > 250 {
		return nil, status.Error(codes.InvalidArgument, "观察期须为 1 至 250 个交易日")
	}
	return payload(s.repo.Watchlist(ctx, id, in.GetDate(), horizon))
}

func (s *ResearchServer) AddWatchStocks(ctx context.Context, in *pb.DashboardAddStocksRequest) (*structpb.Struct, error) {
	id, err := s.owner(ctx)
	if err != nil {
		return nil, err
	}
	items, err := researchStocks(in.GetItems(), in.GetImportLocal())
	if err != nil {
		return nil, err
	}
	count, err := s.repo.AddWatchStocks(ctx, id, items, in.GetImportLocal())
	return researchResult(map[string]any{"added": count, "unchanged": int64(len(items)) - count}, err)
}

func (s *ResearchServer) RemoveWatchStock(ctx context.Context, in *pb.DashboardResearchStock) (*structpb.Struct, error) {
	id, err := s.owner(ctx)
	if err != nil {
		return nil, err
	}
	code := normalizedStockCode(in.GetStockCode())
	if code == "" {
		return nil, status.Error(codes.InvalidArgument, "股票代码无效")
	}
	return researchResult(map[string]any{}, s.repo.RemoveWatchStock(ctx, id, code))
}

func (s *ResearchServer) SaveSignals(ctx context.Context, in *pb.DashboardSignalBatchRequest) (*structpb.Struct, error) {
	id, err := s.owner(ctx)
	if err != nil {
		return nil, err
	}
	now := time.Now().In(time.FixedZone("Asia/Shanghai", 8*3600))
	if date := in.GetTradeDate(); !validDate(date) || date == "" || date > now.Format(time.DateOnly) ||
		(date == now.Format(time.DateOnly) && now.Hour() < 15) {
		return nil, status.Error(codes.InvalidArgument, "请选择已收盘的交易日")
	}
	if in.GetStrategyId() <= 0 || in.GetVersionId() <= 0 || !signalHash.MatchString(in.GetFormulaHash()) ||
		len(in.GetDataVersion()) > 64 || in.GetDataVersion() == "" || in.GetUniverseSize() < 1 {
		return nil, status.Error(codes.InvalidArgument, "策略版本或选股批次信息无效")
	}
	items, err := researchStocks(in.GetItems(), false)
	if err != nil {
		return nil, err
	}
	if int(in.GetUniverseSize()) < len(items) {
		return nil, status.Error(codes.InvalidArgument, "候选数量与结果不一致")
	}
	for i := range items {
		items[i].Rank = int32(i + 1)
	}
	batchID, created, err := s.repo.SaveSignals(ctx, id, marketingest.SignalBatch{
		StrategyID: in.GetStrategyId(), VersionID: in.GetVersionId(), TradeDate: in.GetTradeDate(),
		FormulaHash: in.GetFormulaHash(), DataVersion: in.GetDataVersion(), UniverseSize: in.GetUniverseSize(),
		UniverseFilter: in.GetUniverseFilter().AsMap(), Items: items,
	})
	if errors.Is(err, marketingest.ErrSignalDate) {
		return nil, status.Error(codes.FailedPrecondition, "公式行情版本缺少所选日的报价，请改用有完整行情的交易日重新选股")
	}
	return researchResult(map[string]any{"batch_id": batchID, "created": created}, err)
}

func (s *ResearchServer) SignalBatches(ctx context.Context, in *pb.DashboardSignalQuery) (*structpb.Struct, error) {
	id, err := s.owner(ctx)
	if err != nil {
		return nil, err
	}
	return payload(s.repo.SignalBatches(ctx, id, in.GetStrategyId(), in.GetVersionId()))
}

func (s *ResearchServer) SignalResults(ctx context.Context, in *pb.DashboardSignalQuery) (*structpb.Struct, error) {
	id, err := s.owner(ctx)
	if err != nil {
		return nil, err
	}
	return payload(s.repo.SignalResults(ctx, id, in.GetStrategyId(), in.GetVersionId(), in.GetBatchId()))
}
