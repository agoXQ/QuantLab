package breadth

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	domain "github.com/agoXQ/QuantLab/app/market/domain/breadth"
)

const newestMaster = `select id from ` + masterSchema + `.daily_revision where source='daoshare' and dataset='stock_basic' order by trade_date desc,id desc limit 1`

func references(ctx context.Context, db *sql.DB, id int64) ([]domain.Listing, error) {
	rows, e := db.QueryContext(ctx, `select r.object_code,r.payload->>'list_status',coalesce(r.payload->>'list_date',''),coalesce(r.payload->>'delist_date',''),m.row_count
 from `+masterSchema+`.daily_revision m join `+masterSchema+`.daily_revision_row r on m.id=r.revision_id
 where m.id=$1 and not m.withdrawn and m.id=(`+newestMaster+`)`, id)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var out []domain.Listing
	var want int
	for rows.Next() {
		var s domain.Listing
		if e = rows.Scan(&s.Code, &s.Status, &s.From, &s.Until, &want); e != nil {
			return nil, e
		}
		s.From = masterDate(s.From)
		s.Until = masterDate(s.Until)
		out = append(out, s)
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	if want == 0 || len(out) != want {
		return nil, domain.ErrEvidence
	}
	return out, nil
}
func masterDate(s string) string {
	if d, e := time.Parse("20060102", s); e == nil {
		return d.Format(time.DateOnly)
	}
	return s
}

func historicalDay(ctx context.Context, offline bool, db *sql.DB, p Plan, g Gap, call Call) ([]domain.Listing, error) {
	seen := map[string]bool{}
	var raw []domain.Listing
	promised, total := false, 0
	for {
		offset := len(raw)
		if !offline {
			if e := reserve(ctx, db, p); e != nil {
				return nil, e
			}
		}
		params := map[string]any{"trade_date": strings.ReplaceAll(g.Day, "-", ""), "offset": offset, "limit": pageSize}
		response, e := call(ctx, g.Dataset, params, fields[g.Dataset])
		if e != nil {
			return nil, e
		}
		if response == nil || response.Code != 0 {
			return nil, ErrInvalid
		}
		d := response.Data
		if promised && len(d.Items) == 0 {
			return nil, ErrInvalid
		}
		total = max(total, d.Count)
		page, e := normalizePage(g, d, seen, offset, true)
		if e != nil {
			return nil, e
		}
		for _, r := range page {
			raw = append(raw, domain.Listing{Code: r.Code, Name: r.Name, From: masterDate(r.Listed)})
		}
		if !d.HasMore && len(page) < pageSize {
			if len(raw) < total {
				return nil, ErrInvalid
			}
			return raw, nil
		}
		promised = d.HasMore
	}
}

// ImportHistory re-audits the approved range before any external call. Each
// day commits independently so a new plan can resume after a failed page.
func ImportHistory(ctx context.Context, db *sql.DB, target string, p Plan, approved string, call Call) (int, error) {
	return importHistory(ctx, db, target, p, approved, call, false)
}

func importHistory(ctx context.Context, db *sql.DB, target string, p Plan, approved string, call Call, offline bool) (int, error) {
	var actual string
	if e := db.QueryRowContext(ctx, "select current_database()").Scan(&actual); e != nil {
		return 0, e
	}
	if actual != target || target == "" || call == nil {
		return 0, ErrInvalid
	}
	if approved == "" || approved != p.Digest {
		return 0, ErrConflict
	}
	fresh, e := AuditWindow(ctx, db, p.To, p.Points, p.Limit, p.Extra)
	if e != nil {
		return 0, e
	}
	if fresh.Digest != approved {
		return 0, ErrConflict
	}
	p = fresh
	var refs []domain.Listing
	n := 0
	for _, g := range p.Gaps {
		if g.Dataset != "bak_basic" {
			continue
		}
		if refs == nil {
			refs, e = references(ctx, db, p.MasterRevision)
			if e == nil {
				refs, e = domain.NormalizeMaster(refs)
			}
			if e != nil {
				return n, e
			}
		}
		var eligible bool
		if e = db.QueryRowContext(ctx, `select to_regclass('breadth.history_master') is not null and $2=(`+newestMaster+`)
 and not exists(select 1 from `+masterSchema+`.daily_revision where source='daoshare' and dataset='stock_basic' and trade_date=$1)`, g.Day, p.MasterRevision).Scan(&eligible); e != nil {
			return n, e
		}
		if !eligible {
			return n, fmt.Errorf("%s stock_basic: %w", g.Day, ErrConflict)
		}
		raw, e := historicalDay(ctx, offline, db, p, g, call)
		if e != nil {
			return n, fmt.Errorf("%s bak_basic: %w", g.Day, e)
		}
		proofs, e := issuanceEvidence(ctx, db, g.Day, g.Day)
		if e != nil {
			return n, e
		}
		proof := issuanceHash(proofs[g.Day])
		if proof != issuanceHash(p.Issuance[g.Day]) {
			return n, ErrConflict
		}
		stocks, e := domain.ReconcileWithIssuance(g.Day, raw, refs, proofs[g.Day])
		if e != nil {
			return n, fmt.Errorf("%s: %w", g.Day, e)
		}
		body, e := json.Marshal(stocks)
		if e != nil {
			return n, e
		}
		res, e := db.ExecContext(ctx, `insert into breadth.history_master(day,revision,source_hash,hash,stocks,issuance_hash)
 select $1::date,$2::bigint,$3,$4,$5::jsonb,$6 where $2=(`+newestMaster+`)
 and not exists(select 1 from `+masterSchema+`.daily_revision where source='daoshare' and dataset='stock_basic' and trade_date=$1)
 on conflict(day) do update set revision=excluded.revision,source_hash=excluded.source_hash,
 hash=excluded.hash,stocks=excluded.stocks,issuance_hash=excluded.issuance_hash,verified_at=clock_timestamp()
 where (breadth.history_master.issuance_hash<>excluded.issuance_hash and breadth.history_master.revision<=excluded.revision)
 or breadth.history_master.revision<excluded.revision and exists(
 select 1 from `+masterSchema+`.daily_revision old where old.id=breadth.history_master.revision
 and (old.withdrawn or exists(select 1 from `+masterSchema+`.daily_revision newer
 where newer.source=old.source and newer.dataset=old.dataset and newer.trade_date=old.trade_date and newer.id>old.id)))`, g.Day, p.MasterRevision, digest(raw), digest(stocks), string(body), proof)
		if e != nil {
			return n, e
		}
		if count, e := res.RowsAffected(); e != nil || count != 1 {
			return n, ErrConflict
		}
		n++
	}
	return n, nil
}

// A native revision, even a withdrawal, takes precedence. A correction to
// the reference snapshot invalidates any rows derived from the old snapshot.
func historyIndex(ctx context.Context, tx masterReader, from, to string, proofs map[string]map[string]string) (map[string]string, error) {
	var installed bool
	if e := tx.QueryRowContext(ctx, "select to_regclass('breadth.history_master') is not null").Scan(&installed); e != nil || !installed {
		return nil, e
	}
	rows, e := tx.QueryContext(ctx, `select h.day::text,h.hash,h.issuance_hash from breadth.history_master h
 join `+masterSchema+`.daily_revision r on r.id=h.revision and not r.withdrawn
 where h.day between $1 and $2 and not exists(select 1 from `+masterSchema+`.daily_revision m
 where m.dataset='stock_basic' and m.source='daoshare' and (m.trade_date=h.day or (m.trade_date=r.trade_date and m.id>r.id)))`, from, to)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var out map[string]string
	for rows.Next() {
		var day, hash, proof string
		if e = rows.Scan(&day, &hash, &proof); e != nil {
			return nil, e
		}
		if proof != issuanceHash(proofs[day]) {
			continue
		}
		if out == nil {
			out = map[string]string{}
		}
		out[day] = hash
	}
	return out, rows.Err()
}
