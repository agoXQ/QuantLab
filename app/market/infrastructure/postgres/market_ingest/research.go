package marketingest

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/lib/pq"
)

type ResearchStock struct {
	Code     string   `json:"stock_code"`
	Name     string   `json:"stock_name"`
	Exchange string   `json:"exchange"`
	Industry string   `json:"industry"`
	AddedAt  *string  `json:"added_at"`
	Rank     int32    `json:"rank"`
	Score    *float64 `json:"score"`
}

type SignalBatch struct {
	StrategyID, VersionID               int64
	TradeDate, FormulaHash, DataVersion string
	UniverseSize                        int32
	UniverseFilter                      map[string]any
	Items                               []ResearchStock
}

var ErrSignalDate = errors.New("screening data version does not cover that session")

const marketPrices = `p.source='daoshare' AND p.dataset='daily' AND
	p.ts_code IN (stock.stock_code||'.SH',stock.stock_code||'.SZ',stock.stock_code||'.BJ')`

func (d Dashboard) AddWatchStocks(ctx context.Context, owner int64, stocks []ResearchStock, fromBrowser bool) (int64, error) {
	data, err := json.Marshal(stocks)
	if err != nil {
		return 0, err
	}
	out, err := d.DB.ExecContext(ctx, `
		INSERT INTO market_research.watch_stock(owner_id,stock_code,stock_name,exchange,industry,added_at)
		SELECT $1,r.stock_code,r.stock_name,r.exchange,r.industry,CASE WHEN $3 THEN r.added_at ELSE now() END
		FROM jsonb_to_recordset($2::jsonb) AS r(stock_code text,stock_name text,exchange text,industry text,added_at timestamptz)
		ON CONFLICT (owner_id,stock_code) DO NOTHING`, owner, string(data), fromBrowser)
	if err != nil {
		return 0, err
	}
	return out.RowsAffected()
}

func (d Dashboard) RemoveWatchStock(ctx context.Context, owner int64, code string) error {
	_, err := d.DB.ExecContext(ctx, `
		DELETE FROM market_research.watch_stock WHERE owner_id=$1 AND stock_code=$2`, owner, code)
	return err
}

func (d Dashboard) Watchlist(ctx context.Context, owner int64, date string, horizon int32) (json.RawMessage, error) {
	return d.query(ctx, snapshotDate+`, positions AS (
		SELECT stock.stock_code,stock.stock_name,stock.exchange,stock.industry,stock.added_at,
			basis.trade_date AS basis_date,basis.close AS basis_price,route.through_date AS return_date,
			CASE
				WHEN stock.added_at IS NULL THEN 'unknown'
				WHEN s.day IS NULL OR a.first_date>s.day THEN 'pending'
				WHEN validation.missing THEN 'unavailable'
				WHEN basis.trade_date IS NULL THEN 'pending'
				WHEN route.bad_rows>0 THEN 'unavailable'
				ELSE 'ready'
			END AS status,
			CASE WHEN basis.trade_date IS NOT NULL AND NOT validation.missing AND route.bad_rows=0
				THEN 100*(exp(coalesce(route.log_return,0))-1) END AS return_pct,
			CASE WHEN basis.trade_date IS NOT NULL AND NOT validation.missing AND route.bad_rows=0
				THEN 100*(exp(greatest(route.max_log_return,0))-1) END AS max_return_pct,
			CASE WHEN basis.trade_date IS NOT NULL AND NOT validation.missing AND route.bad_rows=0
				THEN 100*(exp(least(route.min_log_return,0))-1) END AS min_return_pct,
			CASE WHEN basis.trade_date IS NOT NULL AND NOT validation.missing AND route.bad_rows=0
				THEN route.observed_sessions END AS observed_sessions,
			CASE WHEN NOT validation.missing AND route.bad_rows=0
				THEN 100*(exp(route.horizon_log_return)-1) END AS horizon_return_pct
		FROM market_research.watch_stock stock CROSS JOIN selected s
		CROSS JOIN LATERAL (SELECT (stock.added_at AT TIME ZONE 'Asia/Shanghai')::date
			+ CASE WHEN (stock.added_at AT TIME ZONE 'Asia/Shanghai')::time < '15:00'::time THEN 0 ELSE 1 END AS first_date) a
		LEFT JOIN LATERAL (
			SELECT p.trade_date,p.close FROM market_ingest.daily_price p
			WHERE `+marketPrices+` AND p.trade_date BETWEEN a.first_date AND s.day AND p.close>0
			ORDER BY p.trade_date,p.ts_code LIMIT 1
		) basis ON true
		CROSS JOIN LATERAL (
			SELECT coalesce((SELECT count(*)<>s.day-a.first_date+1 OR bool_or(c.is_open AND o.trade_date IS NULL)
				FROM market_ingest.session c LEFT JOIN market_ingest.market_overview o
					ON o.source=c.source AND o.trade_date=c.trade_date
				WHERE c.source='daoshare' AND c.trade_date BETWEEN a.first_date AND s.day),true) AS missing
		) validation
		CROSS JOIN LATERAL (
			SELECT coalesce(max(trade_date),basis.trade_date) AS through_date,
				sum(daily_return) AS log_return,
				max(running_return) AS max_log_return,min(running_return) AS min_log_return,
				count(daily_return) AS observed_sessions,
				count(*) FILTER (WHERE daily_return IS NULL) AS bad_rows,
				max(running_return) FILTER (WHERE session_no=$3) AS horizon_log_return
			FROM (
				SELECT trade_date,daily_return,row_number() OVER (ORDER BY trade_date,ts_code) AS session_no,
					sum(daily_return) OVER (ORDER BY trade_date,ts_code ROWS UNBOUNDED PRECEDING) AS running_return
				FROM (
					SELECT p.trade_date,p.ts_code,CASE WHEN p.close>0 AND p.pre_close>0 THEN ln(p.close/p.pre_close) END AS daily_return
					FROM market_ingest.daily_price p
					WHERE `+marketPrices+` AND p.trade_date>basis.trade_date AND p.trade_date<=s.day
				) prices
			) history
		) route
		WHERE stock.owner_id=$2
	)
	SELECT jsonb_build_object('date',s.day,'items',coalesce((SELECT jsonb_agg(to_jsonb(p)
		ORDER BY p.added_at DESC NULLS LAST,p.stock_code) FROM positions p),'[]')) FROM selected s`, date, owner, horizon)
}

func (d Dashboard) SaveSignals(ctx context.Context, owner int64, batch SignalBatch) (id int64, created bool, err error) {
	tx, err := d.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, false, err
	}
	defer tx.Rollback()
	// A screen can run against the latest available earlier bars, even when
	// its request date is newer. Do not record such a run as a later signal.
	codes := make([]string, 0, len(batch.Items))
	for _, item := range batch.Items {
		codes = append(codes, item.Code)
	}
	var covered int
	err = tx.QueryRowContext(ctx, `SELECT count(DISTINCT stock_code) FROM public.market_bar
		WHERE stock_code=ANY($1) AND data_version=$2 AND period='day' AND trade_date=$3`,
		pq.Array(codes), batch.DataVersion, batch.TradeDate).Scan(&covered)
	if err != nil {
		return 0, false, err
	}
	if covered != len(codes) {
		return 0, false, ErrSignalDate
	}
	filterMap := batch.UniverseFilter
	if filterMap == nil {
		filterMap = map[string]any{}
	}
	filter, err := json.Marshal(filterMap)
	if err != nil {
		return 0, false, err
	}
	err = tx.QueryRowContext(ctx, `
		INSERT INTO market_research.signal_batch(owner_id,strategy_id,version_id,trade_date,formula_hash,data_version,universe_size,universe_filter)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8)
		ON CONFLICT(owner_id,strategy_id,version_id,trade_date) DO NOTHING RETURNING id`,
		owner, batch.StrategyID, batch.VersionID, batch.TradeDate, batch.FormulaHash, batch.DataVersion, batch.UniverseSize, string(filter)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		err = tx.QueryRowContext(ctx, `SELECT id FROM market_research.signal_batch
			WHERE owner_id=$1 AND strategy_id=$2 AND version_id=$3 AND trade_date=$4`,
			owner, batch.StrategyID, batch.VersionID, batch.TradeDate).Scan(&id)
		return id, false, err
	}
	if err != nil {
		return 0, false, err
	}
	data, err := json.Marshal(batch.Items)
	if err != nil {
		return 0, false, err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO market_research.signal (batch_id,stock_code,stock_name,rank,score)
		SELECT $1,r.stock_code,r.stock_name,r.rank,r.score
		FROM jsonb_to_recordset($2::jsonb) AS r(stock_code text,stock_name text,rank int,score float8)`, id, string(data))
	if err != nil {
		return 0, false, err
	}
	return id, true, tx.Commit()
}

const selectedBatches = `
	SELECT id,version_id,trade_date,saved_at,data_version,formula_hash,universe_size,universe_filter
	FROM market_research.signal_batch
	WHERE owner_id=$1 AND strategy_id=$2 AND ($3=0 OR version_id=$3) AND ($4=0 OR id=$4)
	ORDER BY trade_date DESC,id DESC LIMIT 20`

func (d Dashboard) SignalBatches(ctx context.Context, owner, strategy, version int64) (json.RawMessage, error) {
	return d.query(ctx, `WITH chosen AS (`+selectedBatches+`), batches AS (
		SELECT c.*, (SELECT count(*) FROM market_research.signal WHERE batch_id=c.id) AS item_count FROM chosen c)
		SELECT jsonb_build_object('items',coalesce((SELECT jsonb_agg(to_jsonb(b) ORDER BY b.trade_date DESC,b.id DESC)
		FROM batches b),'[]'))`, owner, strategy, version, 0)
}

func (d Dashboard) SignalResults(ctx context.Context, owner, strategy, version, batch int64) (json.RawMessage, error) {
	return d.query(ctx, `
	WITH chosen AS (`+selectedBatches+`), watermark AS (
		SELECT max(trade_date) AS day FROM market_ingest.market_overview WHERE source='daoshare'
	), entry AS (
		SELECT c.id,c.trade_date,stock.stock_code,stock.stock_name,stock.rank,stock.score,m.day AS as_of,
			e.trade_date AS entry_date,e.open AS open_price,e.close AS entry_close
		FROM chosen c JOIN market_research.signal stock ON stock.batch_id=c.id CROSS JOIN watermark m
		LEFT JOIN LATERAL (SELECT p.trade_date,p.open,p.close FROM market_ingest.daily_price p
			WHERE `+marketPrices+` AND p.trade_date>c.trade_date AND p.trade_date<=m.day AND p.open>0 AND p.close>0
			ORDER BY p.trade_date,p.ts_code LIMIT 1) e ON true
	), observed AS (
		SELECT stock.*,h.horizon,ending.day AS end_date,
			CASE
				WHEN as_of IS NULL OR as_of<=stock.trade_date THEN 'pending'
				WHEN checks.missing THEN 'unavailable'
				WHEN entry_date IS NULL OR ending.day IS NULL THEN 'pending'
				WHEN route.bad_rows>0 THEN 'unavailable'
				ELSE 'ready'
			END AS status,
			CASE WHEN ending.day IS NOT NULL AND NOT checks.missing AND route.bad_rows=0
				THEN 100*(entry_close/open_price*exp(coalesce(route.log_return,0))-1) END AS return_pct
		FROM entry stock CROSS JOIN (VALUES (1),(5),(10),(20)) h(horizon)
		LEFT JOIN LATERAL (
			SELECT trade_date AS day FROM market_ingest.session
			WHERE source='daoshare' AND is_open AND trade_date BETWEEN entry_date AND as_of
			ORDER BY trade_date LIMIT 1 OFFSET (h.horizon-1)
		) ending ON true
		CROSS JOIN LATERAL (
			SELECT (SELECT count(*)<>coalesce(ending.day,as_of)-stock.trade_date OR
				coalesce(bool_or(c.is_open AND o.trade_date IS NULL),false)
				FROM market_ingest.session c LEFT JOIN market_ingest.market_overview o
					ON o.source=c.source AND o.trade_date=c.trade_date
				WHERE c.source='daoshare' AND c.trade_date>stock.trade_date AND c.trade_date<=coalesce(ending.day,as_of)) AS missing
		) checks
		CROSS JOIN LATERAL (
			SELECT sum(ln(p.close/nullif(p.pre_close,0))) FILTER (WHERE p.close>0 AND p.pre_close>0) AS log_return,
				count(*) FILTER (WHERE p.close IS NULL OR p.close<=0 OR p.pre_close IS NULL OR p.pre_close<=0) AS bad_rows
			FROM market_ingest.daily_price p WHERE `+marketPrices+` AND p.trade_date>entry_date AND p.trade_date<=ending.day
		) route
	), stats AS (
		SELECT h.horizon,count(o.id) AS samples,count(o.return_pct) AS evaluated,
			count(*) FILTER (WHERE o.return_pct>0) AS positive,
			count(*) FILTER (WHERE o.status='pending') AS pending,
			count(*) FILTER (WHERE o.status='unavailable') AS unavailable,
			avg(o.return_pct) AS average,percentile_cont(0.5) WITHIN GROUP (ORDER BY o.return_pct) AS median
		FROM (VALUES (1),(5),(10),(20)) h(horizon) LEFT JOIN observed o USING(horizon) GROUP BY h.horizon
	)
	SELECT jsonb_build_object('as_of',(SELECT day FROM watermark),'batch_count',(SELECT count(*) FROM chosen),
		'summary',(SELECT jsonb_agg(to_jsonb(s) ORDER BY s.horizon) FROM stats s),
		'items',coalesce((SELECT jsonb_agg(to_jsonb(o)-'as_of' ORDER BY o.rank,o.horizon) FROM observed o WHERE $4<>0),'[]'))`,
		owner, strategy, version, batch)
}
