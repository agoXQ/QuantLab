// Package strategy adapts Strategy Service for resolving user-visible formula text.
package strategy

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	strategypb "github.com/agoXQ/QuantLab/app/strategy/pb"
)

type Resolver struct {
	client strategypb.StrategyServiceClient
}

func NewResolver(client strategypb.StrategyServiceClient) *Resolver {
	if client == nil {
		return nil
	}
	return &Resolver{client: client}
}

func (r *Resolver) ResolveFormula(ctx context.Context, userID int64, formulaID string) (string, error) {
	_ = userID
	if r == nil || r.client == nil {
		return "", fmt.Errorf("strategy resolver is not configured")
	}
	versionID, err := strconv.ParseInt(strings.TrimSpace(formulaID), 10, 64)
	if err != nil || versionID <= 0 {
		return "", fmt.Errorf("invalid formula_id, expected strategy version id: %s", formulaID)
	}
	res, err := r.client.GetVersion(ctx, &strategypb.GetVersionRequest{VersionId: versionID})
	if err != nil {
		return "", fmt.Errorf("get strategy version %d: %w", versionID, err)
	}
	if res == nil || res.Version == nil || strings.TrimSpace(res.Version.FormulaText) == "" {
		return "", fmt.Errorf("strategy version %d has no formula text", versionID)
	}
	return res.Version.FormulaText, nil
}
