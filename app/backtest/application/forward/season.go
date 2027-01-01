package forward

import (
	"context"
	"database/sql"
	"time"
)

func stop(ctx context.Context, tx *sql.Tx, owner, a int64) (M, error) {
	if err := visible(ctx, tx, owner, a); err != nil {
		return nil, err
	}
	var season int64
	var frozen bool
	e := tx.QueryRowContext(ctx, `select s.id,s.closed_at is not null or coalesce(s.published=s.ends,false) from forward_seasons s join forward_entries v on v.season_id=s.id where account_id=$1 and owner_id=$2 for update of s`, a, owner).Scan(&season, &frozen)
	if e != nil && e != sql.ErrNoRows {
		return nil, e
	}
	if frozen {
		return nil, Conflict
	}
	var status string
	e = tx.QueryRowContext(ctx, "select status from forward_accounts where id=$1 and owner_id=$2 and removed_at is null for update", a, owner).Scan(&status)
	if e != nil {
		return nil, e
	}
	if status == "finished" {
		return nil, Conflict
	}
	if status != "stopped" && status != "withdrawn" {
		status = "stopped"
		if season != 0 {
			status = "withdrawn"
			if _, e = tx.ExecContext(ctx, "update forward_entries set withdrawn=true where account_id=$1", a); e != nil {
				return nil, e
			}
			if e = board(ctx, tx, season, false); e != nil {
				return nil, e
			}
		}
		if _, e = tx.ExecContext(ctx, "update forward_accounts set status=$1,due=null,blocked=null,revision=revision+1,lease_until=null where id=$2", status, a); e != nil {
			return nil, e
		}
		if _, e = tx.ExecContext(ctx, `update forward_orders set payload=payload||'{"status":"CANCELED"}'::jsonb where account_id=$1 and payload->>'status'='PENDING'`, a); e != nil {
			return nil, e
		}
	}
	return M{"account_id": a, "status": status}, nil
}

// Materialize only published, non-sensitive fields. All writers lock season first.
func board(ctx context.Context, tx *sql.Tx, sid int64, advance bool) error {
	var d sql.NullTime
	if advance {
		e := tx.QueryRowContext(ctx, `select min(last_day) from (select max(day) last_day from forward_entries e left join forward_daily d using(account_id) where season_id=$1 and not withdrawn group by account_id)v having count(*)=count(last_day)`, sid).Scan(&d)
		if e != nil && e != sql.ErrNoRows {
			return e
		}
		if d.Valid {
			var missing bool
			if e := tx.QueryRowContext(ctx, `select exists(select from forward_entries e where season_id=$1 and not withdrawn and not exists(select from forward_daily where account_id=e.account_id and day=$2))`, sid, d.Time.Format(time.DateOnly)).Scan(&missing); e != nil {
				return e
			}
			if missing {
				return nil
			}
			if _, e = tx.ExecContext(ctx, "update forward_seasons set published=$2 where id=$1 and (published is null or published<$2)", sid, d.Time.Format(time.DateOnly)); e != nil {
				return e
			}
		}
	}
	_, e := tx.ExecContext(ctx, `insert into forward_boards
 select $1::bigint,published,jsonb_agg(to_jsonb(r)-'published' order by rank nulls last,entry_id) from (
 select s.published,v.id::text entry_id,v.nickname,v.display_name,
 case when withdrawn then 'withdrawn' when published=ends then 'finished' else 'active' end status,
 case when not withdrawn then rank() over(partition by withdrawn order by equity desc) end rank,
 (nav-1)::text return_rate,max_drawdown::text max_drawdown
 from forward_entries v join forward_seasons s on s.id=v.season_id
 left join lateral(select * from forward_daily x where x.account_id=v.account_id and x.day<=s.published order by day desc limit 1)d on true
 where s.id=$1 and s.published is not null)r group by published
 on conflict(season_id,day) do update set items=excluded.items`, sid)
	return e
}

func (s *Service) publish(ctx context.Context) error {
	var first error
	var cursor int64
	for {
		rows, e := s.DB.QueryContext(ctx, "select id from forward_seasons where id>$1 and closed_at is null and published is distinct from ends order by id limit 50", cursor)
		if e != nil {
			return e
		}
		var ids []int64
		for rows.Next() {
			if e = rows.Scan(&cursor); e != nil {
				rows.Close()
				return e
			}
			ids = append(ids, cursor)
		}
		if e = rows.Err(); e != nil {
			return e
		}
		for _, sid := range ids {
			if e = s.publishOne(ctx, sid); e != nil && first == nil {
				first = e
			}
		}
		if len(ids) < 50 {
			return first
		}
	}
}

func (s *Service) publishOne(ctx context.Context, sid int64) error {
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var last string
	e = tx.QueryRowContext(ctx, "select ends::text from forward_seasons where id=$1 and closed_at is null and published is distinct from ends for update skip locked", sid).Scan(&last)
	if e == sql.ErrNoRows {
		return nil
	}
	if e != nil {
		return e
	}
	if e = board(ctx, tx, sid, true); e != nil {
		return e
	}
	now, e := s.now(ctx, tx)
	if e != nil {
		return e
	}
	if !now.Before(parseDay(last).Add(15 * time.Hour)) {
		_, e = tx.ExecContext(ctx, `update forward_seasons s set closed_at=$2,close_reason=case
 when published=ends then 'completed'
 when exists(select from forward_entries where season_id=s.id) then 'all_withdrawn'
 else 'empty' end where id=$1 and (published=ends or not exists(select from forward_entries where season_id=s.id and not withdrawn))`, sid, now)
		if e != nil {
			return e
		}
	}
	return tx.Commit()
}

const seasonRules = "A 股 · 佣金万三（最低 5 元）· 印花税万五 · 滑点千一"
const phaseSQL = `case when closed_at is not null or published=ends then 'finished'
 when $1::timestamptz<(starts+time '09:30') at time zone 'Asia/Shanghai' then 'registration'
 when $1::timestamptz>=(ends+time '15:00') at time zone 'Asia/Shanghai' then 'settling'
 else 'active' end`

func seasonProjection(admin bool) string {
	extra := ""
	if admin {
		extra = ",s.opened_at,s.created_by::text"
	}
	return `select s.id::text season_id,title,starts start_date,ends end_date,capital::text,'` + seasonRules + `' rules,kind,
 (starts+time '09:30') at time zone 'Asia/Shanghai' deadline,
 case phase when 'finished' then 'finished' when 'registration' then 'scheduled' else 'active' end status,
 phase,phase='registration' and calendar_gap is null can_register,coalesce(close_reason,case when published=ends then 'completed' end) close_reason` + extra + `
 from (select *,` + phaseSQL + ` phase from forward_seasons) s`
}
func (s *Service) seasons(ctx context.Context, admin bool) (M, error) {
	now, e := s.now(ctx, s.DB)
	if e != nil {
		return nil, e
	}
	extra := ""
	if admin {
		extra = ",'checked_at',checked_at,'missing_day',missing_day,'problem',problem"
	}
	return decode(s.DB.QueryRowContext(ctx, `select json_build_object('items',
 (select coalesce(json_agg(v order by start_date desc,season_id::bigint desc),'[]') from (`+seasonProjection(admin)+` where rules_version='daily-v1')v),
 'server_time',$1::timestamptz,'schedule_state',case when checked_at is null then 'disabled'
 when problem is not null or checked_at<$1::timestamptz-interval '2 minutes' then 'pending' else 'ready' end`+extra+`) from forward_schedule_state`, now))
}

func (s *Service) public(ctx context.Context, op string, p M) (M, error) {
	sid := id(p, "season_id")
	switch op {
	case "seasons":
		return s.seasons(ctx, false)
	case "board":
		now, e := s.now(ctx, s.DB)
		if e != nil {
			return nil, e
		}
		return decode(s.DB.QueryRowContext(ctx, `select json_build_object('date',published,'items',coalesce(items,'[]'),'phase',phase,'close_reason',coalesce(close_reason,case when published=ends then 'completed' end),
'waiting',phase<>'finished' and (phase='settling' or published is null or exists(select from forward_entries v join forward_daily d using(account_id) where season_id=s.id and not withdrawn and d.day>published)))
from (select *,`+phaseSQL+` phase from forward_seasons)s left join forward_boards b on b.season_id=s.id and b.day=s.published where s.id=$2`, now, sid))
	default:
		return decode(s.DB.QueryRowContext(ctx, `select x||jsonb_build_object('curve',coalesce((select jsonb_agg(jsonb_build_object('date',d.day,'nav',d.nav::text) order by d.day) from forward_daily d where d.account_id=v.account_id and d.day<=s.published),'[]')) from forward_seasons s join forward_boards b on b.season_id=s.id and b.day=s.published join forward_entries v on v.season_id=s.id cross join lateral jsonb_array_elements(b.items) x where s.id=$1 and v.id=$2 and x->>'entry_id'=v.id::text`, sid, id(p, "entry_id")))
	}
}
