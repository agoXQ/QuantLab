// Package logic wires the Community gRPC handlers to the application service.
package logic

import (
	"context"
	"errors"
	"strconv"
	"strings"

	commonv1 "github.com/agoXQ/QuantLab/api/common/v1"
	appCommunity "github.com/agoXQ/QuantLab/app/community/application/community"
	domComment "github.com/agoXQ/QuantLab/app/community/domain/comment"
	domContent "github.com/agoXQ/QuantLab/app/community/domain/content"
	communityErr "github.com/agoXQ/QuantLab/app/community/domain/errors"
	"github.com/agoXQ/QuantLab/app/community/pb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func contentToProto(c *domContent.Content) *pb.Content {
	if c == nil {
		return nil
	}
	return &pb.Content{
		Id: c.ID, ExtraJson: c.ExtraJSON,
		ContentType:   c.ContentType,
		ObjectId:      c.ObjectID,
		AuthorId:      c.AuthorID,
		Title:         c.Title,
		Summary:       c.Summary,
		Visibility:    c.Visibility,
		Status:        c.Status,
		LikeCount:     c.LikeCount,
		FavoriteCount: c.FavoriteCount,
		CommentCount:  c.CommentCount,
		ViewCount:     c.ViewCount,
		CreatedAt:     c.CreatedAt.Unix(),
	}
}

func contentsToProto(in []*domContent.Content) []*pb.Content {
	out := make([]*pb.Content, 0, len(in))
	for _, item := range in {
		out = append(out, contentToProto(item))
	}
	return out
}

func commentToProto(c *domComment.Comment) *pb.Comment {
	if c == nil {
		return nil
	}
	return &pb.Comment{
		Id:        c.ID,
		ContentId: c.ContentID,
		UserId:    c.UserID,
		ParentId:  c.ParentID,
		Body:      c.Body,
		Status:    c.Status,
		CreatedAt: c.CreatedAt.Unix(),
	}
}

func commentsToProto(in []*domComment.Comment) []*pb.Comment {
	out := make([]*pb.Comment, 0, len(in))
	for _, item := range in {
		out = append(out, commentToProto(item))
	}
	return out
}

func feedItemsToProto(in []*appCommunity.FeedItem) []*pb.FeedItem {
	out := make([]*pb.FeedItem, 0, len(in))
	for _, item := range in {
		out = append(out, &pb.FeedItem{
			Content:   contentToProto(item.Content),
			Score:     item.Score,
			CreatedAt: item.CreatedAt,
		})
	}
	return out
}

func profileToProto(p *appCommunity.UserProfile) *pb.UserProfile {
	if p == nil {
		return nil
	}
	return &pb.UserProfile{
		UserId:         p.UserID,
		Nickname:       p.Nickname,
		AvatarUrl:      p.AvatarURL,
		Bio:            p.Bio,
		FollowerCount:  p.FollowerCount,
		FollowingCount: p.FollowingCount,
		ContentCount:   p.ContentCount,
	}
}

func pageRequest(cursor *commonv1.Cursor, limit int32) appCommunity.PageRequest {
	req := appCommunity.PageRequest{Limit: int(limit)}
	if cursor != nil {
		req.Cursor = cursor.NextCursor
	}
	return req
}

func cursorToProto(cursor appCommunity.PageCursor) *commonv1.Cursor {
	return &commonv1.Cursor{NextCursor: cursor.NextCursor, HasMore: cursor.HasMore}
}

func userIDFromContext(ctx context.Context) int64 {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return 0
	}
	values := md.Get("x-user-id")
	if len(values) == 0 {
		return 0
	}
	id, err := strconv.ParseInt(strings.TrimSpace(values[0]), 10, 64)
	if err != nil || id <= 0 {
		return 0
	}
	return id
}

func rpcError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, communityErr.ErrRemoved), errors.Is(err, communityErr.ErrClosed):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, communityErr.ErrInvalidUserID):
		return status.Error(codes.Unauthenticated, err.Error())
	case errors.Is(err, communityErr.ErrContentNotFound), errors.Is(err, communityErr.ErrCommentNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, communityErr.ErrForbidden):
		return status.Error(codes.PermissionDenied, err.Error())
	case errors.Is(err, communityErr.ErrInvalidContentID), errors.Is(err, communityErr.ErrInvalidCommentID), errors.Is(err, communityErr.ErrInvalidContent), errors.Is(err, communityErr.ErrInvalidComment):
		return status.Error(codes.InvalidArgument, err.Error())
	default:
		return status.Error(codes.Internal, err.Error())
	}
}

func Caller(ctx context.Context) int64 { return userIDFromContext(ctx) }
func BoardResponse(o *appCommunity.FeedResult, err error) (*pb.GetFeedResponse, error) {
	if err != nil {
		return nil, rpcError(err)
	}
	return &pb.GetFeedResponse{Items: feedItemsToProto(o.Items), Cursor: cursorToProto(o.Cursor)}, nil
}
func VisibleResponse(rows []*domContent.Content, err error) (*pb.ListUserContentsResponse, error) {
	return &pb.ListUserContentsResponse{Contents: contentsToProto(rows)}, rpcError(err)
}
func StateResponse(s domContent.State, err error) (*pb.ContentState, error) {
	return &pb.ContentState{ContentId: s.ID, Deleted: s.Deleted}, rpcError(err)
}
