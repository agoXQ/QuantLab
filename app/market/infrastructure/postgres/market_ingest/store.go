// Package marketingest stores source-specific observations before publication.
package marketingest

import (
	"context"
	"database/sql"
	"database/sql/driver"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sync"
	"time"
)

//go:embed schema.sql
var schema string

var ErrBudget = errors.New("market source daily request budget exhausted")

type Store struct {
	// The advisory lock pins one PostgreSQL session. Never interleave
	// two transactions or a pending marker on that same connection.
	writer sync.Mutex
	db     *sql.DB
	lock   *sql.Conn
	source string
}

func EnsureDashboardSchema(ctx context.Context, db *sql.DB) error {
	return ensureSchema(ctx, db)
}

type transactionStarter interface {
	BeginTx(context.Context, *sql.TxOptions) (*sql.Tx, error)
}

func ensureSchema(ctx context.Context, db transactionStarter) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(734819211)`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, schema); err != nil {
		return err
	}
	return tx.Commit()
}

func Open(ctx context.Context, db *sql.DB, source string) (*Store, error) {
	s, err := OpenExisting(ctx, db, source)
	if err != nil {
		return nil, err
	}
	if err := ensureSchema(ctx, s.lock); err != nil {
		s.Close()
		return nil, fmt.Errorf("apply market ingestion schema: %w", err)
	}
	return s, nil
}

// OpenExisting acquires the same writer lock without running schema migrations.
func OpenExisting(ctx context.Context, db *sql.DB, source string) (*Store, error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	s := &Store{db: db, lock: conn, source: source}
	var acquired bool
	err = conn.QueryRowContext(ctx, `SELECT pg_try_advisory_lock(734819210)`).Scan(&acquired)
	if err != nil || !acquired {
		conn.Close()
		if err != nil {
			return nil, err
		}
		return nil, errors.New("another market backfill or incremental run is active")
	}
	return s, nil
}

func (s *Store) Close() {
	// Closing a physical connection releases the advisory lock even if the
	// caller's context has already been canceled.
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, err := s.lock.ExecContext(ctx, `SELECT pg_advisory_unlock(734819210)`); err != nil {
		_ = s.lock.Raw(func(any) error { return driver.ErrBadConn })
	}
	_ = s.lock.Close()
}

func (s *Store) Reserve(ctx context.Context, limit int) error {
	return reserveBudget(ctx, s.db, s.source, limit)
}

// ReserveDaoShare shares the loader's daily budget with the canonical
// price synchronization when both jobs use the same proxy account.
func ReserveDaoShare(ctx context.Context, db *sql.DB, limit int) error {
	return reserveBudget(ctx, db, "daoshare", limit)
}

func reserveBudget(ctx context.Context, db *sql.DB, source string, limit int) error {
	if limit <= 0 {
		return ErrBudget
	}
	var count int
	err := db.QueryRowContext(ctx, `
		INSERT INTO market_ingest.request_budget (source, budget_date, calls)
		VALUES ($1, (now() AT TIME ZONE 'Asia/Shanghai')::date, 1)
		ON CONFLICT (source, budget_date) DO UPDATE
		SET calls = market_ingest.request_budget.calls + 1
		WHERE market_ingest.request_budget.calls < $2
		RETURNING calls`, source, limit).Scan(&count)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrBudget
	}
	return err
}

func (s *Store) LastLoadedDates(ctx context.Context, end time.Time) (map[string]time.Time, error) {
	rows, err := s.lock.QueryContext(ctx, `
		SELECT dataset, max(trade_date) FROM market_ingest.batch
		WHERE source=$1 AND trade_date <= $2 AND last_success_at IS NOT NULL GROUP BY dataset`, s.source, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	dates := make(map[string]time.Time)
	for rows.Next() {
		var dataset string
		var date time.Time
		if err := rows.Scan(&dataset, &date); err != nil {
			return nil, err
		}
		dates[dataset] = date
	}
	return dates, rows.Err()
}

func fieldVersion(dataset string) int {
	switch dataset {
	case "daily_basic", "moneyflow_dc":
		return 2
	default:
		return 1
	}
}

// HistoricalAttempts reports completed sessions and sessions whose recent
// failures should cool down while the backfill advances to untried dates.
func (s *Store) HistoricalAttempts(ctx context.Context, dataset string, start, end time.Time) (map[string]string, error) {
	rows, err := s.lock.QueryContext(ctx, `
  SELECT trade_date::text, CASE
    WHEN status='complete' AND field_version >= $5 AND EXISTS (
        SELECT 1 FROM market_ingest.daily_revision r WHERE (r.source,r.dataset,r.trade_date)=(b.source,b.dataset,b.trade_date)
      ) THEN 'complete'
    WHEN status='complete' THEN ''
    WHEN last_attempt_at >= now() - interval '7 days' THEN 'cooldown'
    ELSE 'retry'
  END
  FROM market_ingest.batch b WHERE source=$1 AND dataset=$2 AND trade_date BETWEEN $3 AND $4`,
		s.source, dataset, start, end, fieldVersion(dataset))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	states := make(map[string]string)
	for rows.Next() {
		var date, state string
		if err := rows.Scan(&date, &state); err != nil {
			return nil, err
		}
		states[date] = state
	}
	return states, rows.Err()
}

func (s *Store) CompleteDates(ctx context.Context, dataset string, start, end time.Time) (map[string]bool, error) {
	rows, err := s.lock.QueryContext(ctx, `
		SELECT trade_date FROM market_ingest.batch b
		WHERE source=$1 AND dataset=$2 AND trade_date BETWEEN $3 AND $4 AND status='complete' AND field_version >= $5
		  AND EXISTS (SELECT 1 FROM market_ingest.daily_revision r WHERE (r.source,r.dataset,r.trade_date)=(b.source,b.dataset,b.trade_date))`,
		s.source, dataset, start, end, fieldVersion(dataset))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	dates := make(map[string]bool)
	for rows.Next() {
		var date time.Time
		if err := rows.Scan(&date); err != nil {
			return nil, err
		}
		dates[date.Format(time.DateOnly)] = true
	}
	return dates, rows.Err()
}

const recordBatch = `
	WITH checkpoint AS (INSERT INTO market_ingest.batch
		(source,dataset,trade_date,status,row_count,last_success_at,detail,field_version)
	VALUES ($1,$2,$3,$4,$5,CASE WHEN $4='complete' THEN now() END,$6,$7)
	ON CONFLICT (source,dataset,trade_date) DO UPDATE
	SET status=EXCLUDED.status,
		row_count=CASE WHEN EXCLUDED.status='complete' THEN EXCLUDED.row_count ELSE market_ingest.batch.row_count END,
		attempts=market_ingest.batch.attempts+1, last_attempt_at=now(),
		last_success_at=COALESCE(EXCLUDED.last_success_at,market_ingest.batch.last_success_at),
		detail=EXCLUDED.detail,
		field_version=CASE WHEN EXCLUDED.status='complete' THEN EXCLUDED.field_version ELSE market_ingest.batch.field_version END
	RETURNING source,dataset,trade_date,status,detail,last_attempt_at)
	INSERT INTO market_ingest.daily_attempt(source,dataset,trade_date,status,detail,row_count,attempted_at)
	SELECT source,dataset,trade_date,status,detail,$5,last_attempt_at FROM checkpoint`

// RecordPending leaves any previously committed observations usable and records
// the failed refresh or empty/partial first load for a later retry.
func (s *Store) RecordPending(ctx context.Context, dataset string, date time.Time, status, detail string) error {
	s.writer.Lock()
	defer s.writer.Unlock()
	_, err := s.lock.ExecContext(ctx, recordBatch, s.source, dataset, date, status, 0, detail, 1)
	return err
}

type datasetSQL struct {
	remove string
	insert string
}

var priceSQL = datasetSQL{
	`DELETE FROM market_ingest.daily_price WHERE source=$1 AND dataset=$2 AND trade_date=$3`,
	`INSERT INTO market_ingest.daily_price
	    (source,dataset,trade_date,ts_code,open,high,low,close,pre_close,pct_chg,vol,amount)
	  SELECT $1,$2,$3,r.* FROM jsonb_to_recordset($4::jsonb)
	  AS r(ts_code text,open numeric,high numeric,low numeric,close numeric,pre_close numeric,pct_chg numeric,vol numeric,amount numeric)`,
}

var moneyFlowSQL = datasetSQL{
	`DELETE FROM market_ingest.money_flow WHERE source=$1 AND scope=$2 AND trade_date=$3`,
	`INSERT INTO market_ingest.money_flow(source,scope,trade_date,code,name,category,pct_change,
   net_amount,net_amount_rate,super_large_net,large_net,medium_net,small_net)
  SELECT $1,$2,$3,coalesce(ts_code,''),name,content_type,pct_change,
   CASE WHEN $2='moneyflow_dc' THEN net_amount*10000 ELSE net_amount END,
   net_amount_rate,
   buy_elg_amount * CASE WHEN $2='moneyflow_dc' THEN 10000 ELSE 1 END,
   buy_lg_amount * CASE WHEN $2='moneyflow_dc' THEN 10000 ELSE 1 END,
   buy_md_amount * CASE WHEN $2='moneyflow_dc' THEN 10000 ELSE 1 END,
   buy_sm_amount * CASE WHEN $2='moneyflow_dc' THEN 10000 ELSE 1 END
  FROM jsonb_to_recordset($4::jsonb) r(ts_code text,name text,content_type text,pct_change numeric,
   net_amount numeric,net_amount_rate numeric,buy_elg_amount numeric,buy_lg_amount numeric,
   buy_md_amount numeric,buy_sm_amount numeric)`,
}

var datasets = map[string]datasetSQL{
	"moneyflow_mkt_dc": moneyFlowSQL,
	"moneyflow_ind_dc": moneyFlowSQL,
	"moneyflow_dc":     moneyFlowSQL,
	"daily":            priceSQL,
	"index_daily":      priceSQL,
	"fund_daily":       priceSQL,
	"bak_daily": {
		`DELETE FROM market_ingest.stock_trade_direction WHERE source=$1 AND $2='bak_daily' AND trade_date=$3`,
		`INSERT INTO market_ingest.stock_trade_direction(source,trade_date,ts_code,inner_volume,outer_volume)
		  SELECT $1,$3,r.ts_code,r.selling*100,r.buying*100
		  FROM jsonb_to_recordset($4::jsonb) AS r(ts_code text,selling numeric,buying numeric)
		  WHERE $2='bak_daily'`,
	},
	"daily_basic": {
		`DELETE FROM market_ingest.stock_daily_metric WHERE source=$1 AND $2='daily_basic' AND trade_date=$3`,
		`INSERT INTO market_ingest.stock_daily_metric
		    (source,trade_date,ts_code,turnover_rate,pe,pe_ttm,pb,ps,ps_ttm,dv_ratio,total_mv,circ_mv,volume_ratio,turnover_rate_f,total_share,float_share,free_share,dv_ttm)
		  SELECT $1,$3,r.* FROM jsonb_to_recordset($4::jsonb)
		  AS r(ts_code text,turnover_rate numeric,pe numeric,pe_ttm numeric,pb numeric,ps numeric,ps_ttm numeric,dv_ratio numeric,total_mv numeric,circ_mv numeric,
		       volume_ratio numeric,turnover_rate_f numeric,total_share numeric,float_share numeric,free_share numeric,dv_ttm numeric)
		  WHERE $2='daily_basic'`,
	},
	"stk_limit": {
		`DELETE FROM market_ingest.stock_price_limit WHERE source=$1 AND $2='stk_limit' AND trade_date=$3`,
		`INSERT INTO market_ingest.stock_price_limit
		  SELECT $1,$3,r.* FROM jsonb_to_recordset($4::jsonb)
		  AS r(ts_code text,up_limit numeric,down_limit numeric) WHERE $2='stk_limit'`,
	},
	"stock_st": {
		`DELETE FROM market_ingest.stock_st WHERE source=$1 AND $2='stock_st' AND trade_date=$3`,
		`INSERT INTO market_ingest.stock_st
		  SELECT $1,$3,r.* FROM jsonb_to_recordset($4::jsonb)
		  AS r(ts_code text,name text) WHERE $2='stock_st'`,
	},
	"suspend_d": {
		`DELETE FROM market_ingest.stock_suspension WHERE source=$1 AND $2='suspend_d' AND trade_date=$3`,
		`INSERT INTO market_ingest.stock_suspension
		  SELECT $1,$3,r.ts_code,r.suspend_type,coalesce(r.suspend_timing,'')
		  FROM jsonb_to_recordset($4::jsonb)
		  AS r(ts_code text,suspend_type text,suspend_timing text) WHERE $2='suspend_d'`,
	},
	"etf_share_size": {
		`DELETE FROM market_ingest.etf_daily_share WHERE source=$1 AND $2='etf_share_size' AND trade_date=$3`,
		`INSERT INTO market_ingest.etf_daily_share
		    (source,trade_date,ts_code,etf_name,exchange,total_share,total_size,nav,close)
		  SELECT $1,$3,r.* FROM jsonb_to_recordset($4::jsonb)
		  AS r(ts_code text,etf_name text,exchange text,total_share numeric,total_size numeric,nav numeric,close numeric)
		  WHERE $2='etf_share_size'`,
	},
	"dc_daily": {
		`DELETE FROM market_ingest.sector_daily WHERE source=$1 AND trade_date=$3 AND $2='dc_daily'`,
		`INSERT INTO market_ingest.sector_daily
		  SELECT $1,$3,r.* FROM jsonb_to_recordset($4::jsonb)
		  AS r(ts_code text,close numeric,pct_change numeric,amount numeric,category text) WHERE $2='dc_daily'`,
	},
	"dc_index": {
		`DELETE FROM market_ingest.sector_label WHERE source=$1 AND trade_date=$3 AND $2='dc_index'`,
		`INSERT INTO market_ingest.sector_label
		  SELECT $1,$3,r.* FROM jsonb_to_recordset($4::jsonb)
		  AS r(ts_code text,name text,idx_type text,up_num integer,down_num integer) WHERE $2='dc_index'`,
	},
	"dc_member": {
		`DELETE FROM market_ingest.sector_member WHERE source=$1 AND trade_date=$3 AND $2='dc_member'`,
		`INSERT INTO market_ingest.sector_member
		  SELECT $1,$3,r.* FROM jsonb_to_recordset($4::jsonb)
		  AS r(ts_code text,con_code text,name text) WHERE $2='dc_member'`,
	},
}

// Save atomically replaces a complete day, including rows deleted upstream.
func (s *Store) Save(ctx context.Context, dataset string, date time.Time, rows []map[string]any) error {
	return s.saveDaily(ctx, dataset, date, nil, rows)
}

// SaveWithVisibility is for callers with independent publication-time evidence.
// Ordinary observations use the captured time through Save.
func (s *Store) SaveWithVisibility(ctx context.Context, dataset string, date, visibleAt time.Time, rows []map[string]any) error {
	if visibleAt.IsZero() {
		return errors.New("visibility evidence is required")
	}
	visibleAt = visibleAt.UTC().Truncate(time.Microsecond)
	return s.saveDaily(ctx, dataset, date, &visibleAt, rows)
}

func (s *Store) saveDaily(ctx context.Context, dataset string, date time.Time, visibleAt *time.Time, rows []map[string]any) error {
	if dataset == ShanghaiClose || dataset == CSI300Close {
		if s.source != DailySource || len(rows) != 1 || visibleAt == nil || visibleAt.Before(DecisionCutoff(date, nil, false)) || len(rows[0]) != 3 || rows[0]["ts_code"] != dataset[len(BaoClose)+1:] {
			return errors.New("invalid single close projection")
		}
		price, _ := rows[0]["close"].(float64)
		hash, _ := rows[0]["digest"].(string)
		digest, e := hex.DecodeString(hash)
		if e != nil || len(digest) != 32 || !(price > 0) || math.IsInf(price, 0) {
			return errors.New("invalid close evidence")
		}
	}
	if dataset == BaoClose {
		if err := validateBao(s.source, date, visibleAt, rows); err != nil {
			return err
		}
	}
	statements, projection := datasets[dataset]
	if (!projection && !hasRawBlockDataset(dataset) && !isCompanyDataset(dataset)) || (len(rows) == 0 && dataset != "suspend_d" && dataset != "dividend" && dataset != "dividend_v2") {
		return errors.New("cannot commit an unknown or empty dataset")
	}
	if rows == nil {
		rows = []map[string]any{}
	}
	data, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	s.writer.Lock()
	defer s.writer.Unlock()
	tx, err := s.lock.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if projection {
		if _, err := tx.ExecContext(ctx, statements.remove, s.source, dataset, date); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, statements.insert, s.source, dataset, date, string(data)); err != nil {
			return err
		}
	}
	if dataset == "daily" {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO market_ingest.market_overview
			SELECT source,trade_date,count(*),count(*) FILTER (WHERE pct_chg>0),
				count(*) FILTER (WHERE pct_chg<0),count(*) FILTER (WHERE pct_chg=0),
				count(*) FILTER (WHERE pct_chg IS NULL),sum(amount)*1000
			FROM market_ingest.daily_price WHERE source=$1 AND dataset='daily' AND trade_date=$2
			GROUP BY source,trade_date ON CONFLICT (source,trade_date) DO UPDATE SET
				stock_count=EXCLUDED.stock_count,up_count=EXCLUDED.up_count,down_count=EXCLUDED.down_count,
				flat_count=EXCLUDED.flat_count,unclassified_count=EXCLUDED.unclassified_count,amount_yuan=EXCLUDED.amount_yuan`, s.source, date); err != nil {
			return err
		}
	}
	if err := publishDailyRevision(ctx, tx, s.source, dataset, date, visibleAt, rows, false); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, recordBatch, s.source, dataset, date, "complete", len(rows), "", fieldVersion(dataset)); err != nil {
		return err
	}
	return tx.Commit()
}

// SaveReferences upserts the current catalogue while retaining instruments
// present in an earlier catalogue but absent from a subsequent response.
func (s *Store) SaveReferences(ctx context.Context, dataset string, rows []map[string]any) error {
	if len(rows) == 0 {
		return errors.New("cannot commit an empty reference catalogue")
	}
	data, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	s.writer.Lock()
	defer s.writer.Unlock()
	tx, err := s.lock.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `
		INSERT INTO market_ingest.security_reference(source,dataset,ts_code,name,exchange,list_date,list_status,index_code,index_name)
		SELECT $1,$2,r.* FROM jsonb_to_recordset($3::jsonb)
		AS r(ts_code text,name text,exchange text,list_date date,list_status text,index_code text,index_name text)
		ON CONFLICT (source,dataset,ts_code,list_status) DO UPDATE SET
			name=EXCLUDED.name, exchange=EXCLUDED.exchange, list_date=EXCLUDED.list_date,
			index_code=EXCLUDED.index_code, index_name=EXCLUDED.index_name, refreshed_at=now()`, s.source, dataset, string(data))
	if err != nil {
		return err
	}
	if dataset == "stock_basic" {
		var date time.Time
		if err := tx.QueryRowContext(ctx, `SELECT (clock_timestamp() AT TIME ZONE 'Asia/Shanghai')::date`).Scan(&date); err != nil {
			return err
		}
		if err := publishDailyRevision(ctx, tx, s.source, dataset, date, nil, rows, false); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, recordBatch, s.source, dataset, date, "complete", len(rows), "", fieldVersion(dataset)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) SaveCalendar(ctx context.Context, start, end time.Time, openDays []time.Time) error {
	open := make(map[time.Time]bool, len(openDays))
	for _, day := range openDays {
		open[day] = true
	}
	type session struct {
		Date   string `json:"trade_date"`
		IsOpen bool   `json:"is_open"`
	}
	var sessions []session
	for day := start; !day.After(end); day = day.AddDate(0, 0, 1) {
		sessions = append(sessions, session{day.Format(time.DateOnly), open[day]})
	}
	data, err := json.Marshal(sessions)
	if err != nil {
		return err
	}
	s.writer.Lock()
	defer s.writer.Unlock()
	tx, err := s.lock.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `
		INSERT INTO market_ingest.session (source,trade_date,is_open)
		SELECT $1,r.trade_date,r.is_open FROM jsonb_to_recordset($2::jsonb) AS r(trade_date date,is_open boolean)
		ON CONFLICT (source,trade_date) DO UPDATE SET is_open=EXCLUDED.is_open`, s.source, string(data))
	if err != nil {
		return err
	}
	if err := publishCalendar(ctx, tx, s.source, data); err != nil {
		return err
	}
	return tx.Commit()
}
