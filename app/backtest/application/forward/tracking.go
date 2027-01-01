package forward

import (
	"context"
	"database/sql"
	"strconv"
)

const trackingLimit = 10
const trackingStatus = "status in ('scheduled','active')"
const stoppedStatus = "status in ('stopped','withdrawn','finished')"

func lockOwner(ctx context.Context, tx *sql.Tx, owner int64) error {
	if _, e := tx.ExecContext(ctx, "insert into forward_owner_locks values ($1) on conflict do nothing", owner); e != nil {
		return e
	}
	return tx.QueryRowContext(ctx, "select owner_id from forward_owner_locks where owner_id=$1 for update", owner).Scan(&owner)
}

// Count in a fresh READ COMMITTED statement after the owner and optional season locks.
func admit(ctx context.Context, tx *sql.Tx, owner, season, strategy int64) error {
	var duplicate bool
	var used int
	if e := tx.QueryRowContext(ctx, `select exists(select from forward_entries where season_id=$2 and owner_id=$1 and strategy_id=$3),count(*) from forward_accounts where owner_id=$1 and `+trackingStatus, owner, season, strategy).Scan(&duplicate, &used); e != nil {
		return e
	}
	if duplicate {
		return issue(46007)
	}
	if used >= trackingLimit {
		return issue(46014)
	}
	return nil
}

func visible(ctx context.Context, q rowReader, owner, a int64) error {
	var ok bool
	return q.QueryRowContext(ctx, "select true from forward_accounts where id=$1 and owner_id=$2 and removed_at is null", a, owner).Scan(&ok)
}
func replayAccount(ctx context.Context, q rowReader, owner int64, out M) (M, error) {
	if e := visible(ctx, q, owner, id(out, "account_id")); e != nil {
		return nil, e
	}
	return out, nil
}
func removeAccount(ctx context.Context, tx *sql.Tx, owner, a int64) (M, error) {
	var allowed bool
	if e := tx.QueryRowContext(ctx, "select "+stoppedStatus+" from forward_accounts where id=$1 and owner_id=$2 and removed_at is null for update", a, owner).Scan(&allowed); e != nil {
		return nil, e
	}
	if !allowed {
		return nil, issue(46015)
	}
	_, e := tx.ExecContext(ctx, "update forward_accounts set removed_at=clock_timestamp() where id=$1", a)
	return M{"account_id": strconv.FormatInt(a, 10), "removed": true}, e
}

const settlementSQL = `(select json_build_object('date',day,'equity',equity::text,'return_rate',(nav-1)::text,'daily_pnl',daily_pnl::text,'max_drawdown',max_drawdown::text)
from forward_daily d where d.account_id=a.id order by day desc limit 1)`

func accountPage(ctx context.Context, tx *sql.Tx, owner int64, p M) (M, error) {
	predicate := trackingStatus
	switch str(p, "group") {
	case "tracking":
	case "stopped":
		predicate = stoppedStatus
	default:
		return nil, Invalid
	}
	limit := int64(20)
	if str(p, "limit") != "" {
		limit = id(p, "limit")
		if limit < 1 || limit > 100 {
			return nil, Invalid
		}
	}
	cur := id(p, "cursor")
	if cur == 0 && str(p, "cursor") != "" {
		return nil, Invalid
	}
	var active, ended int
	if e := tx.QueryRowContext(ctx, "select count(*) filter(where "+trackingStatus+"),count(*) filter(where "+stoppedStatus+") from forward_accounts where owner_id=$1 and removed_at is null", owner).Scan(&active, &ended); e != nil {
		return nil, e
	}
	out, e := decode(tx.QueryRowContext(ctx, `select json_build_object('items',coalesce(json_agg(v order by v.account_id::bigint desc),'[]')) from
(select a.id::text account_id,a.title,a.mode,a.status,a.version_id::text,a.version_no,a.first_close,a.capital::text,a.blocked blocked_reason,
s.id::text season_id,s.title season_title,`+settlementSQL+` settlement from
(select * from forward_accounts where owner_id=$1 and removed_at is null and `+predicate+` and ($2::bigint=0 or id<$2) order by id desc limit $3)a
left join forward_entries e on e.account_id=a.id left join forward_seasons s on s.id=e.season_id)v`, owner, cur, limit+1))
	if e != nil {
		return nil, e
	}
	items := out["items"].([]any)
	out["next_cursor"] = nil
	if int64(len(items)) > limit {
		out["next_cursor"] = items[limit-1].(M)["account_id"]
		out["items"] = items[:limit]
	}
	out["counts"] = M{"tracking": active, "stopped": ended}
	out["quota"] = M{"used": active, "limit": trackingLimit}
	return out, nil
}
