package logic

import (
	"context"
	"github.com/agoXQ/QuantLab/app/training/infrastructure/marketdata"

	commonv1 "github.com/agoXQ/QuantLab/api/common/v1"
	appTraining "github.com/agoXQ/QuantLab/app/training/application/training"
	dom "github.com/agoXQ/QuantLab/app/training/domain/training"
	"github.com/agoXQ/QuantLab/app/training/internal/svc"
	"github.com/agoXQ/QuantLab/app/training/pb"
	"github.com/zeromicro/go-zero/core/logx"
)

type TrainingLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewTrainingLogic(ctx context.Context, svcCtx *svc.ServiceContext) *TrainingLogic {
	return &TrainingLogic{ctx: ctx, svcCtx: svcCtx, Logger: logx.WithContext(ctx)}
}

func (l *TrainingLogic) CreateTraining(in *pb.CreateTrainingRequest) (*pb.CreateTrainingResponse, error) {
	res, err := l.svcCtx.Service.CreateTraining(l.ctx, appTraining.CreateTrainingRequest{UserID: userIDFromContext(l.ctx), Mode: modeFromProto(in.Mode), FormulaID: in.FormulaId, FormulaText: in.FormulaText, FormulaProfile: in.FormulaProfile, Market: in.Market, Exchange: in.Exchange, SelectedDate: in.SelectedDate, AdjustmentType: in.AdjustmentType, BarCount: int(in.BarCount), FilterConfig: filterConfig(in.FilterConfig), FeeConfig: feeConfig(in.FeeConfig), OrderConfig: orderConfig(in.OrderConfig), MarginConfig: marginConfig(in.MarginConfig), ClientRequestID: in.ClientRequestId, SourceStrategyID: in.SourceStrategyId, SourceVersionID: in.SourceVersionId})
	if err != nil {
		return nil, err
	}
	return &pb.CreateTrainingResponse{BatchId: res.Batch.BatchID, Opportunities: opportunitiesToProto(res.Opportunities, false)}, nil
}

func (l *TrainingLogic) ListOpportunities(in *pb.ListOpportunitiesRequest) (*pb.ListOpportunitiesResponse, error) {
	items, err := l.svcCtx.Service.ListOpportunities(l.ctx, userIDFromContext(l.ctx), in.BatchId)
	if err != nil {
		return nil, err
	}
	out := make([]*pb.TrainingOpportunity, 0, len(items))
	for _, item := range items {
		out = append(out, opportunityToProto(item, item.Status == dom.OpportunityCompleted))
	}
	return &pb.ListOpportunitiesResponse{Opportunities: out}, nil
}

func (l *TrainingLogic) StartSession(in *pb.StartSessionRequest) (*pb.StartSessionResponse, error) {
	view, err := l.svcCtx.Service.StartSession(l.ctx, userIDFromContext(l.ctx), in.OpportunityId)
	if err != nil {
		return nil, err
	}
	return &pb.StartSessionResponse{Session: sessionToProto(view)}, nil
}

func (l *TrainingLogic) GetSession(in *pb.GetSessionRequest) (*pb.GetSessionResponse, error) {
	view, err := l.svcCtx.Service.GetSession(l.ctx, userIDFromContext(l.ctx), in.SessionId)
	if err != nil {
		return nil, err
	}
	return &pb.GetSessionResponse{Session: sessionToProto(view)}, nil
}

func (l *TrainingLogic) GetActiveSession() (*pb.GetActiveSessionResponse, error) {
	active, err := l.svcCtx.Service.GetActiveSession(l.ctx, userIDFromContext(l.ctx))
	if err != nil {
		return nil, err
	}
	if active == nil {
		return &pb.GetActiveSessionResponse{}, nil
	}
	return &pb.GetActiveSessionResponse{
		Session: sessionToProto(active.View), BatchId: active.BatchID,
		TrainingStartBarIndex: int32(active.View.TrainingStartBarIndex),
	}, nil
}

func (l *TrainingLogic) ListSessionBars(in *pb.ListSessionBarsRequest) (*pb.ListSessionBarsResponse, error) {
	res, err := l.svcCtx.Service.ListSessionBars(l.ctx, userIDFromContext(l.ctx), in.SessionId, int(in.BeforeBarIndex), int(in.Limit))
	if err != nil {
		return nil, err
	}
	reveal := res.Session != nil && (!res.Session.BlindMode || res.Session.Status == dom.SessionCompleted || res.Session.Status == dom.SessionBankruptSettled)
	return &pb.ListSessionBarsResponse{Bars: barsToProto(res.Bars, res.Session, reveal), HasMore: res.HasMore}, nil
}

func (l *TrainingLogic) AdvanceStage(in *pb.AdvanceStageRequest) (*pb.AdvanceStageResponse, error) {
	view, err := l.svcCtx.Service.AdvanceStage(l.ctx, userIDFromContext(l.ctx), in.SessionId)
	if err != nil {
		return nil, err
	}
	return &pb.AdvanceStageResponse{Session: sessionToProto(view), Result: resultToProto(view.Result)}, nil
}

func (l *TrainingLogic) PlaceOrder(in *pb.PlaceOrderRequest) (*pb.PlaceOrderResponse, error) {
	order, trade, view, err := l.svcCtx.Service.PlaceOrder(l.ctx, appTraining.PlaceOrderRequest{UserID: userIDFromContext(l.ctx), SessionID: in.SessionId, Side: sideFromProto(in.Side), OrderType: orderTypeFromProto(in.OrderType), Price: in.Price, HandCount: in.HandCount, TimeInForce: tifFromProto(in.TimeInForce), ClientOrderID: in.ClientOrderId})
	if err != nil {
		return nil, err
	}
	return &pb.PlaceOrderResponse{Order: orderToProto(order), Trade: tradeToProto(trade), Session: sessionToProto(view)}, nil
}

func (l *TrainingLogic) CancelOrder(in *pb.CancelOrderRequest) (*pb.CancelOrderResponse, error) {
	order, view, err := l.svcCtx.Service.CancelOrder(l.ctx, userIDFromContext(l.ctx), in.SessionId, in.OrderId)
	if err != nil {
		return nil, err
	}
	return &pb.CancelOrderResponse{Order: orderToProto(order), Session: sessionToProto(view)}, nil
}

func (l *TrainingLogic) CompleteSession(in *pb.CompleteSessionRequest) (*pb.CompleteSessionResponse, error) {
	result, err := l.svcCtx.Service.CompleteSession(l.ctx, userIDFromContext(l.ctx), in.SessionId)
	if err != nil {
		return nil, err
	}
	return &pb.CompleteSessionResponse{Result: resultToProto(result)}, nil
}

func (l *TrainingLogic) GetResult(in *pb.GetResultRequest) (*pb.GetResultResponse, error) {
	result, err := l.svcCtx.Service.GetResult(l.ctx, userIDFromContext(l.ctx), in.SessionId)
	if err != nil {
		return nil, err
	}
	return &pb.GetResultResponse{Result: resultToProto(result)}, nil
}

func (l *TrainingLogic) GetReplay(in *pb.GetReplayRequest) (*pb.GetReplayResponse, error) {
	view, err := l.svcCtx.Service.GetReplay(l.ctx, userIDFromContext(l.ctx), in.SessionId)
	if err != nil {
		return nil, err
	}
	return &pb.GetReplayResponse{Session: sessionToProto(view), Bars: barsToProto(view.Bars, view.Session, true), Orders: ordersToProto(view.Orders), Trades: tradesToProto(view.Trades), Snapshots: snapshotsToProto(view.Snapshots), Result: resultToProto(view.Result)}, nil
}

func (l *TrainingLogic) GetTrainingAccount(*pb.GetTrainingAccountRequest) (*pb.GetTrainingAccountResponse, error) {
	account, err := l.svcCtx.Service.GetAccount(l.ctx, userIDFromContext(l.ctx))
	if err != nil {
		return nil, err
	}
	return &pb.GetTrainingAccountResponse{Account: accountToProto(account)}, nil
}

func (l *TrainingLogic) ResetTrainingAccount(*pb.ResetTrainingAccountRequest) (*pb.ResetTrainingAccountResponse, error) {
	account, err := l.svcCtx.Service.ResetAccount(l.ctx, userIDFromContext(l.ctx))
	if err != nil {
		return nil, err
	}
	return &pb.ResetTrainingAccountResponse{Account: accountToProto(account)}, nil
}

func (l *TrainingLogic) ListTrainingRecords(in *pb.ListTrainingRecordsRequest) (*pb.ListTrainingRecordsResponse, error) {
	page := 1
	size := 20
	if in.Page != nil {
		page = int(in.Page.Page)
		size = int(in.Page.PageSize)
	}
	res, err := l.svcCtx.Service.ListRecords(l.ctx, appTraining.RecordsRequest{UserID: userIDFromContext(l.ctx), Page: page, PageSize: size, Symbol: in.Symbol, StartDate: in.StartDate, EndDate: in.EndDate, OnlyWin: in.OnlyWin, SourceStrategyID: in.SourceStrategyId, SourceVersionID: in.SourceVersionId})
	if err != nil {
		return nil, err
	}
	return &pb.ListTrainingRecordsResponse{Records: resultsToProto(res.Items), Page: pageResponse(res.Total, res.Page, res.Size)}, nil
}

func (l *TrainingLogic) GetTrainingHeatmap(in *pb.GetTrainingHeatmapRequest) (*pb.GetTrainingHeatmapResponse, error) {
	items, err := l.svcCtx.Service.Heatmap(l.ctx, userIDFromContext(l.ctx), int(in.Limit))
	if err != nil {
		return nil, err
	}
	out := make([]*pb.TrainingHeatmapItem, 0, len(items))
	for _, item := range items {
		out = append(out, &pb.TrainingHeatmapItem{UniqueKey: item.Symbol + ":" + item.StartTradeDate, Symbol: item.Symbol, SecurityName: item.SecurityName, StartTradeDate: item.StartTradeDate, ProfitAmount: item.ProfitAmount, ReturnRate: item.ReturnRate})
	}
	return &pb.GetTrainingHeatmapResponse{Items: out}, nil
}

var _ = commonv1.PageRequest{}

func (l *TrainingLogic) ChartPage(in *pb.ListSessionBarsRequest, groups string) ([]*pb.KLineBar, map[int]map[string]float64, error) {
	res, err := l.svcCtx.Service.ListSessionBars(l.ctx, userIDFromContext(l.ctx), in.SessionId, int(in.BeforeBarIndex), int(in.Limit))
	if err != nil {
		return nil, nil, err
	}
	data, err := marketdata.ChartValues(l.ctx, l.svcCtx.MarketDataDB, res.Session, res.Bars, groups)
	if err != nil {
		return nil, nil, err
	}
	return barsToProto(res.Bars, res.Session, !res.Session.BlindMode), data, nil
}
