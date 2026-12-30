package logic

import (
	"context"
	"fmt"
	bterr "github.com/agoXQ/QuantLab/app/backtest/domain/errors"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"strconv"

	"github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	"github.com/agoXQ/QuantLab/app/backtest/internal/svc"
	"github.com/agoXQ/QuantLab/app/backtest/pb"

	"github.com/agoXQ/QuantLab/pkg/formulaprofile"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/metadata"
)

type CreateBacktestLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCreateBacktestLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateBacktestLogic {
	return &CreateBacktestLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// CreateBacktest resolves the strategy version's formula via the
// Strategy service, persists a job with A-share defaults, then enqueues
// it on the async queue so the gRPC call returns immediately. The
// frontend polls GetBacktest for status transitions. The gRPC proto
// carries only strategy_id / version_id / dates, so the formula,
// universe, and caller identity are materialised here.
func (l *CreateBacktestLogic) CreateBacktest(in *pb.CreateBacktestRequest) (*pb.CreateBacktestResponse, error) {
	if _, err := formulaprofile.Parse(in.GetFormulaProfile()); err != nil {
		return nil, formulaprofile.RPCError(err)
	}
	if in.StrategyId <= 0 {
		return nil, fmt.Errorf("strategy_id is required")
	}
	if in.VersionId <= 0 {
		return nil, fmt.Errorf("version_id is required")
	}

	start, err := valueobject.ParseDate(in.StartDate)
	if err != nil {
		return nil, fmt.Errorf("invalid start_date: %w", err)
	}
	end, err := valueobject.ParseDate(in.EndDate)
	if err != nil {
		return nil, fmt.Errorf("invalid end_date: %w", err)
	}

	// Resolve the formula from the strategy version.
	cfg := backtestjob.DefaultConfig()
	var snapFormula, formulaProfile, buyRule, sellRule, riskRule, positionRule, rebalanceRule, rankingRule string
	if l.svcCtx.StrategyResolver != nil {
		snap, err := l.svcCtx.StrategyResolver.Resolve(l.ctx, in.StrategyId, in.VersionId)
		if err != nil {
			l.Errorf("resolve strategy %d version %d: %v", in.StrategyId, in.VersionId, err)
			return nil, fmt.Errorf("resolve strategy version: %w", err)
		}
		snapFormula = snap.FormulaText
		formulaProfile = snap.FormulaProfile
		buyRule = snap.BuyRule
		sellRule = snap.SellRule
		riskRule = snap.RiskRule
		positionRule = snap.PositionRule
		rebalanceRule = snap.RebalanceRule
		rankingRule = snap.RankingRule
		if snap.TradingPlan != nil {
			if snap.StrategyID != in.StrategyId || snap.VersionID != in.VersionId || snap.TradingPlan.Version != 2 {
				return nil, status.Error(codes.InvalidArgument, "invalid strategy plan")
			}
			if snap.AuthorID <= 0 || snap.AuthorID != userIDFromContext(l.ctx) {
				return nil, status.Error(codes.PermissionDenied, "plan owner required")
			}
			if in.DecisionPolicy != nil || in.RebalancePeriod != "" || in.ExecutionMode != "" {
				return nil, status.Error(codes.InvalidArgument, "conflicting plan overrides")
			}
			cfg.TradingPlan = snap.TradingPlan.Clone()
		}
	}
	if snapFormula == "" {
		return nil, fmt.Errorf("strategy version %d has no formula", in.VersionId)
	}

	// MVP defaults: A-share listed-stock universe, 1M initial capital,
	// and platform A-share trading config. The application service loads
	// the default universe through the Market Data security source when
	// Universe is omitted.
	benchmark := "000300"
	initialCapital := 1_000_000.0

	if cfg.TradingPlan.GetVersion() != in.RequirePlanVersion || in.RequirePlanVersion != 0 && in.RequirePlanVersion != 2 || in.DecisionPolicy != nil && in.DecisionPolicy.Version != 1 {
		return nil, status.Error(codes.InvalidArgument, "plan version mismatch")
	}
	cfg.DecisionPolicy = readDecision(in.DecisionPolicy)
	cfg.Normalize()
	if cfg.TradingPlan == nil && !cfg.DecisionPolicy.Valid() {
		return nil, status.Error(codes.InvalidArgument, "invalid decision_policy")
	}
	mode, err := valueobject.ParseExecutionMode(in.ExecutionMode)
	if err != nil {
		return nil, err
	}
	cfg.ExecutionMode = mode
	if in.RebalancePeriod != "" {
		freq, err := valueobject.ParseRebalanceFrequency(in.RebalancePeriod)
		if err != nil {
			return nil, err
		}
		cfg.RebalanceFrequency = freq
	}
	cfg.BuyRule = buyRule
	cfg.SellRule = sellRule
	cfg.RiskRule = riskRule
	cfg.PositionRule = positionRule
	cfg.RebalanceRule = rebalanceRule
	cfg.RankingRule = rankingRule

	created, err := l.svcCtx.BacktestSvc.Create(l.ctx, backtest.CreateBacktestRequest{
		UserID:         userIDFromContext(l.ctx),
		StrategyID:     in.StrategyId,
		VersionID:      in.VersionId,
		Formula:        snapFormula,
		FormulaProfile: formulaProfile,
		Benchmark:      benchmark,
		InitialCapital: initialCapital,
		Range:          valueobject.DateRange{Start: start, End: end},
		Config:         cfg,
	})
	if err != nil {
		if e, ok := err.(*bterr.BacktestError); ok && e.Code == bterr.ErrInvalidFormula.Code {
			return nil, status.Error(codes.FailedPrecondition, e.Message)
		}
		return nil, formulaprofile.RPCError(err)
	}

	jobID := created.Job.ID

	// Enqueue on the async queue so the gRPC call returns immediately.
	// The worker pool drains the queue and runs the job with a timeout;
	// the frontend polls GetBacktest for status. When the queue is
	// unavailable the job stays in CREATED and the caller is told so it
	// can retry or trigger an inline run via POST :id/run.
	if _, err := l.svcCtx.BacktestSvc.Submit(l.ctx, jobID); err != nil {
		l.Errorf("submit job %d to queue: %v; job left in CREATED", jobID, err)
	}

	return &pb.CreateBacktestResponse{JobId: jobID}, nil
}

func userIDFromContext(ctx context.Context) int64 {
	if ctx == nil {
		return 0
	}
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return 0
	}
	values := md.Get("x-user-id")
	if len(values) == 0 {
		return 0
	}
	id, err := strconv.ParseInt(values[0], 10, 64)
	if err != nil {
		return 0
	}
	return id
}
