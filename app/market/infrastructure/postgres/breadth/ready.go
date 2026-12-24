package breadth

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

var ErrPending = errors.New("required market inputs pending")

// Readiness is a cheap gate. Only Daily can certify the complete lookback.
func Readiness(ctx context.Context, db *sql.DB, day string) (published bool, missing, key string, err error) {
	var version, last string
	err = db.QueryRowContext(ctx, `select coalesce(c.version,''),coalesce(c.as_of::text,''),(`+frontier+`),
 coalesce((select k from unnest(array['daily','adj_factor','stock_basic','index_daily','suspend_d','dc_member']) k
 where not exists(select from `+sourceSchema+`.batch b where b.source='daoshare' and b.dataset=k and b.trade_date=$1::date and b.status='complete') limit 1),'')
 from (values(true)) as slot(id) left join breadth.current c using(id)`, day).Scan(&version, &last, &key, &missing)
	if err != nil {
		return false, "", "", err
	}
	if last > day {
		return true, "", key, nil
	}
	if missing != "" {
		return false, missing, key, nil
	}
	if sourceSchema == "breadth_feed" {
		var complete bool
		err = db.QueryRowContext(ctx, `select count(distinct ts_code)=6 from breadth_feed.daily_price
 where source='daoshare' and dataset='index_daily' and trade_date=$1 and close>0
 and ts_code in ('000001.SH','000300.SH','000905.SH','000852.SH','399001.SZ','399006.SZ')`, day).Scan(&complete)
		if err != nil {
			return false, "", "", err
		}
		if !complete {
			return false, "index_daily", key, nil
		}
	}
	return last == day && strings.HasPrefix(version, key+"-master7-") && storageVersion(version) == dailyRows, "", key, nil
}
