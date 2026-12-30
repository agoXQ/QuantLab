package formula

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/agoXQ/QuantLab/app/formula/domain/compiler"
	domainEval "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/domain/library"
)

// Basic built-ins use fixed default inputs. User-saved versions take
// precedence, including when the supplied name matches a built-in.
var builtinIndicators = map[string]string{
	"MACD": "DIF:MACD_DIF(C,12,26,9); DEA:MACD_DEA(C,12,26,9); MACD:MACD_HIST(C,12,26,9)",
	"KDJ":  "RSV:=(C-LLV(L,9))/(HHV(H,9)-LLV(L,9))*100; K:SMA(RSV,3,1); D:SMA(K,3,1); J:3*K-2*D",
	"BOLL": "MID:BOLL_MID(C,20,2); UP:BOLL_UP(C,20,2); DOWN:BOLL_DOWN(C,20,2)",
}

func (s *evaluatorService) indicatorResolver(owner int64, at time.Time, fixed string) domainEval.IndicatorResolver {
	return s.resolveVersions(owner, at, fixed, nil, nil)
}

// SnapshotIndicatorResolver records immutable expressions while the normal
// permission checks and revision frontier are still available.
func SnapshotIndicatorResolver(svc Service, source library.IndicatorSource, owner int64, at time.Time, fixed string, record map[string]string) domainEval.IndicatorResolver {
	s := &evaluatorService{service: svc, indicators: source}
	return s.resolveVersions(owner, at, fixed, record, nil)
}

func (s *evaluatorService) resolveVersions(owner int64, at time.Time, fixed string, record, frozen map[string]string) domainEval.IndicatorResolver {
	latest := at.IsZero()
	if latest {
		at = time.Now()
	}
	return func(ctx context.Context, name string) (*compiler.ExecutionPlan, error) {
		expression := builtinIndicators[strings.ToUpper(name)]
		if frozen != nil {
			expression = frozen[strings.ToUpper(name)]
			if expression == "" {
				return nil, fmt.Errorf("missing frozen indicator %s", name)
			}
		} else if s.indicators != nil {
			if source, ok := s.indicators.(library.IndicatorVersions); ok && latest && fixed == "" {
				var err error
				fixed, err = source.LatestIndicatorRevision(ctx)
				if err != nil {
					return nil, err
				}
			}
			if fixed != "" {
				revision, err := strconv.ParseInt(fixed, 10, 64)
				if err != nil || revision < 0 {
					return nil, fmt.Errorf("指标库快照编号无效")
				}
				ctx = library.WithIndicatorFrontier(ctx, revision)
			}
			saved, err := s.indicators.FindIndicator(ctx, owner, name, at)
			if err != nil {
				return nil, err
			}
			if saved != nil {
				expression = saved.Expression
			}
		}
		if expression == "" {
			return nil, nil
		}
		compiled, err := s.compile(ctx, expression)
		if err != nil {
			return nil, err
		}
		if compiled == nil || !compiled.Valid || compiled.Plan == nil {
			return nil, fmt.Errorf("指标 %s 无法编译", name)
		}
		if record != nil {
			record[strings.ToUpper(name)] = expression
		}
		return compiled.Plan, nil
	}
}

func NewEvaluatorServiceWithIndicators(svc Service, eval domainEval.Evaluator, source library.IndicatorSource) EvaluatorService {
	return &evaluatorService{service: svc, evaluator: eval, indicators: source}
}

// FixedIndicatorResolver shares execution's permission checks and built-in
// precedence with the migration inventory.
func FixedIndicatorResolver(svc Service, source library.IndicatorSource, owner int64, at time.Time, revision string) domainEval.IndicatorResolver {
	s := &evaluatorService{service: svc, indicators: source}
	return s.indicatorResolver(owner, at, revision)
}
