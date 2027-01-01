package forward

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"

	"github.com/agoXQ/QuantLab/app/backtest/domain/portfolio"
)

func decode(r *sql.Row) (M, error) {
	var b []byte
	var m M
	if e := r.Scan(&b); e != nil {
		return nil, e
	}
	e := json.Unmarshal(b, &m)
	return m, e
}

func detail(ctx context.Context, tx *sql.Tx, owner, a int64) (M, error) {
	m, e := decode(tx.QueryRowContext(ctx, `select row_to_json(v) from (select id::text account_id,title,mode,version_no,version_id::text,status,capital::text,first_close,blocked blocked_reason,checked_at,(select outcome from forward_events where account_id=$2 order by day desc,phase asc limit 1) last_outcome, `+settlementSQL+` settlement from forward_accounts a where owner_id=$1 and id=$2 and removed_at is null)v`, owner, a))
	if e != nil {
		return nil, e
	}
	var raw []byte
	var at sql.NullTime
	var initial, prev, dd float64
	e = tx.QueryRowContext(ctx, `select checkpoint,checked_at,capital,coalesce((select equity from forward_daily where account_id=$1 and day<(select max(day) from forward_daily where account_id=$1) order by day desc limit 1),capital),coalesce((select max(max_drawdown) from forward_daily where account_id=$1),0) from forward_accounts where id=$1`, a).Scan(&raw, &at, &initial, &prev, &dd)
	if e != nil {
		return nil, e
	}
	var payload []byte
	var digest string
	if err := tx.QueryRowContext(ctx, `select payload,digest from forward_snapshots where account_id=$1`, a).Scan(&payload, &digest); err == nil {
		if f, err := thaw(payload, digest); err == nil && f.Config.FilterMode != "" {
			m["filter_mode"] = f.Config.FilterMode
			m["filter_start"] = f.Config.FilterStart
		}
	} else if err != sql.ErrNoRows {
		return nil, err
	}
	var st account
	if e = json.Unmarshal(raw, &st); e != nil {
		return nil, e
	}
	if st.Port == nil {
		st.Port = portfolio.New(a, initial)
	}
	view := mark(st.Port, st.AsOf)
	for _, pos := range view["positions"].([]M) {
		pos["halted"] = st.Halted[str(pos, "code")]
	}
	if !at.Valid {
		view["as_of"] = nil
	}
	for k, v := range view {
		m[k] = v
	}
	eq, _ := strconv.ParseFloat(str(m, "equity"), 64)
	m["return_rate"] = rate(eq/initial - 1)
	m["daily_pnl"] = cash(eq - prev)
	m["max_drawdown"] = rate(dd)
	m["estimated"] = false
	m["stale"] = m["blocked_reason"] != nil
	return m, nil
}

func history(ctx context.Context, tx *sql.Tx, owner int64, op string, p M) (M, error) {
	if op == "list" {
		if str(p, "group") != "" || str(p, "limit") != "" || str(p, "cursor") != "" {
			return accountPage(ctx, tx, owner, p)
		}
		return decode(tx.QueryRowContext(ctx, `select json_build_object('items',coalesce(json_agg(v),'[]')) from (select id::text account_id,title,mode,status,version_id::text,version_no,first_close,capital::text from forward_accounts where owner_id=$1 and removed_at is null order by id desc)v`, owner))
	}
	a := id(p, "account_id")
	if e := visible(ctx, tx, owner, a); e != nil {
		return nil, e
	}
	cur := id(p, "cursor")
	if cur == 0 {
		cur = 1 << 62
	}
	query := `select o.seq,o.payload||jsonb_build_object('fills',case when f.payload is null then '[]'::jsonb else jsonb_build_array(f.payload) end) from forward_orders o left join forward_fills f using(account_id,seq) where o.account_id=$1 and o.seq<$2 order by o.seq desc limit 101`
	if op == "daily" {
		query = `select day-date '1900-01-01',jsonb_build_object('date',day,'equity',equity::text,'daily_pnl',daily_pnl::text,'benchmark_nav',benchmark_nav::text,'nav',nav::text,'return_rate',(nav-1)::text,'max_drawdown',max_drawdown::text) from forward_daily where account_id=$1 and (day-date '1900-01-01')::bigint<$2 order by day desc limit 101`
	}
	rows, e := tx.QueryContext(ctx, query, a, cur)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var next any
	items := []json.RawMessage{}
	for rows.Next() {
		if len(items) == 100 {
			next = strconv.FormatInt(cur, 10)
			break
		}
		var b []byte
		if e = rows.Scan(&cur, &b); e != nil {
			return nil, e
		}
		items = append(items, b)
	}
	return M{"items": items, "next_cursor": next}, rows.Err()
}
