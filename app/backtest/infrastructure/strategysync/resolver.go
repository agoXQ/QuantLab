package strategysync

import (
	"context"
	"fmt"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"strings"

	"github.com/zeromicro/go-zero/zrpc"

	domsync "github.com/agoXQ/QuantLab/app/backtest/domain/strategysync"
	stratpb "github.com/agoXQ/QuantLab/app/strategy/pb"
)

// GRPCResolver loads StrategySnapshot via the Strategy Service gRPC API.
// It is the production implementation Backtest wires when the platform
// stack is up.
type GRPCResolver struct {
	client stratpb.StrategyServiceClient
}

// NewGRPCResolver dials the Strategy service and returns a Resolver. The
// caller owns the lifecycle of the underlying connection through cli;
// passing a zrpc.Client keeps Backtest aligned with how the rest of
// the platform talks to its siblings.
func NewGRPCResolver(cli zrpc.Client) *GRPCResolver {
	return &GRPCResolver{client: stratpb.NewStrategyServiceClient(cli.Conn())}
}

func (r *GRPCResolver) ForwardAuthorize(ctx context.Context, sid, owner int64) (bool, error) {
	id, _, err := r.ForwardOwner(ctx, sid)
	if status.Code(err) == codes.NotFound || status.Code(err) == codes.PermissionDenied {
		return false, nil
	}
	return id == owner, err
}

func (r *GRPCResolver) ForwardAvailable(ctx context.Context, id int64) (bool, error) {
	res, err := r.client.GetReferenceState(ctx, &stratpb.GetReferenceStateRequest{StrategyId: id})
	return res.GetAvailable(), err
}

// Resolve fetches the strategy + version pair and projects them into the
// minimal snapshot Backtest needs to run a baseline.
func (r *GRPCResolver) Resolve(ctx context.Context, strategyID, versionID int64) (*domsync.StrategySnapshot, error) {
	if r == nil || r.client == nil {
		return nil, fmt.Errorf("strategysync: gRPC resolver not initialised")
	}
	if strategyID == 0 || versionID == 0 {
		return nil, fmt.Errorf("strategysync: resolve requires strategy/version ids: %d/%d", strategyID, versionID)
	}
	verResp, err := r.client.GetVersion(ctx, &stratpb.GetVersionRequest{VersionId: versionID})
	if status.Code(err) == codes.NotFound {
		return nil, domsync.ErrVersionMismatch
	}
	if err != nil {
		return nil, fmt.Errorf("strategysync: get version %d: %w", versionID, err)
	}
	if verResp == nil || verResp.Version == nil {
		return nil, fmt.Errorf("strategysync: version %d not found", versionID)
	}
	v := verResp.Version
	if v.StrategyId != strategyID || v.Id != versionID {
		return nil, domsync.ErrVersionMismatch
	}
	formula := strings.TrimSpace(v.FormulaText)
	if formula == "" {
		return nil, domsync.ErrVersionMismatch
	}

	stResp, err := r.client.GetStrategy(ctx, &stratpb.GetStrategyRequest{StrategyId: strategyID})
	if err != nil {
		if v.TradingPlan != nil {
			return nil, fmt.Errorf("load plan owner: %w", err)
		}
		// A missing strategy is not fatal: we still know the version
		// body. We log and fall through with a synthetic snapshot.
		return &domsync.StrategySnapshot{
			StrategyID:     strategyID,
			VersionID:      versionID,
			VersionNo:      v.VersionNo,
			FormulaProfile: v.FormulaProfile,
			FormulaText:    formula,
			BuyRule:        strings.TrimSpace(v.BuyRule),
			SellRule:       strings.TrimSpace(v.SellRule),
			RiskRule:       strings.TrimSpace(v.RiskRule),
			PositionRule:   strings.TrimSpace(v.PositionRule),
			RebalanceRule:  strings.TrimSpace(v.RebalanceRule),
			RankingRule:    strings.TrimSpace(v.RankingRule),
			TradingPlan:    v.TradingPlan.Clone(),
		}, nil
	}
	st := stResp.Strategy
	snap := &domsync.StrategySnapshot{
		StrategyID:     strategyID,
		VersionID:      versionID,
		VersionNo:      v.VersionNo,
		FormulaProfile: v.FormulaProfile,
		FormulaText:    formula,
		BuyRule:        strings.TrimSpace(v.BuyRule),
		SellRule:       strings.TrimSpace(v.SellRule),
		RiskRule:       strings.TrimSpace(v.RiskRule),
		PositionRule:   strings.TrimSpace(v.PositionRule),
		RebalanceRule:  strings.TrimSpace(v.RebalanceRule),
		RankingRule:    strings.TrimSpace(v.RankingRule),
		TradingPlan:    v.TradingPlan.Clone(),
	}
	if st != nil {
		snap.AuthorID = st.AuthorId
		snap.Title = st.Title
	}
	return snap, nil
}

// ForwardOwner revalidates mutable strategy metadata on a version cache hit.
func (r *GRPCResolver) ForwardOwner(ctx context.Context, sid int64) (int64, string, error) {
	res, e := r.client.GetStrategy(ctx, &stratpb.GetStrategyRequest{StrategyId: sid})
	if e != nil {
		return 0, "", e
	}
	st := res.GetStrategy()
	if st == nil || st.Id != sid {
		return 0, "", fmt.Errorf("strategy unavailable")
	}
	return st.AuthorId, st.Title, nil
}
