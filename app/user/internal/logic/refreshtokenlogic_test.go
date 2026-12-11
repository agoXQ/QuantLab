package logic

import (
	"context"
	"errors"
	"testing"

	appUser "github.com/agoXQ/QuantLab/app/user/application/user"
	userErr "github.com/agoXQ/QuantLab/app/user/domain/errors"
	"github.com/agoXQ/QuantLab/app/user/internal/svc"
	"github.com/agoXQ/QuantLab/app/user/pb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestRefreshTokenMapsAuthenticationErrors(t *testing.T) {
	backendError := errors.New("user repository unavailable")
	for _, tc := range []struct {
		name string
		err  error
		code codes.Code
	}{
		{name: "invalid token", err: userErr.ErrTokenInvalid, code: codes.Unauthenticated},
		{name: "expired token", err: userErr.ErrTokenExpired, code: codes.Unauthenticated},
		{name: "suspended account", err: userErr.ErrAccountSuspended, code: codes.PermissionDenied},
		{name: "backend failure", err: backendError, code: codes.Unknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := &svc.ServiceContext{UserSvc: failingRefreshService{err: tc.err}}
			logic := NewRefreshTokenLogic(context.Background(), ctx)
			_, err := logic.RefreshToken(&pb.RefreshTokenRequest{RefreshToken: "test"})
			if status.Code(err) != tc.code {
				t.Fatalf("RefreshToken returned %v, want gRPC status %s", err, tc.code)
			}
			if tc.err == backendError && !errors.Is(err, backendError) {
				t.Fatalf("RefreshToken changed the backend error: %v", err)
			}
		})
	}
}

type failingRefreshService struct {
	appUser.Service
	err error
}

func (s failingRefreshService) RefreshToken(context.Context, appUser.RefreshTokenRequest) (*appUser.LoginResult, error) {
	return nil, s.err
}
