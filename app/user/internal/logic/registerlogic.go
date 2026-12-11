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

type RegisterLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewRegisterLogic(ctx context.Context, svcCtx *svc.ServiceContext) *RegisterLogic {
	return &RegisterLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// Register delegates to the application service so HTTP and gRPC share
// the same business rules.
func (l *RegisterLogic) Register(in *pb.RegisterRequest) (*pb.RegisterResponse, error) {
	res, err := l.svcCtx.UserSvc.Register(l.ctx, appUser.RegisterRequest{
		Username: in.Username,
		Email:    in.Email,
		Password: in.Password,
	})
	if err != nil {
		return nil, authenticationError(err)
	}
	return &pb.RegisterResponse{UserId: res.User.ID}, nil
}

func authenticationError(err error) error {
	var domainErr *userErr.UserError
	if !errors.As(err, &domainErr) {
		return err
	}
	switch domainErr {
	case userErr.ErrUsernameInvalid, userErr.ErrEmailRequired, userErr.ErrEmailInvalid, userErr.ErrPasswordTooWeak:
		return status.Error(codes.InvalidArgument, domainErr.Message)
	case userErr.ErrEmailTaken, userErr.ErrUsernameTaken:
		return status.Error(codes.AlreadyExists, domainErr.Message)
	case userErr.ErrInvalidCredentials:
		return status.Error(codes.Unauthenticated, domainErr.Message)
	case userErr.ErrAccountSuspended, userErr.ErrAccountBanned, userErr.ErrAccountDeleted:
		return status.Error(codes.PermissionDenied, domainErr.Message)
	default:
		return err
	}
}
