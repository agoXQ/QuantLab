package breadth

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	domain "github.com/agoXQ/QuantLab/app/market/domain/breadth"
	"github.com/lib/pq"
)

var candidateSchema = schema + stageSchema + `
create table if not exists breadth.candidate(version text primary key,previous text not null,prior_day text not null,as_of date not null,source text not null,plan text not null,proof text not null,created_at timestamptz default clock_timestamp());`

func pointer(ctx context.Context, tx *sql.Tx) (string, string, error) {
	var version, day string
	e := tx.QueryRowContext(ctx, "select version,as_of::text from breadth.current where id").Scan(&version, &day)
	if e == sql.ErrNoRows {
		return "", "", nil
	}
	return version, day, e
}

// Prepare materializes an immutable version. Only Switch can make it visible.
func Prepare(ctx context.Context, db *sql.DB, p Plan, proof, prev string) (string, error) {
	if e := isolated(ctx, db); e != nil {
		return "", e
	}
	fresh, e := AuditWindow(ctx, db, p.To, p.Points, p.Limit, p.Extra)
	if e != nil {
		return "", e
	}
	if fresh.Digest != p.Digest {
		return "", ErrConflict
	}
	p = fresh
	tx, e := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if e != nil {
		return "", e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, candidateSchema); e != nil {
		return "", e
	}
	current, last, e := pointer(ctx, tx)
	if e != nil {
		return "", e
	}
	if current != prev || last > p.To {
		return "", ErrConflict
	}
	var body []byte
	if e = tx.QueryRowContext(ctx, "select body from breadth.evidence where hash=$1", proof).Scan(&body); e != nil {
		return "", e
	}
	var x Evidence
	if json.Unmarshal(body, &x) != nil || digest(x) != proof || x.From != p.From || x.Through != p.To {
		return "", ErrConflict
	}
	var pages string
	if e = tx.QueryRowContext(ctx, `select coalesce(string_agg(hash,',' order by day,dataset,code,start_row),'') from breadth.source_page where plan=$1`, p.Digest).Scan(&pages); e != nil {
		return "", e
	}
	v := p.Source + "-v3-" + digest([]string{p.Digest, proof, pages, prev})
	var exists bool
	if e = tx.QueryRowContext(ctx, "select exists(select 1 from breadth.candidate where version=$1)", v).Scan(&exists); e != nil {
		return "", e
	}
	if exists {
		return v, nil
	}
	tl, e := rosters(ctx, tx, p)
	if e != nil {
		return "", e
	}
	if prev != "" {
		var skipped bool
		if e = tx.QueryRowContext(ctx, "select exists(select 1 from market_ingest.session where source='daoshare' and is_open and trade_date>$1 and trade_date<$2)", last, p.DisplayFrom).Scan(&skipped); e != nil {
			return "", e
		}
		if skipped {
			return "", ErrConflict
		}
		for table, cols := range map[string]string{"calendar": "day,ready", "feature": "day,code,name,price,flags,refs", "member": "day,kind,pool,code", "benchmark": "day,code,price", "index_basis": "day,pool,source_day,revision,hash,reason"} {
			if _, e = tx.ExecContext(ctx, "insert into breadth."+table+" select $1,"+cols+" from breadth."+table+" where version=$2 and day<$3", v, prev, p.DisplayFrom); e != nil {
				return "", e
			}
		}
	}
	if _, e = tx.ExecContext(ctx, revisions+industryInsert, p.DisplayFrom, p.To, v); e != nil {
		return "", e
	}
	if e = project(ctx, tx, p, x, tl, v); e != nil {
		return "", e
	}
	if _, e = tx.ExecContext(ctx, rollup, v); e != nil {
		return "", e
	}
	var invalid bool
	if e = tx.QueryRowContext(ctx, `select exists(select 1 from breadth.total t where version=$1 and day>=$2 and
 (n=0 or gap+factor>0 or n+halt+short<>(select count(*) from breadth.feature f where f.version=t.version and f.day=t.day)))`, v, p.DisplayFrom).Scan(&invalid); e != nil {
		return "", e
	}
	if invalid {
		return "", fmt.Errorf("incomplete totals")
	}
	if db.Stats().MaxOpenConnections == 1 {
		return "", ErrInvalid
	}
	var source string
	if e = db.QueryRowContext(ctx, frontier, p.To).Scan(&source); e != nil {
		return "", e
	}
	if source != p.Source {
		return "", ErrConflict
	}
	if _, e = tx.ExecContext(ctx, `insert into breadth.candidate(version,previous,prior_day,as_of,source,plan,proof) values($1,$2,$3,$4,$5,$6,$7)`, v, prev, last, p.To, source, p.Digest, proof); e != nil {
		return "", e
	}
	return v, tx.Commit()
}

// Switch verifies both ends of the transition, including the empty first
// publication. Rollback deliberately tolerates a newer upstream revision.
func Switch(ctx context.Context, db *sql.DB, v, prev string, rollback bool) error {
	if e := isolated(ctx, db); e != nil {
		return e
	}
	tx, e := db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, "lock table breadth.current in exclusive mode"); e != nil {
		return e
	}
	current, _, e := pointer(ctx, tx)
	if e != nil {
		return e
	}
	var prior, to, source string
	if e = tx.QueryRowContext(ctx, "select prior_day,as_of::text,source from breadth.candidate where version=$1 and previous=$2", v, prev).Scan(&prior, &to, &source); e != nil {
		return e
	}
	if rollback {
		if current != v {
			return ErrConflict
		}
		v, to = prev, prior
	} else {
		if current != prev {
			return ErrConflict
		}
		if _, e = tx.ExecContext(ctx, "lock table market_ingest.daily_revision, market_ingest.batch in share mode nowait"); e != nil {
			return e
		}
		var now string
		if e = tx.QueryRowContext(ctx, frontier, to).Scan(&now); e != nil {
			return e
		}
		if now != source {
			return ErrConflict
		}
	}
	if v == "" {
		_, e = tx.ExecContext(ctx, "delete from breadth.current where id")
	} else {
		_, e = tx.ExecContext(ctx, "insert into breadth.current values(true,$1,$2) on conflict(id) do update set version=excluded.version,as_of=excluded.as_of", v, to)
	}
	if e != nil {
		return e
	}
	return tx.Commit()
}

func project(ctx context.Context, tx *sql.Tx, p Plan, x Evidence, tl domain.Timeline, v string) error {
	windows := map[string]*domain.Window{}
	first := map[string]string{}
	for _, s := range x.Stocks {
		if first[s.ID] == "" || first[s.ID] > s.From {
			first[s.ID] = s.From
		}
	}
	for _, d := range p.Days {
		day := d.Date
		stocks, e := domain.Stocks(day, x.Stocks)
		if e != nil {
			return e
		}
		b, e := inputsForDay(ctx, tx, p, day, stocks)
		if e != nil {
			return fmt.Errorf("%s: %w", day, e)
		}
		var batch [][]any
		next := map[string]*domain.Window{}
		active := map[string]string{}
		for c, s := range stocks {
			w := windows[s.ID]
			if w == nil {
				w = &domain.Window{}
			}
			next[s.ID] = w
			active[s.ID] = c
			price := b.price[c]
			if price == "" && !b.halt[c] || price != "" && b.factor[c] == "" {
				return fmt.Errorf("%s %s unexplained price or factor gap", day, c)
			}
			fs := w.Add(price, b.factor[c], price == "" && b.halt[c])
			if day < p.DisplayFrom {
				continue
			}
			if fs[3].Reason == "short" && first[s.ID] < p.From {
				return fmt.Errorf("%s %s needs earlier warmup", day, c)
			}
			flags, refs := encodeFeatures(fs)
			var value any
			if price != "" {
				value = price
			}
			batch = append(batch, []any{v, day, c, s.Name, value, pq.Array(flags), pq.Array(refs)})
		}
		windows = next
		if day < p.DisplayFrom {
			continue
		}
		if len(b.benchmark) != 4 {
			return fmt.Errorf("%s missing benchmark", day)
		}
		if _, e = tx.ExecContext(ctx, "insert into breadth.calendar values($1,$2,true)", v, day); e != nil {
			return e
		}
		for c, val := range b.benchmark {
			if _, e = tx.ExecContext(ctx, "insert into breadth.benchmark values($1,$2,$3,$4)", v, day, c, val); e != nil {
				return e
			}
		}
		st, e := tx.PrepareContext(ctx, pq.CopyInSchema("breadth", "feature", "version", "day", "code", "name", "price", "flags", "refs"))
		if e != nil {
			return e
		}
		for _, row := range batch {
			if _, e = st.ExecContext(ctx, row...); e != nil {
				st.Close()
				return e
			}
		}
		if _, e = st.ExecContext(ctx); e != nil {
			st.Close()
			return e
		}
		if e = st.Close(); e != nil {
			return e
		}
		for _, pool := range indices[1:] {
			s := tl.At(pool, day)
			if s.Day == "" {
				if _, e = tx.ExecContext(ctx, "insert into breadth.index_basis values($1,$2,$3,null,null,null,'截至当日无完整指数名单')", v, day, pool); e != nil {
					return e
				}
				continue
			}
			codes, e := mapMembers(s, x.Stocks, active)
			if e != nil {
				return e
			}
			if _, e = tx.ExecContext(ctx, "insert into breadth.index_basis values($1,$2,$3,$4,$5,$6,'')", v, day, pool, s.Day, s.Revision, digest(s.Codes)); e != nil {
				return e
			}
			if _, e = tx.ExecContext(ctx, "insert into breadth.member select $1,$2,'index',$3,unnest($4::text[])", v, day, pool, pq.Array(codes)); e != nil {
				return e
			}
		}
	}
	return nil
}
func mapMembers(s domain.Snapshot, stocks []domain.Listing, active map[string]string) ([]string, error) {
	atSource, e := domain.Stocks(s.Day, stocks)
	if e != nil {
		return nil, e
	}
	var codes []string
	for _, c := range s.Codes {
		id := atSource[c].ID
		if id == "" {
			return nil, fmt.Errorf("unresolved %s on %s", c, s.Day)
		}
		if current := active[id]; current != "" {
			codes = append(codes, current)
		}
	}
	return codes, nil
}
