package formula

import (
	"context"
	"fmt"
	"strconv"
	"sync"
	"time"

	domainEval "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/domain/library"
	infraEval "github.com/agoXQ/QuantLab/app/formula/infrastructure/evaluator"
	"github.com/agoXQ/QuantLab/pkg/formulaprofile"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
)

// EvaluatorService is the application-level use case that turns a DSL
// formula into a concrete selection / ranking / value map for a stock
// universe at a given cross-section date.
//
// It is a thin orchestrator: compile via the existing Service decorator
// chain, then dispatch the resulting plan into the AST evaluator. Keeping
// it next to Service rather than inside it avoids forcing the decorators
// (cache / log / event / metrics) to evolve every time a new use case
// surfaces.
type EvaluatorService interface {
	// Evaluate compiles the formula end-to-end and runs it on the universe.
	Evaluate(ctx context.Context, req EvaluateRequest) (*EvaluateResult, error)
}

// EvaluateRequest is the application-layer input for an evaluation.
type EvaluateRequest struct {
	Screen              bool
	OwnerID             int64
	IndicatorRevisionAt time.Time
	IndicatorRevision   string
	Formula             string
	FormulaProfile      string
	DailySnapshotID     string
	AccountSnapshotID   string
	Universe            []string
	AsOfDate            time.Time
	LookbackBars        int
	DataVersion         string
	RuntimeCache        map[string]any
	// DataPort is required at request scope because the same EvaluatorService
	// instance may serve live, replayed, or test traffic. Implementations that
	// always use the same port can wrap a default in a thin adapter.
	DataPort domainEval.DataPort
}

// EvaluateResult mirrors the domain Result shape with the formula hash so
// callers can correlate the response with cache entries and audit events.
type EvaluateResult struct {
	FormulaHash       string
	FormulaProfile    string
	DailySnapshotID   string
	AccountSnapshotID string
	Result            *domainEval.Result
}

type evaluatorService struct {
	service      Service
	evaluator    domainEval.Evaluator
	compileCache sync.Map
	indicators   library.IndicatorSource
}

// NewEvaluatorService composes an EvaluatorService from a compiled Service
// (typically the fully-decorated one returned by NewService + decorators)
// and the AST evaluator.
func NewEvaluatorService(svc Service, eval domainEval.Evaluator) EvaluatorService {
	return NewEvaluatorServiceWithIndicators(svc, eval, nil)
}

func (s *evaluatorService) Evaluate(ctx context.Context, req EvaluateRequest) (*EvaluateResult, error) {
	ctx = replaydata.WithRule(ctx, req.Formula)
	if req.Formula == "" {
		return nil, fmt.Errorf("evaluator_service: formula is required")
	}
	if req.DataPort == nil {
		return nil, fmt.Errorf("evaluator_service: data port is required")
	}
	if req.AsOfDate.IsZero() {
		req.AsOfDate = time.Now()
	}

	if req.FormulaProfile != "" {
		var err error
		ctx, err = formulaprofile.With(ctx, req.FormulaProfile)
		if err != nil {
			return nil, err
		}
	}
	compiled, err := s.compile(ctx, req.Formula)
	if err != nil {
		return nil, fmt.Errorf("evaluator_service: compile: %w", err)
	}
	if !compiled.Valid {
		return nil, fmt.Errorf("evaluator_service: invalid formula [%d]: %s", compiled.ErrorCode, compiled.ErrorMsg)
	}
	if compiled.Plan == nil {
		return nil, fmt.Errorf("evaluator_service: compiled plan is nil")
	}
	if inferred, ok := inferLookbackBars(compiled.Plan.Root, formulaprofile.FromContext(ctx) == formulaprofile.TDXDailyV1); replaydata.Get(ctx) == nil && ok && inferred > 0 {
		if req.LookbackBars <= 0 || inferred < req.LookbackBars {
			req.LookbackBars = inferred
		}
	}

	if req.DailySnapshotID != "" {
		if formulaprofile.FromContext(ctx) != formulaprofile.TDXDailyV1 {
			return nil, fmt.Errorf("daily snapshots require the TDX daily profile")
		}
		n, err := strconv.ParseInt(req.DailySnapshotID, 10, 64)
		if err != nil || n < 0 {
			return nil, fmt.Errorf("invalid daily snapshot ID")
		}
		ctx = domainEval.WithDailySnapshot(ctx, strconv.FormatInt(n, 10))
	}
	scope := &domainEval.AccountScope{Owner: req.OwnerID}
	if req.AccountSnapshotID != "" {
		n, err := strconv.ParseInt(req.AccountSnapshotID, 10, 64)
		if err != nil || n < 0 || formulaprofile.FromContext(ctx) != formulaprofile.TDXDailyV1 {
			return nil, fmt.Errorf("invalid account snapshot ID")
		}
		scope.Revision = &n
	}
	if formulaprofile.FromContext(ctx) == formulaprofile.TDXDailyV1 {
		ctx = domainEval.WithAccountScope(ctx, scope)
		resolver := s.indicatorResolver(req.OwnerID, req.IndicatorRevisionAt, req.IndicatorRevision)
		if snap := replaydata.Get(ctx); snap != nil && snap.Indicators != nil {
			resolver = s.resolveVersions(req.OwnerID, req.IndicatorRevisionAt, req.IndicatorRevision, nil, snap.Indicators)
		}
		ctx = domainEval.WithIndicatorResolver(ctx, resolver)
	}
	evalCtx := infraEval.WithDataPort(ctx, req.DataPort)
	result, err := s.evaluator.Evaluate(evalCtx, compiled.Plan, domainEval.Request{
		Screen:       req.Screen,
		Universe:     req.Universe,
		AsOfDate:     req.AsOfDate,
		LookbackBars: req.LookbackBars,
		DataVersion:  req.DataVersion,
		RuntimeCache: req.RuntimeCache,
	})
	if err != nil {
		return nil, err
	}

	snapshot := domainEval.DailySnapshot(ctx)
	if result != nil {
		snapshot = result.DailySnapshotID
	}
	var accountSnapshot string
	if scope.Revision != nil {
		accountSnapshot = strconv.FormatInt(*scope.Revision, 10)
	}
	return &EvaluateResult{
		AccountSnapshotID: accountSnapshot,
		FormulaHash:       s.service.FormulaHash(req.Formula),
		FormulaProfile:    string(formulaprofile.FromContext(ctx)),
		Result:            result,
		DailySnapshotID:   snapshot,
	}, nil
}

func (s *evaluatorService) compile(ctx context.Context, formula string) (*CompileResult, error) {
	hash := s.service.FormulaHash(formula)
	if cached, ok := s.compileCache.Load(hash); ok {
		return cached.(*CompileResult), nil
	}
	compiled, err := s.service.Compile(ctx, formula)
	if err != nil {
		return nil, err
	}
	if compiled != nil && compiled.Valid && compiled.Plan != nil {
		s.compileCache.Store(hash, compiled)
	}
	return compiled, nil
}
