package breadth

import (
	"context"
	"database/sql"
	"errors"
)

var ErrPending = errors.New("required market inputs pending")

// Readiness is a cheap gate. Only Daily can certify the complete lookback.
func Readiness(ctx context.Context, db *sql.DB, day string) (published bool, missing, key string, err error) {
	err = db.QueryRowContext(ctx, "select exists(select from breadth.current where id and as_of >= $1)", day).Scan(&published)
	if err != nil || published {
		return
	}
	err = db.QueryRowContext(ctx, `select coalesce((select k from unnest(array['daily','adj_factor','stock_basic','index_daily','suspend_d','dc_member']) k
 where not exists(select from `+sourceSchema+`.batch b where b.source='daoshare' and b.dataset=k and b.trade_date=$1::date and b.status='complete') limit 1),'')`, day).Scan(&missing)
	if err == nil && missing == "" {
		err = db.QueryRowContext(ctx, frontier, day).Scan(&key)
	}
	return
}
