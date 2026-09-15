package logic

import (
	"context"

	commonpb "github.com/agoXQ/QuantLab/api/common/v1"
	appStrategy "github.com/agoXQ/QuantLab/app/strategy/application/strategy"
	stratErr "github.com/agoXQ/QuantLab/app/strategy/domain/errors"
	"github.com/agoXQ/QuantLab/app/strategy/domain/valueobject"
	"github.com/agoXQ/QuantLab/app/strategy/internal/svc"
	"github.com/agoXQ/QuantLab/app/strategy/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type CountStrategiesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCountStrategiesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CountStrategiesLogic {
	return &CountStrategiesLogic{ctx: ctx, svcCtx: svcCtx, Logger: logx.WithContext(ctx)}
}

// CountStrategies returns a non-paginated total for a profile. Owners
// see all active strategies; other callers see only published/public
// strategies, matching the list endpoint's visibility rules.
func (l *CountStrategiesLogic) CountStrategies(in *pb.CountStrategiesRequest) (*pb.CountStrategiesResponse, error) {
	if in.GetAuthorId() <= 0 {
		return nil, stratErr.ErrInvalidStrategy
	}
	q := appStrategy.ListQuery{AuthorID: in.GetAuthorId()}
	if in.GetAuthorId() != userIDFromContext(l.ctx) {
		q.Status = lifecycleFromProto(commonpb.Status_PUBLISHED)
		q.Visibility = valueobject.VisibilityPublic
	}
	count, err := l.svcCtx.StrategySvc.Count(l.ctx, q)
	if err != nil {
		return nil, err
	}
	return &pb.CountStrategiesResponse{Count: count}, nil
}
