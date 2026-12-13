package logic

import (
	"context"

	"github.com/agoXQ/QuantLab/pkg/formulaprofile"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func profileContext(ctx context.Context, raw string) (context.Context, error) {
	selected, err := formulaprofile.With(ctx, raw)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	return selected, nil
}
