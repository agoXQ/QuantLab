package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"
	"unsafe"

	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
	"github.com/lib/pq"
)

// The zero-row reference resolves and locks the same relation for the lifetime
// of this read-only snapshot. Only bounded column types and a usable index
// prefix qualify. Views, inherited relations and partial indexes fall back.
const coverageProof = dailyProof + `
 SELECT ok
 AND current_setting('transaction_isolation') IN ('repeatable read','serializable')
 AND current_setting('transaction_read_only')='on'
 AND current_setting('server_encoding')='UTF8'
 AND current_setting('client_encoding')='UTF8'
 AND NOT EXISTS (SELECT stock_code FROM market_bar LIMIT 0)
 AND (SELECT count(*) FROM pg_catalog.pg_attribute a
     WHERE a.attrelid='market_bar'::regclass AND NOT a.attisdropped AND (
         (a.attname IN ('open_price','high_price','low_price','close_price','amount','adj_factor')
          AND a.atttypid='numeric'::regtype AND a.atttypmod>=4
          AND (a.atttypmod-4)>>16 BETWEEN 1 AND 20
          AND ((a.atttypmod-4)&65535) BETWEEN 0 AND ((a.atttypmod-4)>>16))
         OR (a.attname='volume' AND a.atttypid='bigint'::regtype)
         OR (a.attname IN ('stock_code','period','data_version') AND a.atttypid='varchar'::regtype
          AND a.atttypmod BETWEEN 5 AND 36 AND a.attcollation='pg_catalog."default"'::regcollation)
     ))=10
 AND EXISTS (
     SELECT FROM pg_catalog.pg_index i
     JOIN pg_catalog.pg_class c ON c.oid=i.indexrelid
     JOIN pg_catalog.pg_am am ON am.oid=c.relam AND am.amname='btree'
     JOIN pg_catalog.pg_attribute s ON s.attrelid=i.indrelid AND s.attnum=i.indkey[0]
     JOIN pg_catalog.pg_attribute d ON d.attrelid=i.indrelid AND d.attnum=i.indkey[1]
     JOIN pg_catalog.pg_opclass os ON os.oid=i.indclass[0] AND os.opcdefault
     JOIN pg_catalog.pg_opclass od ON od.oid=i.indclass[1] AND od.opcdefault
     WHERE i.indrelid='market_bar'::regclass AND i.indnkeyatts>=2
       AND i.indisvalid AND i.indisready AND i.indpred IS NULL AND i.indexprs IS NULL
       AND s.attname='stock_code' AND d.attname='trade_date' AND i.indcollation[0]=s.attcollation
 ) FROM eligible`

// At most 6*23 bytes for signed decimal text (including the leading zero
// at scale 20), 20 for bigint, 11 for day number, 10 for adj_factor,
// two flags and 10 delimiters (pipes, commas, closing paren, separator).
const coveragePackedWidth = 192

func coverageBatchSize(days int) int {
	if days < 1 {
		return 0
	}
	return min(128, 262144/days, (32<<20)/coveragePackedWidth/days)
}

type coveragePlan struct {
	ordered []string
	meta    []coverageMeta
	size    int
	path    string
	raw     *coverageWorkspace
}

func (f *coverageFold) plan(ctx context.Context, tx *sql.Tx) (coveragePlan, error) {
	codes := f.q.Codes
	old := coveragePlan{ordered: codes, size: len(codes), path: "legacy"}
	if f.sink == nil || len(codes) < 1000 || replaymetrics.Disabled(ctx, "packed") {
		return old, nil
	}
	start, e1 := time.Parse(time.DateOnly, f.out.WarmupStart)
	end, e2 := time.Parse(time.DateOnly, f.q.End)
	n := int((end.Unix()-start.Unix())/86400) + 1
	size := coverageBatchSize(n)
	if e1 != nil || e2 != nil || size == 0 {
		replaymetrics.Add(ctx, "source_reject_span", 1)
		return old, nil
	}
	var eligible bool
	replaymetrics.Add(ctx, "source_proof_queries", 1)
	if err := tx.QueryRowContext(ctx, coverageProof).Scan(&eligible); err != nil {
		return old, err
	}
	if !eligible {
		replaymetrics.Add(ctx, "source_reject_schema", 1)
		return old, nil
	}
	ordered, meta, err := readCoverageMeta(ctx, tx, codes)
	if err != nil {
		return old, err
	}
	if len(meta) != len(codes) {
		replaymetrics.Add(ctx, "source_reject_pool", 1)
		return old, nil
	}
	plan := coveragePlan{ordered: ordered, meta: meta, size: size, path: "packed"}
	if replaymetrics.Trial(ctx, "raw") {
		plan.raw = acquireCoverageWorkspace(ctx, int(start.Unix()/86400)-10957, n, coverageGroupLimit)
		if plan.raw == nil {
			replaymetrics.Add(ctx, "source_reject_budget", 1)
		} else {
			plan.path, plan.size = "raw", plan.raw.size
		}
	}
	return plan, nil
}

func readCoverageMeta(ctx context.Context, tx *sql.Tx, codes []string) ([]string, []coverageMeta, error) {
	pending := make(map[string]bool, len(codes))
	for _, code := range codes {
		if pending[code] {
			return nil, nil, nil
		}
		pending[code] = true
	}
	replaymetrics.Add(ctx, "metadata_queries", 1)
	rows, err := tx.QueryContext(ctx, coveragePool+" SELECT * FROM pool ORDER BY code", pq.Array(codes))
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	meta := make([]coverageMeta, 0, len(codes))
	ordered := make([]string, 0, len(codes))
	content := int64(0)
	valid := true
	for rows.Next() {
		var p coverageMeta
		if err = rows.Scan(&p.code, &p.known, &p.first, &p.last, &p.prefix, &p.suffix); err != nil {
			return nil, nil, err
		}
		// A legacy security table can return duplicate metadata. Do not
		// silently deduplicate or allow an invalid result to grow the slice.
		if !pending[p.code] {
			valid = false
			continue
		}
		delete(pending, p.code)
		content += int64(p.fieldSize())
		meta = append(meta, p)
		ordered = append(ordered, p.code)
	}
	if err = rows.Err(); err != nil {
		return nil, nil, err
	}
	if err = rows.Close(); err != nil {
		return nil, nil, err
	}
	if !valid || len(pending) != 0 {
		return nil, nil, nil
	}
	replaymetrics.Add(ctx, "metadata_field_bytes", content)
	replaymetrics.Max(ctx, "metadata_payload_bytes", content+int64(cap(meta))*int64(unsafe.Sizeof(coverageMeta{})+unsafe.Sizeof("")))
	return ordered, meta, nil
}

// The aggregate can only see codes of this segment. Ordering applies to at
// most 128 packed results. The left join explicitly emits absent stocks.
// Only proven numeric and bigint fields are unquoted in record output.
// Use the same type printers without constructing and slicing a record per
// bar. Each delimiter remains even when concat skips a NULL field.
const coveragePackedSQL = `
 WITH bars AS (
 SELECT b.stock_code,coalesce(string_agg(pg_catalog.concat(
 b.trade_date-date '2000-01-01','|',` + coverageReason + `,'|',` + coverageZeroVolume + `,` + coverageNullAmount + `,
 b.open_price,',',b.high_price,',',b.low_price,',',b.close_price,',',
 b.volume,',',b.amount,',',b.adj_factor,')'),';'),'') AS data
 FROM market_bar b WHERE b.trade_date BETWEEN $2::date AND $3::date
 AND b.period='day' AND b.data_version=$4 AND b.stock_code=ANY($1::text[])
 GROUP BY b.stock_code
 )
 SELECT p.code,coalesce(bars.data,'') FROM unnest($1::text[]) AS p(code)
 LEFT JOIN bars ON bars.stock_code=p.code ORDER BY p.code`

func (f *coverageFold) queryBatch(ctx context.Context, tx *sql.Tx, query string, codes []string) (*sql.Rows, error) {
	return tx.QueryContext(ctx, query, pq.Array(codes), f.out.WarmupStart, f.q.End, f.q.DataVersion,
		slices.Contains(f.q.Required, "adjustment"), slices.Contains(f.q.Required, "amount"))
}

func (f *coverageFold) readPacked(ctx context.Context, tx *sql.Tx, codes []string, meta []coverageMeta) error {
	rows, err := f.queryBatch(ctx, tx, coveragePackedSQL, codes)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var code, packed string
		if err = rows.Scan(&code, &packed); err != nil {
			return err
		}
		if len(meta) == 0 || code != meta[0].code {
			return fmt.Errorf("unexpected coverage security")
		}
		f.fieldBytes += int64(len(code) + len(packed))
		if err = f.consume(ctx, meta[0], packed); err != nil {
			return err
		}
		meta = meta[1:]
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if err = rows.Close(); err != nil {
		return err
	}
	if len(meta) != 0 {
		return fmt.Errorf("incomplete coverage batch")
	}
	return nil
}

// Do not compile the same short aggregate for every consecutive segment.
// Only borrow the caller's setting inside this transaction. A rollback also
// resets SET LOCAL if the transaction itself is no longer usable.
func (p coveragePlan) scopedPacking(ctx context.Context, tx *sql.Tx) (func() error, error) {
	if p.path != "packed" {
		return nil, nil
	}
	replaymetrics.Add(ctx, "source_plan_queries", 1)
	var setting string
	err := tx.QueryRowContext(ctx, `SELECT pg_catalog.set_config('jit','off',true)
 WHERE pg_catalog.current_setting('jit',true)='on'`).Scan(&setting)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	replaymetrics.Add(ctx, "source_jit_suspended", 1)
	return func() error {
		// Cancellation of just this item need not abort a shared source view.
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		replaymetrics.Add(ctx, "source_plan_queries", 1)
		if _, err := tx.ExecContext(cleanup, "SET LOCAL jit=on"); err != nil {
			return err
		}
		replaymetrics.Add(ctx, "source_jit_restored", 1)
		return nil
	}, nil
}

func (f *coverageFold) read(ctx context.Context, tx *sql.Tx, preview, strict bool) error {
	p, err := f.plan(ctx, tx)
	if err != nil {
		return err
	}
	if p.raw != nil {
		defer p.raw.release(ctx)
	}
	restore, err := p.scopedPacking(ctx, tx)
	if err != nil {
		return err
	}
	mode := "research"
	if strict {
		mode = "strict"
	}
	trace := replaymetrics.BeginRead(ctx, replaymetrics.ReadSpec{Requested: f.q.Codes, Ordered: p.ordered, Path: p.path, Start: f.out.WarmupStart, End: f.q.End, Version: f.q.DataVersion, Mode: mode})
	err = f.consumePlan(ctx, tx, preview, p, trace)
	if restore != nil {
		if cleanupErr := restore(); cleanupErr != nil {
			return errors.Join(err, cleanupErr)
		}
	}
	if err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	trace.Complete()
	return nil
}

func (f *coverageFold) consumePlan(ctx context.Context, tx *sql.Tx, preview bool, p coveragePlan, trace *replaymetrics.ReadTrace) error {
	var err error
	replaymetrics.Add(ctx, "source_scans", 1)
	for i := 0; i < len(p.ordered); i += p.size {
		j := min(i+p.size, len(p.ordered))
		codes := p.ordered[i:j]
		r, b, c := f.sourceRows, f.fieldBytes, f.sourceBytes
		trace.StartBatch(codes)
		if p.meta == nil {
			err = f.readLegacy(ctx, tx, codes, preview)
		} else if p.raw != nil {
			err = f.readRaw(ctx, tx, codes, p.meta[i:j], p.raw)
		} else {
			err = f.readPacked(ctx, tx, codes, p.meta[i:j])
		}
		if err == nil {
			err = ctx.Err()
		}
		trace.EndBatch(f.sourceRows-r, f.fieldBytes-b, f.sourceBytes-c, err)
		if err != nil {
			replaymetrics.Add(ctx, "source_batch_failures", 1)
			return err
		}
	}

	return nil
}
