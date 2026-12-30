package logic

import (
	"context"
	common "github.com/agoXQ/QuantLab/api/common/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"strconv"

	appStrategy "github.com/agoXQ/QuantLab/app/strategy/application/strategy"
	"github.com/agoXQ/QuantLab/app/strategy/domain/valueobject"
	"github.com/agoXQ/QuantLab/app/strategy/internal/svc"
	"github.com/agoXQ/QuantLab/app/strategy/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListStrategiesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListStrategiesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListStrategiesLogic {
	return &ListStrategiesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListStrategies uses an offset cursor over a stable order.
func (l *ListStrategiesLogic) ListStrategies(in *pb.ListStrategiesRequest) (*pb.ListStrategiesResponse, error) {
	if len(in.ResolveVersionIds) > 0 {
		v, err := l.labels(in.ResolveVersionIds)
		return &pb.ListStrategiesResponse{Labels: v}, err
	}
	offset := 0
	if raw := in.GetCursor().GetNextCursor(); raw != "" {
		var err error
		offset, err = strconv.Atoi(raw)
		if err != nil || offset < 0 {
			return nil, status.Error(codes.InvalidArgument, "无效游标")
		}
	}
	if in.ForwardOnly && (in.AuthorId <= 0 || in.AuthorId != userIDFromContext(l.ctx)) {
		return nil, ownerMissing
	}
	q := appStrategy.ListQuery{ForwardOnly: in.ForwardOnly, Offset: offset, ExcludeArchived: in.ExcludeArchived,
		AuthorID: in.AuthorId,
		Status:   lifecycleFromProto(in.Status),
		Limit:    int(in.Limit),
	}
	if in.PublicOnly || q.AuthorID == 0 || q.AuthorID != userIDFromContext(l.ctx) {
		q.Status = valueobject.LifecycleStatusPublished
		q.Visibility = valueobject.VisibilityPublic
	}
	if ownerView(l.ctx) {
		if q.AuthorID <= 0 || q.AuthorID != userIDFromContext(l.ctx) {
			return nil, ownerMissing
		}
		before, err := strconv.ParseInt(requestField(l.ctx, "x-ql-before-id"), 10, 64)
		if err != nil || before < 0 {
			return nil, status.Error(codes.InvalidArgument, "invalid page")
		}
		q.Sort = "id_desc"
		q.BeforeID = before
		q.Keyword = requestField(l.ctx, "x-ql-query-bin")
		if err = grpc.SetHeader(l.ctx, metadata.Pairs("x-ql-owner-view", "1")); err != nil {
			return nil, err
		}
	}
	items, err := l.svcCtx.StrategySvc.List(l.ctx, q)
	if err != nil {
		return nil, err
	}
	var cursor *common.Cursor
	if q.Limit > 0 && len(items) == q.Limit {
		cursor = &common.Cursor{HasMore: true, NextCursor: strconv.Itoa(offset + len(items))}
	}
	return &pb.ListStrategiesResponse{ForwardFiltered: in.ForwardOnly, SupportedPlanVersion: 2, Cursor: cursor,
		Strategies: listProtoFromDomain(items),
	}, nil
}
