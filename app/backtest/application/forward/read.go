package forward

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"
	"time"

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
	m, e := decode(tx.QueryRowContext(ctx, `select row_to_json(v) from (select id::text account_id,title,mode,version_no,version_id::text,status,capital::text,first_close,blocked blocked_reason,checked_at,(select outcome from forward_events where account_id=$2 order by day desc,phase asc limit 1) last_outcome from forward_accounts where owner_id=$1 and id=$2)v`, owner, a))
	if e != nil {
		return nil, e
	}
	var raw, quote []byte
	var at sql.NullTime
	var initial, prev, dd float64
	e = tx.QueryRowContext(ctx, `select checkpoint,quote,checked_at,capital,coalesce((select equity from forward_daily where account_id=$1 and day<coalesce((quote->>'as_of')::timestamptz at time zone 'Asia/Shanghai',(select max(day)::timestamp from forward_events where account_id=$1))::date order by day desc limit 1),capital),coalesce((select max(max_drawdown) from forward_daily where account_id=$1),0) from forward_accounts where id=$1`, a).Scan(&raw, &quote, &at, &initial, &prev, &dd)
	if e != nil {
		return nil, e
	}
	var st account
	if e = json.Unmarshal(raw, &st); e != nil {
		return nil, e
	}
	if st.Port == nil {
		st.Port = portfolio.New(a, initial)
	}
	view := mark(st.Port, st.AsOf, nil)
	for _, pos := range view["positions"].([]M) {
		pos["halted"] = st.Halted[str(pos, "code")]
	}
	if !at.Valid {
		view["as_of"] = nil
	}
	if quote != nil {
		if e = json.Unmarshal(quote, &view); e != nil {
			return nil, e
		}
	}
	for k, v := range view {
		m[k] = v
	}
	eq, _ := strconv.ParseFloat(str(m, "equity"), 64)
	m["return_rate"] = rate(eq/initial - 1)
	m["daily_pnl"] = cash(eq - prev)
	m["max_drawdown"] = rate(dd)
	when, _ := time.Parse(time.RFC3339, str(m, "as_of"))
	m["estimated"] = quote != nil
	m["stale"] = m["blocked_reason"] != nil || m["status"] == "active" && session(time.Now().In(zone)) && time.Since(when) > 3*time.Minute
	return m, nil
}

func history(ctx context.Context, tx *sql.Tx, owner int64, op string, p M) (M, error) {
	if op == "list" {
		return decode(tx.QueryRowContext(ctx, `select json_build_object('items',coalesce(json_agg(v),'[]')) from (select id::text account_id,title,mode,status,version_id::text,version_no,first_close,capital::text from forward_accounts where owner_id=$1 order by id desc)v`, owner))
	}
	a := id(p, "account_id")
	var ok bool
	if e := tx.QueryRowContext(ctx, "select true from forward_accounts where id=$1 and owner_id=$2", a, owner).Scan(&ok); e != nil {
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

func session(now time.Time) bool {
	m := now.Hour()*60 + now.Minute()
	return now.Weekday() != 0 && now.Weekday() != 6 && (m >= 570 && m <= 690 || m >= 780 && m <= 900)
}

func (s *Service) refresh(ctx context.Context) error {
	now := time.Now().In(zone)
	if s.Now != nil {
		now = s.Now()
	}
	if !session(now) || s.Quotes == nil {
		return nil
	}
	rows, e := s.DB.QueryContext(ctx, "select id,revision,checkpoint from forward_accounts where status='active' and phase='close' and (due at time zone 'Asia/Shanghai')::date=$1", date(now))
	if e != nil {
		return e
	}
	type target struct {
		id, rev int64
		state   account
	}
	var all []target
	seen := map[string]bool{}
	var codes []string
	defer rows.Close()
	for rows.Next() {
		var t target
		var b []byte
		if e = rows.Scan(&t.id, &t.rev, &b); e != nil {
			return e
		}
		if e = json.Unmarshal(b, &t.state); e != nil {
			return e
		}
		if t.state.Port == nil || len(t.state.Port.Positions) == 0 {
			continue
		}
		all = append(all, t)
		for c := range t.state.Port.Positions {
			if !seen[c] {
				codes = append(codes, c)
				seen[c] = true
			}
		}
	}
	if e = rows.Err(); e != nil || len(all) == 0 {
		return e
	}
	prices, at, e := s.Quotes(ctx, codes, now)
	if e != nil {
		return e
	}
	if date(at) != date(now) || at.After(now) || now.Sub(at) > 3*time.Minute {
		return Unavailable
	}
	for _, t := range all {
		v := mark(t.state.Port, at, prices)
		if v == nil {
			continue
		}
		b, e := json.Marshal(v)
		if e != nil {
			return e
		}
		if _, e = s.DB.ExecContext(ctx, `update forward_accounts set quote=$1 where id=$2 and revision=$3 and status='active' and (quote is null or (quote->>'as_of')::timestamptz<$4)`, string(b), t.id, t.rev, at); e != nil {
			return e
		}
	}
	return nil
}
