package logic

import (
	"context"
	"errors"
	stratErr "github.com/agoXQ/QuantLab/app/strategy/domain/errors"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	appStrategy "github.com/agoXQ/QuantLab/app/strategy/application/strategy"
	"github.com/agoXQ/QuantLab/app/strategy/internal/svc"
	"github.com/agoXQ/QuantLab/app/strategy/pb"

	"github.com/agoXQ/QuantLab/pkg/formulaprofile"

	"github.com/zeromicro/go-zero/core/logx"
)

type CreateVersionLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCreateVersionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateVersionLogic {
	return &CreateVersionLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// CreateVersion appends a new version snapshot via the application
// service. The trim helper keeps gRPC and HTTP behaviour identical.
func (l *CreateVersionLogic) CreateVersion(in *pb.CreateVersionRequest) (*pb.CreateVersionResponse, error) {
	res, err := l.svcCtx.StrategySvc.CreateVersion(l.ctx, appStrategy.CreateVersionRequest{
		StrategyID:     in.StrategyId,
		CallerID:       userIDFromContext(l.ctx),
		FormulaProfile: in.FormulaProfile,
		FormulaText:    trimSpaces(in.FormulaText),
		BuyRule:        trimSpaces(in.BuyRule),
		SellRule:       trimSpaces(in.SellRule),
		RiskRule:       trimSpaces(in.RiskRule),
		PositionRule:   trimSpaces(in.PositionRule),
		RebalanceRule:  trimSpaces(in.RebalanceRule),
		RankingRule:    trimSpaces(in.RankingRule),
		TradingPlan:    in.TradingPlan.Clone(),
		ChangeLog:      trimSpaces(in.ChangeLog),
	})
	if err != nil {
		if errors.Is(err, stratErr.ErrInvalidVersion) {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		return nil, formulaprofile.RPCError(err)
	}
	return &pb.CreateVersionResponse{VersionId: res.Version.ID}, nil
}
