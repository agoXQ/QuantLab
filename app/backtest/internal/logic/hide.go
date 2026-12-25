package logic

import (
	"context"

	"github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	bterr "github.com/agoXQ/QuantLab/app/backtest/domain/errors"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func Hide(ctx context.Context, service backtest.Service, id int64) error {
	uid := userIDFromContext(ctx)
	if uid <= 0 {
		return status.Error(codes.Unauthenticated, "请先登录")
	}
	switch err := service.Hide(ctx, id, uid); err {
	case nil:
		return nil
	case bterr.ErrJobNotFound:
		return status.Error(codes.NotFound, "回测不存在")
	case bterr.ErrJobOwner:
		return status.Error(codes.PermissionDenied, bterr.ErrJobOwner.Message)
	case bterr.ErrInvalidJob:
		return status.Error(codes.InvalidArgument, "无效回测编号")
	case bterr.ErrJobNotHideable:
		return status.Error(codes.AlreadyExists, bterr.ErrJobNotHideable.Message)
	default:
		return status.Error(codes.Internal, "删除记录失败")
	}
}
