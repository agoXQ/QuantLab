package logic

import (
	"context"
	"database/sql"
	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/lib/pq"
)

// Terminal status is optional during a rolling release. Never infer a refund
// or a debit from the presence of a dispatch row.
func QuotaStates(ctx context.Context, db *sql.DB, owner int64, ids []int64) map[int64]string {
	if db == nil || len(ids) == 0 || owner <= 0 {
		return nil
	}
	var available bool
	if db.QueryRowContext(ctx, "SELECT to_regclass('backtest_terminal') IS NOT NULL").Scan(&available) != nil {
		return nil
	}
	projection := "'unknown'"
	join := ""
	if available {
		projection = "coalesce(t.quota_status,'unknown')"
		join = "LEFT JOIN backtest_terminal t ON t.job_id=j.id AND t.owner_id=j.user_id"
	}
	rows, e := db.QueryContext(ctx, "SELECT j.id,"+projection+" FROM backtest_job j JOIN backtest_dispatch d ON j.id=d.job_id "+join+" WHERE j.user_id=$1 AND j.id=ANY($2)", owner, pq.Array(ids))
	if e != nil {
		return nil
	}
	defer rows.Close()
	out := map[int64]string{}
	for rows.Next() {
		var id int64
		var value string
		if rows.Scan(&id, &value) != nil {
			return nil
		}
		switch value {
		case "pending", "released", "held", "consumed", "refunded":
			out[id] = value
		default:
			out[id] = "unknown"
		}
	}
	if rows.Err() != nil {
		return nil
	}
	return out
}
func projectQuota(ctx context.Context, db *sql.DB, owner int64, jobs []*pb.BacktestJob) {
	ids := make([]int64, len(jobs))
	for i, v := range jobs {
		ids[i] = v.Id
	}
	states := QuotaStates(ctx, db, owner, ids)
	for _, v := range jobs {
		if val, ok := states[v.Id]; ok {
			v.McpCharged = true
			v.QuotaStatus = val
		}
	}
}
