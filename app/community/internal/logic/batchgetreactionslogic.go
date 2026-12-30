package logic

import (
	"context"

	"github.com/agoXQ/QuantLab/app/community/internal/svc"
	"github.com/agoXQ/QuantLab/app/community/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type BatchGetReactionsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewBatchGetReactionsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *BatchGetReactionsLogic {
	return &BatchGetReactionsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *BatchGetReactionsLogic) BatchGetReactions(in *pb.BatchGetReactionsRequest) (*pb.BatchGetReactionsResponse, error) {
	states, err := l.svcCtx.CommunitySvc.BatchGetReactions(l.ctx, userIDFromContext(l.ctx), in.GetContentIds())
	if err != nil {
		return nil, rpcError(err)
	}
	out := &pb.BatchGetReactionsResponse{Items: make([]*pb.ReactionState, len(states))}
	for i, state := range states {
		out.Items[i] = &pb.ReactionState{
			ContentId: state.ContentID, Available: state.Available,
			Liked: state.Liked, Favorited: state.Favorited,
			LikeCount: state.LikeCount, FavoriteCount: state.FavoriteCount,
		}
	}
	return out, nil
}
