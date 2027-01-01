package server

import (
	"context"

	app "github.com/agoXQ/QuantLab/app/community/application/community"
	"github.com/agoXQ/QuantLab/app/community/internal/logic"
	"github.com/agoXQ/QuantLab/app/community/pb"
)

func (s *CommunityServiceServer) ListBoardFeed(ctx context.Context, r *pb.BoardRequest) (*pb.GetFeedResponse, error) {
	out, err := s.svcCtx.CommunitySvc.ListBoardFeed(ctx, app.BoardRequest{Board: r.Board, Scope: r.Scope, Viewer: logic.Caller(ctx), Cursor: r.Cursor, Limit: int(r.Limit)})
	return logic.BoardResponse(out, err)
}

func (s *CommunityServiceServer) BatchGetVisibleContents(ctx context.Context, r *pb.BatchContentsRequest) (*pb.ListUserContentsResponse, error) {
	return logic.VisibleResponse(s.svcCtx.CommunitySvc.Visible(ctx, r.Ids))
}

func (s *CommunityServiceServer) DeleteContent(ctx context.Context, r *pb.GetContentRequest) (*pb.DeleteCommentResponse, error) {
	_, err := logic.StateResponse(s.svcCtx.CommunitySvc.ContentState(ctx, logic.Caller(ctx), r.ContentId, 0, true))
	return &pb.DeleteCommentResponse{}, err
}

func (s *CommunityServiceServer) DeletionState(ctx context.Context, r *pb.GetContentRequest) (*pb.ContentState, error) {
	return logic.StateResponse(s.svcCtx.CommunitySvc.ContentState(ctx, logic.Caller(ctx), r.ContentId, 0, false))
}

func (s *CommunityServiceServer) StockShareState(ctx context.Context, r *pb.StockShareRequest) (*pb.ContentState, error) {
	return logic.StateResponse(s.svcCtx.CommunitySvc.ContentState(ctx, logic.Caller(ctx), 0, r.ObjectId, false))
}
