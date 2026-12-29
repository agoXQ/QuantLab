package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"log"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"github.com/agoXQ/QuantLab/app/market/pb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
)

type DashboardServer struct {
	pb.UnimplementedMarketDashboardServiceServer
	repo  marketingest.Dashboard
	chart marketingest.StockChart
}

func NewDashboardServer(db *sql.DB) *DashboardServer {
	return &DashboardServer{repo: marketingest.Dashboard{DB: db}, chart: marketingest.NewStockChart(db, os.Getenv("DAOSHARE_API_KEY"))}
}

var dashboardCode = regexp.MustCompile(`^[A-Z0-9]{1,15}(\.[A-Z0-9]{1,8})?$`)

func validDate(date string) bool {
	if date == "" {
		return true
	}
	parsed, err := time.Parse(time.DateOnly, date)
	return err == nil && parsed.Format(time.DateOnly) == date
}

func (s *DashboardServer) check(date string) error {
	if !validDate(date) {
		return status.Error(codes.InvalidArgument, "invalid trading date")
	}
	if s.repo.DB == nil {
		return status.Error(codes.Unavailable, "dashboard storage unavailable")
	}
	return nil
}

func payload(raw json.RawMessage, err error) (*structpb.Struct, error) {
	if err != nil {
		log.Printf("[market dashboard] query: %v", err)
		return nil, status.Error(codes.Unavailable, "dashboard data unavailable")
	}
	result := new(structpb.Struct)
	if err := result.UnmarshalJSON(raw); err != nil {
		return nil, status.Error(codes.Internal, "invalid dashboard response")
	}
	return result, nil
}

func (s *DashboardServer) Funds(ctx context.Context, in *pb.DashboardDateRequest) (*structpb.Struct, error) {
	if err := s.check(in.GetDate()); err != nil {
		return nil, err
	}
	return payload(s.repo.Funds(ctx, in.GetDate()))
}

var fundCategories = map[string]string{
	"industry": "行业", "concept": "概念", "region": "地域", "stock": "",
}

func (s *DashboardServer) FundRankings(ctx context.Context, in *pb.DashboardFundRankingsRequest) (*structpb.Struct, error) {
	if in.GetDate() == "" || strings.HasPrefix(in.GetDate(), "0000-") {
		return nil, status.Error(codes.InvalidArgument, "invalid trading date")
	}
	category, ok := fundCategories[in.Category]
	if !ok || (in.Direction != "inflow" && in.Direction != "outflow") || in.Page < 1 {
		return nil, status.Error(codes.InvalidArgument, "invalid fund ranking parameters")
	}
	if err := s.check(in.Date); err != nil {
		return nil, err
	}
	result, err := payload(s.repo.FundRankings(ctx, in.Date, category, in.Direction == "inflow", in.Page))
	if err != nil {
		return nil, err
	}
	result.Fields["category"] = structpb.NewStringValue(in.Category)
	result.Fields["direction"] = structpb.NewStringValue(in.Direction)
	return result, nil
}

func (s *DashboardServer) Overview(ctx context.Context, in *pb.DashboardDateRequest) (*structpb.Struct, error) {
	if err := s.check(in.GetDate()); err != nil {
		return nil, err
	}
	return payload(s.repo.Overview(ctx, in.GetDate()))
}

func (s *DashboardServer) Turnover(ctx context.Context, in *pb.DashboardTurnoverRequest) (*structpb.Struct, error) {
	if err := s.check(in.GetDate()); err != nil {
		return nil, err
	}
	page := in.GetPage()
	if page < 1 || page > 1000 {
		return nil, status.Error(codes.InvalidArgument, "invalid ranking page")
	}
	return payload(s.repo.Turnover(ctx, in.GetDate(), page))
}

func (s *DashboardServer) Quotes(ctx context.Context, in *pb.DashboardQuotesRequest) (*structpb.Struct, error) {
	if err := s.check(in.GetDate()); err != nil {
		return nil, err
	}
	if len(in.GetCodes()) < 1 || len(in.GetCodes()) > 100 {
		return nil, status.Error(codes.InvalidArgument, "expected 1 to 100 stock codes")
	}
	symbols := make([]string, 0, len(in.GetCodes()))
	seen := make(map[string]bool)
	for _, code := range in.GetCodes() {
		code = strings.ToUpper(strings.TrimSpace(code))
		if !dashboardCode.MatchString(code) {
			return nil, status.Error(codes.InvalidArgument, "invalid stock code")
		}
		if !seen[code] {
			seen[code] = true
			symbols = append(symbols, code)
		}
	}
	return payload(s.repo.Quotes(ctx, in.GetDate(), symbols))
}

func (s *DashboardServer) Sectors(ctx context.Context, in *pb.DashboardDateRequest) (*structpb.Struct, error) {
	if err := s.check(in.GetDate()); err != nil {
		return nil, err
	}
	return payload(s.repo.Sectors(ctx, in.GetDate()))
}

func (s *DashboardServer) Sector(ctx context.Context, in *pb.DashboardSymbolRequest) (*structpb.Struct, error) {
	if err := s.check(in.GetDate()); err != nil {
		return nil, err
	}
	code := strings.ToUpper(in.GetCode())
	if !dashboardCode.MatchString(code) {
		return nil, status.Error(codes.InvalidArgument, "invalid sector code")
	}
	return payload(s.repo.Sector(ctx, in.GetDate(), code))
}

func (s *DashboardServer) ETFs(ctx context.Context, in *pb.DashboardETFRequest) (*structpb.Struct, error) {
	if err := s.check(in.GetDate()); err != nil {
		return nil, err
	}
	if len(in.GetIndexCode()) > 32 {
		return nil, status.Error(codes.InvalidArgument, "invalid index code")
	}
	return payload(s.repo.ETFs(ctx, in.GetDate(), in.GetIndexCode()))
}

func (s *DashboardServer) History(ctx context.Context, in *pb.DashboardSymbolRequest) (*structpb.Struct, error) {
	if err := s.check(in.GetDate()); err != nil {
		return nil, err
	}
	code, start, end := strings.ToUpper(in.GetCode()), in.GetStartDate(), in.GetDate()
	if !dashboardCode.MatchString(code) || !validDate(start) || (start != "" && end != "" && start > end) {
		return nil, status.Error(codes.InvalidArgument, "invalid security code or date range")
	}
	limit := in.GetLimit()
	if limit <= 0 {
		limit = 240
	}
	if in.GetChart() && !in.GetEtf() {
		if normalizedStockCode(code) == "" {
			return nil, status.Error(codes.InvalidArgument, "invalid stock code")
		}
		return payload(s.chart.History(ctx, code, start, end, min(limit, 500)))
	}
	return payload(s.repo.History(ctx, code, start, end, min(limit, 2000), in.GetEtf()))
}

func (s *DashboardServer) GetForecast(ctx context.Context, in *pb.DashboardForecastRequest) (*structpb.Struct, error) {
	if err := s.check(""); err != nil {
		return nil, err
	}
	if in.GetId() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "invalid forecast ID")
	}
	raw, err := s.repo.LegacyForecast(ctx, in.GetId())
	if err == sql.ErrNoRows {
		return nil, status.Error(codes.NotFound, "forecast unavailable")
	}
	return payload(raw, err)
}

func (s *DashboardServer) ChartContext(ctx context.Context, in *pb.ChartContextRequest) (*structpb.Struct, error) {
	if err := s.check(in.End); err != nil {
		return nil, err
	}
	code := strings.ToUpper(in.Code)
	if normalizedStockCode(code) == "" || in.Start == "" || in.End == "" || !validDate(in.Start) || in.Start > in.End || !validDate(in.Before) || in.Source != "daoshare" || !marketingest.ChartGroupsValid(in.Groups) {
		return nil, status.Error(codes.InvalidArgument, "invalid chart query")
	}
	raw, err := s.repo.ChartContext(ctx, code, in.Start, in.End, in.Before, in.Version, in.Groups)
	if err == marketingest.ErrChartVersion {
		return nil, status.Error(codes.AlreadyExists, "chart version changed")
	}
	return payload(raw, err)
}
