package logic

import (
	"context"
	"errors"

	appUser "github.com/agoXQ/QuantLab/app/user/application/user"
	userErr "github.com/agoXQ/QuantLab/app/user/domain/errors"
	"github.com/agoXQ/QuantLab/app/user/internal/svc"
	"github.com/agoXQ/QuantLab/app/user/pb"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type RefreshTokenLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewRefreshTokenLogic(ctx context.Context, svcCtx *svc.ServiceContext) *RefreshTokenLogic {
	return &RefreshTokenLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// RefreshToken validates the supplied refresh token and reissues a
// fresh access + refresh pair. The caller id is encoded in the token,
// so no metadata is needed.
func (l *RefreshTokenLogic) RefreshToken(in *pb.RefreshTokenRequest) (*pb.RefreshTokenResponse, error) {
	res, err := l.svcCtx.UserSvc.RefreshToken(l.ctx, appUser.RefreshTokenRequest{
		RefreshToken: in.RefreshToken,
	})
	if err != nil {
		var domainErr *userErr.UserError
		if errors.As(err, &domainErr) {
			switch domainErr {
			case userErr.ErrTokenInvalid, userErr.ErrTokenExpired:
				return nil, status.Error(codes.Unauthenticated, domainErr.Message)
			case userErr.ErrAccountSuspended, userErr.ErrAccountBanned, userErr.ErrAccountDeleted:
				return nil, status.Error(codes.PermissionDenied, domainErr.Message)
			}
		}
		return nil, err
	}
	return &pb.RefreshTokenResponse{
		UserId:       res.User.ID,
		AccessToken:  res.AccessToken,
		RefreshToken: res.RefreshToken,
		ExpiresIn:    res.ExpiresIn,
	}, nil
}
