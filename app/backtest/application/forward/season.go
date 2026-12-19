package forward

import (
	"context"
	"database/sql"
	"time"
)

func stop(ctx context.Context, tx *sql.Tx, owner, a int64) (M, error) {
	var season int64
	var frozen bool
	e := tx.QueryRowContext(ctx, `select s.id,coalesce(s.published=s.ends,false) from forward_seasons s join forward_entries v on v.season_id=s.id where account_id=$1 and owner_id=$2 for update of s`, a, owner).Scan(&season, &frozen)
	if e != nil && e != sql.ErrNoRows {
		return nil, e
	}
	if frozen {
		return nil, Conflict
	}
	var status string
	e = tx.QueryRowContext(ctx, "select status from forward_accounts where id=$1 and owner_id=$2 for update", a, owner).Scan(&status)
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
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	rows, e := tx.QueryContext(ctx, "select id from forward_seasons where published is distinct from ends order by id for update skip locked")
	if e != nil {
		return e
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if e = rows.Scan(&id); e != nil {
			rows.Close()
			return e
		}
		ids = append(ids, id)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	for _, id := range ids {
		if e = board(ctx, tx, id, true); e != nil {
			return e
		}
	}
	return tx.Commit()
}

func (s *Service) public(ctx context.Context, op string, p M) (M, error) {
	sid := id(p, "season_id")
	switch op {
	case "seasons":
		return decode(s.DB.QueryRowContext(ctx, `select json_build_object('items',coalesce(json_agg(v),'[]')) from (select id::text season_id,title,starts start_date,ends end_date,capital::text,'A 股 · 佣金万三（最低 5 元）· 印花税万五 · 滑点千一' rules,case when published=ends then 'finished' when clock_timestamp()<(starts+time '09:30') at time zone 'Asia/Shanghai' then 'scheduled' else 'active' end status from forward_seasons where rules_version='daily-v1' order by starts desc)v`))
	case "board":
		return decode(s.DB.QueryRowContext(ctx, `select json_build_object('date',published,'items',coalesce(items,'[]'),'waiting',published is null or exists(select 1 from forward_entries v join forward_daily d using(account_id) where season_id=s.id and not withdrawn and d.day>published)) from forward_seasons s left join forward_boards b on b.season_id=s.id and b.day=s.published where s.id=$1`, sid))
	default:
		return decode(s.DB.QueryRowContext(ctx, `select x||jsonb_build_object('curve',coalesce((select jsonb_agg(jsonb_build_object('date',d.day,'nav',d.nav::text) order by d.day) from forward_daily d where d.account_id=v.account_id and d.day<=s.published),'[]')) from forward_seasons s join forward_boards b on b.season_id=s.id and b.day=s.published join forward_entries v on v.season_id=s.id cross join lateral jsonb_array_elements(b.items) x where s.id=$1 and v.id=$2 and x->>'entry_id'=v.id::text`, sid, id(p, "entry_id")))
	}
}
