package logic

import (
	"context"
	"database/sql"
	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/lib/pq"
	"time"
)

// Scheduling projects only requested jobs after ranking the environment queue.
// The rank is a sample of dispatch order, not a reservation of a worker.
func Scheduling(ctx context.Context, db *sql.DB, owner int64, ids []int64) map[int64]*pb.QueueSample {
	if db == nil || owner <= 0 || len(ids) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	rows, e := db.QueryContext(ctx, `WITH active AS (
 SELECT j.id,j.user_id,j.status,d.created_at,j.started_at,j.config#>>'{execution,stage}' stage,
 nullif(j.config#>>'{execution,since}','')::timestamptz since,
 row_number() OVER (PARTITION BY j.status='RUNNING' ORDER BY d.due,j.id) pos
 FROM backtest_dispatch d JOIN backtest_job j ON d.job_id=j.id
 WHERE j.status IN ('CREATED','QUEUED','RUNNING'))
 SELECT id,CASE WHEN status='RUNNING' THEN 0 ELSE pos END,
 greatest(0,floor(extract(epoch FROM coalesce(started_at,now())-created_at)*1000))::bigint,
 CASE WHEN status='RUNNING' THEN coalesce(stage,status) ELSE 'QUEUED' END,
 greatest(0,floor(extract(epoch FROM now()-coalesce(since,started_at,created_at))*1000))::bigint,
 now(),status!='RUNNING' AND floor(extract(epoch FROM now()-created_at))>300
 FROM active WHERE user_id=$1 AND id=ANY($2)`, owner, pq.Array(ids))
	if e != nil {
		return nil
	}
	defer rows.Close()
	out := map[int64]*pb.QueueSample{}
	for rows.Next() {
		var id int64
		var at time.Time
		v := new(pb.QueueSample)
		if rows.Scan(&id, &v.QueuePosition, &v.QueuedMs, &v.Stage, &v.StageElapsedMs, &at, &v.Delayed) != nil {
			return nil
		}
		v.SampledAt = at.UTC().Format(time.RFC3339Nano)
		out[id] = v
	}
	if rows.Err() != nil {
		return nil
	}
	if len(out) > 0 {
		estimate(ctx, db, out)
	}
	return out
}

// Use recent successful runs with the same engine, universe class and
// calendar-month bucket. Incomplete or stale capacity data yields no estimate.
func estimate(ctx context.Context, db *sql.DB, out map[int64]*pb.QueueSample) {
	rows, err := db.QueryContext(ctx, `WITH sample AS (
 SELECT o.job_id,(o.durations->>'execution')::float8 seconds
 FROM backtest_outcome o WHERE o.status='COMPLETED' AND finished>now()-interval '14 days'
 ORDER BY finished DESC LIMIT 500
 ), typical AS (
 SELECT d.engine_version engine,cardinality(j.universe)>=1000 wide,(end_date-start_date)/30 months,
 percentile_cont(0.5) WITHIN GROUP (ORDER BY seconds) median
 FROM sample s JOIN backtest_job j ON j.id=s.job_id JOIN backtest_dispatch d ON d.job_id=j.id
 WHERE seconds>0 GROUP BY 1,2,3 HAVING count(*)>=5
 ), capacity AS (
 SELECT sum(configured) slots,sum(active) busy FROM backtest_worker_health WHERE seen>now()-interval '45s'
 )
 SELECT j.id,coalesce(t.median,0),j.status='RUNNING',coalesce(extract(epoch FROM now()-started_at),0),c.slots,c.busy
 FROM backtest_job j JOIN backtest_dispatch d ON d.job_id=j.id CROSS JOIN capacity c
 LEFT JOIN typical t ON d.engine_version=t.engine AND (cardinality(j.universe)>=1000)=t.wide AND (end_date-start_date)/30=t.months
 WHERE j.status IN ('RUNNING','QUEUED','CREATED') ORDER BY (j.status='RUNNING') DESC,d.due,j.id LIMIT 512`)
	if err != nil {
		return
	}
	defer rows.Close()
	var slots []float64
	var active, busy int
	for rows.Next() {
		var id int64
		var typical, elapsed float64
		var running bool
		var count int
		if rows.Scan(&id, &typical, &running, &elapsed, &count, &busy) != nil || count <= 0 || count > 256 || typical <= 0 {
			return
		}
		if slots == nil {
			slots = make([]float64, count)
		}
		idx := 0
		if running {
			if active >= count || elapsed >= typical {
				return
			}
			idx = active
			active++
			typical -= max(0, elapsed)
		} else {
			if busy != active {
				return
			}
			for i := range slots {
				if slots[i] < slots[idx] {
					idx = i
				}
			}
		}
		slots[idx] += typical
		if v := out[id]; v != nil {
			at, _ := time.Parse(time.RFC3339Nano, v.SampledAt)
			v.EstimatedFinishAt = at.Add(time.Duration(slots[idx] * 1e9)).Format(time.RFC3339Nano)
		}
	}
}
