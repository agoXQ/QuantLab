package logic

import (
	"context"

	"github.com/agoXQ/QuantLab/pkg/formulaprofile"
)

func profileContext(ctx context.Context, raw string) (context.Context, error) {
	selected, err := formulaprofile.With(ctx, raw)
	if err != nil {
		return nil, formulaprofile.RPCError(err)
	}
	return selected, nil
}
