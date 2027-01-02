package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"slices"

	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	store "github.com/agoXQ/QuantLab/app/backtest/infrastructure/frozen"
	"github.com/agoXQ/QuantLab/app/backtest/internal/svc"
	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/app/formula/research"
	market "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
	mp "github.com/agoXQ/QuantLab/app/market/pb"
	"google.golang.org/protobuf/proto"
)

type previewPlan struct {
	item          *pb.PreflightItem
	job           *job.BacktestJob
	version, mode string
	historical    bool
	config        job.Config
	sources       map[string]string
	report        research.Report
	summary       map[string]any
	input         *store.Prepared
	result        *pb.PreflightResult
	err           error
}
type previews interface {
	run(uint32, pb.PreflightPhase, func(context.Context) error) error
	finish(uint32, *pb.PreflightResult, error) error
}

// Legacy unary requests use the same source and validation pipeline, but
// preserve their caller's deadline and immediate delivery semantics.
type singlePreview struct {
	ctx    context.Context
	result *pb.PreflightResult
	err    error
}

func (x *singlePreview) run(_ uint32, _ pb.PreflightPhase, f func(context.Context) error) error {
	return f(x.ctx)
}
func (x *singlePreview) finish(_ uint32, r *pb.PreflightResult, err error) error {
	x.result, x.err = r, err
	return nil
}

func (s *BacktestServiceServer) prepareBatch(ctx context.Context, owner int64, items []*pb.PreflightItem, out *previewStream) error {
	out.ctx = context.WithValue(ctx, previewDeliveryKey{}, true)
	return s.prepareItems(ctx, owner, items, out)
}

func (p *previewPlan) sameMarket(b *previewPlan) bool {
	j, k := p.job, b.job
	return j.UserID == k.UserID && p.mode == b.mode && p.historical == b.historical &&
		p.item.Preview.ClientId == b.item.Preview.ClientId && p.item.Preview.GrantId == b.item.Preview.GrantId &&
		j.Range == k.Range && j.DataVersion == k.DataVersion && j.DailySnapshotID == k.DailySnapshotID &&
		j.AccountSnapshotID == k.AccountSnapshotID && j.IndicatorRevision == k.IndicatorRevision && slices.Equal(j.Universe, k.Universe)
}
func (s *BacktestServiceServer) prepareItems(ctx context.Context, owner int64, items []*pb.PreflightItem, out previews) error {
	var groups [][]*previewPlan
	for _, item := range items {
		p := &previewPlan{item: item}
		p.err = out.run(item.Slot, pb.PreflightPhase_RESOLVING, func(c context.Context) error {
			var e error
			p.result, e = s.resolvePreview(c, owner, p)
			return e
		})
		if p.result != nil || p.err != nil {
			if err := out.finish(item.Slot, p.result, p.err); err != nil {
				return err
			}
			continue
		}
		i := slices.IndexFunc(groups, func(group []*previewPlan) bool { return p.sameMarket(group[0]) })
		if i < 0 {
			groups = append(groups, []*previewPlan{p})
		} else {
			groups[i] = append(groups[i], p)
		}
	}
	for _, group := range groups {
		if err := s.prepareGroup(ctx, group, out); err != nil {
			return err
		}
	}
	return nil
}

// One per sameMarket group and read transaction. Every item starts with
// the same candidates, historical policy and mode. Never reuse across views.
type sharedSelection struct {
	proof *job.BacktestExclusion
	pool  []string
	err   error
}

type sharedInput struct {
	shareable  bool
	request    *mp.CoverageRequest
	lookback   int
	adjustment string
	prepared   *store.Prepared
	prepareErr error
	built      bool
	buildErr   error
}

func (s *BacktestServiceServer) prepareGroup(ctx context.Context, group []*previewPlan, out previews) error {
	sc := s.svcCtx
	var inputs []*sharedInput
	var selection sharedSelection
	defer func() {
		for _, in := range inputs {
			if in.prepared != nil {
				in.prepared.Close()
			}
		}
	}()
	view, sourceErr := sc.MarketDataDB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if sourceErr == nil {
		defer view.Rollback()
		for _, p := range group {
			if _, sourceErr = view.ExecContext(ctx, "SAVEPOINT preview_item"); sourceErr != nil {
				break
			}
			p.err = out.run(p.item.Slot, pb.PreflightPhase_PREPARING, func(c context.Context) error {
				return p.prepareSource(c, sc, view, &inputs, &selection)
			})
			if p.err != nil {
				if _, sourceErr = view.ExecContext(ctx, "ROLLBACK TO SAVEPOINT preview_item"); sourceErr != nil {
					break
				}
			}
			if _, sourceErr = view.ExecContext(ctx, "RELEASE SAVEPOINT preview_item"); sourceErr != nil {
				break
			}
		}
		if sourceErr == nil {
			sourceErr = view.Commit()
		}
	}
	// A failed read transaction cannot publish any of its inputs. A failed
	// target transaction, in contrast, has no effect on its siblings.
	for _, p := range group {
		if p.err == nil && p.result == nil {
			if sourceErr != nil {
				p.err = unavailable
			} else {
				p.err = out.run(p.item.Slot, pb.PreflightPhase_PUBLISHING, func(c context.Context) error {
					var e error
					p.result, e = p.publish(c, sc.DB)
					return e
				})
			}
		}
		if err := out.finish(p.item.Slot, p.result, p.err); err != nil {
			return err
		}
	}
	return nil
}

func (p *previewPlan) prepareSource(ctx context.Context, sc *svc.ServiceContext, view *sql.Tx, inputs *[]*sharedInput, selection *sharedSelection) error {
	j, q := p.job, p.item.Preview
	var err error
	if p.historical {
		ctx, j.Universe, err = market.HistoricalPool(ctx, j.Universe, q.Start, q.End)
		if err != nil {
			return unavailable
		}
	}
	if selection.err != nil {
		return selection.err
	}
	if selection.proof == nil {
		selection.err = sharedSourceError(ctx, svc.SelectCandidates(ctx, view, j))
		if selection.err != nil {
			return selection.err
		}
		selection.proof, selection.pool = j.Config.BacktestExclusion, j.Universe
	} else {
		j.Config.BacktestExclusion = selection.proof
		j.Universe = slices.Clone(selection.pool)
	}
	if len(j.Universe) == 0 {
		summary := map[string]any{"data_status": "restricted", "backtest_ready": false, "universe_count": 0}
		discloseExclusions(summary, j, q.Universe)
		raw, e := json.Marshal(summary)
		if e != nil {
			return unavailable
		}
		p.result = &pb.PreflightResult{Reason: svc.AllExcluded, SummaryJson: string(raw)}
		return nil
	}
	var reason string
	p.report, reason, err = svc.PrepareSnapshot(ctx, view, j, sc.Config.MarketData.Adjustment, sc.IndicatorSource)
	if err != nil {
		return unavailable
	}
	if reason == "" && svc.VerifyAccount(ctx, view, j, true) != nil {
		p.result = &pb.PreflightResult{Reason: "PREVIEW_CHANGED"}
		return nil
	}
	if reason != "" {
		summary := map[string]any{}
		discloseExclusions(summary, j, q.Universe)
		if reason == "ACCOUNT_UNAVAILABLE" {
			summary["account_warning"] = "请在本人账户中保存配置并确认授权。MY. 引用还需对应日期的历史记录。"
		}
		p.report.AddTo(summary)
		summary["data_status"] = "restricted"
		summary["backtest_ready"] = false
		raw, e := json.Marshal(summary)
		if e != nil {
			return unavailable
		}
		p.result = &pb.PreflightResult{Reason: reason, SummaryJson: string(raw)}
		return nil
	}
	ctx = replaydata.With(ctx, j.Config.ReplayData)
	req := svc.Coverage(j)
	var in *sharedInput
	for _, x := range *inputs {
		if j.Config.ReplayData == nil && x.shareable && x.lookback == j.Config.LookbackBars && x.adjustment == j.Config.Adjustment && proto.Equal(x.request, req) {
			in = x
			break
		}
	}
	if in == nil {
		in = &sharedInput{shareable: j.Config.ReplayData == nil, request: req, lookback: j.Config.LookbackBars, adjustment: j.Config.Adjustment}
		*inputs = append(*inputs, in)
		in.prepared, err = store.Prepare(ctx, sc.MarketDataDB, view, req, p.mode == "strict")
		in.prepareErr = sharedSourceError(ctx, err)
	}
	if in.prepareErr != nil {
		return in.prepareErr
	}
	p.input = in.prepared
	p.result, err = p.summarize(in.prepared.Coverage)
	if p.result != nil || err != nil {
		return err
	}
	if in.buildErr != nil {
		return in.buildErr
	}
	if !in.built {
		in.buildErr = sharedSourceError(ctx, in.prepared.Build(ctx, j))
		if in.buildErr != nil {
			return in.buildErr
		}
		in.built = true
	}
	return nil
}

// Driver cancellation can surface as a PostgreSQL error rather than a
// context error. Remember the outcome for exactly this source in this view.
func sharedSourceError(ctx context.Context, err error) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		return context.DeadlineExceeded
	}
	if err != nil || ctx.Err() != nil {
		return unavailable
	}
	return nil
}
