package logic

import (
	"github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/lib/pq"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// One bounded result per version (or job). Reports never cross accounts.
func (l *ListBacktestsLogic) summaries(owner int64, ids []int64, latest bool) ([]*pb.RunSummary, error) {
	if len(ids) > 1000 {
		return nil, status.Error(codes.InvalidArgument, "查询批次过大")
	}
	if len(ids) == 0 {
		return nil, nil
	}
	if l.svcCtx.DB == nil {
		return l.memorySummaries(owner, ids, latest)
	}
	key := "j.id"
	if latest {
		key = "j.version_id"
	}
	rows, err := l.svcCtx.DB.QueryContext(l.ctx, `WITH picks AS (
 SELECT DISTINCT ON (`+key+`) j.id,j.strategy_id,j.version_id,j.finished_at,j.status
 FROM backtest_job j WHERE j.user_id=$1 AND `+key+`=ANY($2) AND NOT EXISTS(SELECT 1 FROM backtest_replay_migration m WHERE m.target_job_id=j.id)
 ORDER BY `+key+`,(j.status='COMPLETED') DESC,j.finished_at DESC NULLS LAST,j.id DESC)
 SELECT p.id,coalesce(p.strategy_id,0),coalesce(p.version_id,0),coalesce(extract(epoch from p.finished_at)::bigint,0),p.status,
 r.job_id IS NOT NULL,coalesce(r.total_return,0),coalesce(r.sharpe_ratio,0),coalesce(r.max_drawdown,0),
 ARRAY(SELECT (r.equity_curve->i->>'total_asset')::float8 FROM generate_series(0,jsonb_array_length(r.equity_curve)-1,greatest(1,jsonb_array_length(r.equity_curve)/40)) i)
 FROM picks p LEFT JOIN backtest_report r ON r.job_id=p.id AND p.status='COMPLETED'`, owner, pq.Array(ids))
	if err != nil {
		return nil, status.Error(codes.Unavailable, "回测摘要暂不可用")
	}
	defer rows.Close()
	var result []*pb.RunSummary
	for rows.Next() {
		s := new(pb.RunSummary)
		if err = rows.Scan(&s.JobId, &s.StrategyId, &s.VersionId, &s.FinishedAt, &s.Status, &s.HasReport, &s.TotalReturn, &s.SharpeRatio, &s.MaxDrawdown, pq.Array(&s.Spark)); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}
func (l *ListBacktestsLogic) memorySummaries(owner int64, ids []int64, latest bool) ([]*pb.RunSummary, error) {
	query := backtest.ListJobsQuery{UserID: owner, Limit: 200}
	want := map[int64]bool{}
	for _, id := range ids {
		want[id] = true
	}
	found := map[int64]*pb.RunSummary{}
	for {
		jobs, e := l.svcCtx.BacktestSvc.List(l.ctx, query)
		if e != nil {
			return nil, e
		}
		for _, job := range jobs {
			j := jobToProto(job)
			key := j.Id
			if latest {
				key = j.VersionId
			}
			if j.UserId != owner || !want[key] {
				continue
			}
			prev := found[key]
			if prev != nil && (j.Status != "COMPLETED" || prev.Status == "COMPLETED" && prev.FinishedAt >= j.FinishedAt) {
				continue
			}
			found[key] = &pb.RunSummary{JobId: j.Id, StrategyId: j.StrategyId, VersionId: j.VersionId, FinishedAt: j.FinishedAt, Status: j.Status}
		}
		if len(jobs) < query.Limit {
			break
		}
		query.BeforeID = jobs[len(jobs)-1].ID
	}
	var out []*pb.RunSummary
	for _, s := range found {
		if s.Status == "COMPLETED" {
			r, e := l.svcCtx.BacktestSvc.GetReport(l.ctx, s.JobId)
			if e == nil && r != nil {
				s.HasReport = true
				s.TotalReturn = r.TotalReturn
				s.MaxDrawdown = r.MaxDrawdown
				s.SharpeRatio = r.SharpeRatio
				for i := 0; i < len(r.EquityCurve); i += max(1, len(r.EquityCurve)/40) {
					s.Spark = append(s.Spark, r.EquityCurve[i].TotalAsset)
				}
			}
		}
		out = append(out, s)
	}
	return out, nil
}
