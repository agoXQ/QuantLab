package breadth

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"strings"
	"time"

	domain "github.com/agoXQ/QuantLab/app/market/domain/breadth"
)

//go:embed daily.sql
var dailySchema string

// MVCC keeps the previous rows visible to all readers until the replacement
// transaction commits. The logical version still changes for pagination.
const dailyRows = "breadth-daily-v4"

func storageVersion(v string) string {
	if strings.HasSuffix(v, "-daily-v4") {
		return dailyRows
	}
	return v
}

// Daily runs under a role with SELECT on the input tables, never the loader's
// credentials. Schema installation is a separate, one-time migration.
func Daily(ctx context.Context, db *sql.DB, target, day string) (string, error) {
	var actual string
	if e := db.QueryRowContext(ctx, "select current_database()").Scan(&actual); e != nil {
		return "", e
	}
	if target == "" || actual != target || db.Stats().MaxOpenConnections == 1 {
		return "", ErrInvalid
	}
	if sourceSchema == "breadth_feed" {
		if e := guardWindow(ctx, db); e != nil {
			return "", e
		}
	}
	started := time.Now()
	defer func() { log.Printf("breadth stage=total day=%s elapsed=%s", day, time.Since(started)) }()
	p, e := Audit(ctx, db, day, 60, 1)
	if e != nil {
		return "", e
	}
	log.Printf("breadth stage=audit day=%s days=%d elapsed=%s", day, len(p.Days), time.Since(started))
	for _, a := range p.Days {
		if a.MissingFactors > 0 {
			log.Printf("breadth state=pending day=%s dataset=adj_factor count=%d code=%s", a.Date, a.MissingFactors, a.MissingCode)
		}
	}
	for _, g := range p.Gaps {
		// A missing monthly observation is permitted. The domain timeline looks
		// backwards from each session and never uses a later snapshot.
		if g.Dataset != "index_weight" {
			return "", fmt.Errorf("%w: incomplete %s %s %s", ErrPending, g.Day, g.Dataset, g.Code)
		}
	}
	p.Gaps = nil
	tx, e := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if e != nil {
		return "", e
	}
	defer tx.Rollback()
	var locked bool
	if e = tx.QueryRowContext(ctx, "select pg_try_advisory_xact_lock(hashtext('quantlab.breadth.daily'))").Scan(&locked); e != nil {
		return "", e
	}
	if !locked {
		return "", fmt.Errorf("publication lock: %w", ErrConflict)
	}
	old, last, e := pointer(ctx, tx)
	if e != nil {
		return "", e
	}
	if last > day {
		return "", ErrConflict
	}
	v := p.Source + "-master7-" + p.Digest + "-daily-v4"
	if old == v {
		return v, nil
	}
	if last != "" && last < p.DisplayFrom {
		var gap bool
		if e = tx.QueryRowContext(ctx, "select exists(select 1 from "+sourceSchema+".session where source='daoshare' and is_open and trade_date>$1 and trade_date<$2)", last, p.DisplayFrom).Scan(&gap); e != nil {
			return "", e
		}
		if gap {
			return "", errors.New("missing intervening sessions")
		}
	}
	var ready int
	if e = tx.QueryRowContext(ctx, `select count(*) from `+sourceSchema+`.batch b join `+sourceSchema+`.session s using(source,trade_date)
 where b.source='daoshare' and b.dataset='index_daily' and b.status='complete' and s.is_open and b.trade_date between $1 and $2`, p.DisplayFrom, day).Scan(&ready); e != nil {
		return "", e
	}
	if ready != p.Points {
		return "", fmt.Errorf("%w: incomplete benchmark batches", ErrPending)
	}
	stage := time.Now()
	x, e := dailyStocks(ctx, tx, p)
	if e != nil {
		return "", e
	}
	snapshots, e := publishedRosters(ctx, tx, day)
	if e != nil {
		return "", e
	}
	log.Printf("breadth stage=rosters day=%s elapsed=%s", day, time.Since(stage))
	stage = time.Now()
	tl, e := domain.Resolve(snapshots)
	if e != nil {
		return "", e
	}
	for table, cols := range map[string]string{
		"calendar": "day,ready", "feature": "day,code,name,price,flags,refs", "member": "day,kind,pool,code",
		"benchmark": "day,code,price", "index_basis": "day,pool,source_day,revision,hash,reason", "total": "day,j,n,above,hi,lo,halt,short,gap,factor"} {
		// A legacy publication may have superseded an earlier daily run.
		if storageVersion(old) != dailyRows {
			if _, e = tx.ExecContext(ctx, "delete from breadth."+table+" where version=$1", dailyRows); e != nil {
				return "", e
			}
		}
		if old != "" && storageVersion(old) != dailyRows {
			if _, e = tx.ExecContext(ctx, "insert into breadth."+table+" select $1,"+cols+" from breadth."+table+" where version=$2 and day<$3", dailyRows, old, p.DisplayFrom); e != nil {
				return "", e
			}
		}
		if _, e = tx.ExecContext(ctx, "delete from breadth."+table+" where version=$1 and day>=$2", dailyRows, p.DisplayFrom); e != nil {
			return "", e
		}
	}
	if _, e = tx.ExecContext(ctx, revisions+industryInsert, p.DisplayFrom, day, dailyRows); e != nil {
		return "", e
	}
	if e = project(ctx, tx, p, x, tl, dailyRows); e != nil {
		return "", e
	}
	if _, e = tx.ExecContext(ctx, dailyRollup, dailyRows, p.DisplayFrom); e != nil {
		return "", e
	}
	log.Printf("breadth stage=projection day=%s elapsed=%s", day, time.Since(stage))
	var valid int
	if e = tx.QueryRowContext(ctx, `select count(*) from breadth.total t where t.version=$1 and t.day between $2 and $3
 and n>0 and gap=0 and factor=0 and n+halt+short=(select count(*) from breadth.feature f where f.version=t.version and f.day=t.day)`, dailyRows, p.DisplayFrom, day).Scan(&valid); e != nil {
		return "", e
	}
	if valid != p.Points*len(domain.Periods) {
		return "", errors.New("daily breadth reconciliation failed")
	}
	if sourceSchema == "breadth_feed" && day == bundleEnd {
		if e := verifyWindow(ctx, tx); e != nil {
			return "", e
		}
	}
	var now string
	if e = db.QueryRowContext(ctx, frontier, day).Scan(&now); e != nil {
		return "", e
	}
	proofs, err := issuanceEvidence(ctx, db, p.From, day)
	if err != nil {
		return "", err
	}
	if digest(proofs) != digest(p.Issuance) {
		return "", ErrConflict
	}
	if len(p.History) > 0 {
		current, err := historyIndex(ctx, db, p.From, day, proofs)
		if err != nil {
			return "", err
		}
		if !maps.Equal(current, p.History) {
			return "", ErrConflict
		}
	}
	if now != p.Source {
		return "", ErrConflict
	}
	res, e := tx.ExecContext(ctx, `insert into breadth.current values(true,$1,$2) on conflict(id) do update
 set version=excluded.version,as_of=excluded.as_of where breadth.current.version=$3`, v, day, old)
	if e != nil {
		return "", e
	}
	if n, e := res.RowsAffected(); e != nil || n != 1 {
		return "", ErrConflict
	}
	if e = tx.Commit(); e != nil {
		return "", e
	}
	return v, nil
}

// Resolve each dated master independently. Compress unchanged consecutive
// observations into half-open intervals to avoid a stock-by-day history in RAM.
func dailyStocks(ctx context.Context, tx *sql.Tx, p Plan) (Evidence, error) {
	var x Evidence
	active := map[string]int{}
	for _, day := range p.Days {
		records, e := dayListings(ctx, tx, day.Date, p.History[day.Date])
		if e != nil {
			return x, fmt.Errorf("%s: %w", day.Date, e)
		}
		next := map[string]int{}
		for _, s := range records {
			if !domain.EquityCode(s.Code) || day.Date < s.From || s.Until != "" && day.Date >= s.Until {
				continue
			}
			if p.Issuance[day.Date][s.Code] != "" {
				return x, fmt.Errorf("%s %s active during issuance: %w", day.Date, s.Code, domain.ErrEvidence)
			}
			if s.Status == "D" && s.Until == "" {
				return x, domain.ErrEvidence
			}
			if _, ok := next[s.Code]; ok {
				return x, domain.ErrEvidence
			}
			s.ID = s.Code + "/" + s.From
			if i, ok := active[s.Code]; ok {
				prev := &x.Stocks[i]
				if prev.ID != s.ID {
					return x, domain.ErrEvidence
				}
				if prev.Name == s.Name && prev.Status == s.Status {
					next[s.Code] = i
					continue
				}
				prev.Until = day.Date
				s.From = day.Date
			} else if day.Date != p.From && s.From < day.Date {
				// A disappearing/reappearing code requires verified lifecycle evidence.
				return x, fmt.Errorf("%s %s: %w", day.Date, s.Code, domain.ErrEvidence)
			}
			next[s.Code] = len(x.Stocks)
			x.Stocks = append(x.Stocks, s)
		}
		if len(next) == 0 {
			return x, domain.ErrEvidence
		}
		for c, i := range active {
			if _, ok := next[c]; !ok {
				x.Stocks[i].Until = day.Date
			}
		}
		active = next
	}
	return x, nil
}

func dayListings(ctx context.Context, tx *sql.Tx, day, hash string) ([]domain.Listing, error) {
	var records []domain.Listing
	if hash != "" {
		var body []byte
		if e := tx.QueryRowContext(ctx, "select stocks from breadth.history_master where day=$1 and hash=$2", day, hash).Scan(&body); e != nil {
			return nil, e
		}
		if e := json.Unmarshal(body, &records); e != nil || digest(records) != hash {
			return nil, domain.ErrEvidence
		}
		return records, nil
	}
	rows, e := tx.QueryContext(ctx, `with master as (select id,row_count,withdrawn from `+sourceSchema+`.daily_revision
 where source='daoshare' and dataset='stock_basic' and trade_date=$1 order by id desc limit 1)
 select r.object_code,coalesce(r.payload->>'name',''),r.payload->>'list_status',
 (r.payload->>'list_date')::date::text,coalesce(nullif(r.payload->>'delist_date','')::date::text,''),row_count
 from master join `+revisionRows+` r on revision_id=id where not withdrawn`, day)
	if e != nil {
		return nil, e
	}

	defer rows.Close()
	var want int
	for rows.Next() {
		var s domain.Listing
		if e = rows.Scan(&s.Code, &s.Name, &s.Status, &s.From, &s.Until, &want); e != nil {
			return nil, e
		}
		records = append(records, s)
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	if len(records) != want {
		return nil, domain.ErrEvidence
	}
	return domain.NormalizeMaster(records)
}
