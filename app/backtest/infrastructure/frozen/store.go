// Package frozen stores immutable replay inputs in the backtest database.
// Only the preview transaction is allowed to read the market database.
package frozen

import (
	"bytes"
	"compress/zlib"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/gob"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	app "github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	j "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	m "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
	"github.com/lib/pq"
)

type Store struct{ DB *sql.DB }

var (
	missing = errors.New("INPUT_SNAPSHOT_UNAVAILABLE")
	corrupt = errors.New("INPUT_INTEGRITY_FAILED")
	changed = errors.New("INPUT_SNAPSHOT_CHANGED")
)

type discrepancy struct {
	error
	field            string
	start, end       time.Time
	expected, actual string
}

func (d discrepancy) Unwrap() error { return d.error }
func (d discrepancy) Difference() (string, string, string, string, string, int64) {
	return d.field, d.start.Format(time.DateOnly), d.end.Format(time.DateOnly), d.expected, d.actual, 1
}

type part struct {
	Start, End time.Time
	Digest     string
}
type manifest struct {
	RuleProof bool `json:",omitempty"`
	Proof     string
	Coverage  string `json:",omitempty"`
	Days      []time.Time
	Parts     []part
}
type snapshotSource interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}
type reader struct {
	window   windowState
	universe [sha256.Size]byte
	source   snapshotSource
	manifest
	version     string
	pinned      string
	verifyPhase string
	hashing     digestSupport
}

func digest(b []byte) string { return fmt.Sprintf("sha256:%x", sha256.Sum256(b)) }
func proof(job *j.BacktestJob) (string, error) {
	return inputProof(job, true)
}
func inputProof(job *j.BacktestJob, includeRules bool) (string, error) {
	c := job.Config
	values := []any{2, job.UserID, job.Universe, job.Range, job.DataVersion, job.DailySnapshotID, job.AccountSnapshotID, job.IndicatorRevision, c.Adjustment, c.CoverageDigest, c.DependencyDigest, c.WarmupStart, c.LookbackBars, c.Sample, c.Sessions, c.ReplayData}
	// Keep the legacy digest byte-for-byte identical for historical runs.
	if c.SettlementVersion != "" {
		values = append(values, c.SettlementVersion, job.InitialCapital, c.MaxPositionCount, c.CommissionRate, c.MinCommission, c.SlippageRate, c.StampDutyMode, c.StampDutyVersion, c.StampDutyRate, c.RebalanceFrequency, c.ExecutionMode, c.DecisionPolicy)
	}
	if c.FilterMode != "" || c.FilterStart != "" {
		values = append(values, c.FilterMode, c.FilterStart, c.FilterBars)
	}
	if c.BacktestExclusion != nil {
		values = append(values, c.BacktestExclusion)
	}
	if includeRules {
		values = append(values, job.FormulaProfile, job.Formula, c.BuyRule, c.SellRule, c.RiskRule, c.PositionRule, c.RankingRule, c.RebalanceRule, c.TradingPlan)
	}
	b, e := json.Marshal(values)
	return digest(b), e
}

func readError(e error) error {
	if errors.Is(e, sql.ErrNoRows) {
		return missing
	}
	return fmt.Errorf("MARKET_DATA_READ_FAILED: %w", e)
}

func (s Store) Capture(ctx context.Context, src, dst *sql.Tx, job *j.BacktestJob, id string) error {
	budget, e := admission(ctx, dst)
	if e != nil {
		return e
	}
	first, e := vo.ParseDate(job.Config.WarmupStart)
	if e != nil || first.After(job.Range.Start) || job.Config.CoverageDigest == "" || len(job.Universe) == 0 {
		return missing
	}
	days, e := readDays(ctx, src, job)
	if e != nil {
		return e
	}
	var parts []part
	for start := first; !start.After(job.Range.End); {
		end := start.AddDate(0, 0, 30)
		if end.After(job.Range.End) {
			end = job.Range.End
		}
		payload, e := block(ctx, src, job, start, end)
		if e != nil {
			return e
		}
		key := digest(payload)
		if e = budget.put(ctx, dst, key, func() ([]byte, error) { return payload, nil }); e != nil {
			return e
		}
		parts = append(parts, part{start, end, key})
		start = end.AddDate(0, 0, 1)
	}
	return publishManifest(ctx, dst, job, id, days, parts)
}

type byteBudget struct {
	limit, used int64
	hashing     digestSupport
}

func admission(ctx context.Context, dst *sql.Tx) (*byteBudget, error) {
	var limit, used int64
	if raw := os.Getenv("QL_REPLAY_MAX_BYTES"); raw != "" {
		n, e := strconv.ParseInt(raw, 10, 64)
		if e != nil || n <= 0 {
			return nil, errors.New("invalid QL_REPLAY_MAX_BYTES")
		}
		limit = n
		// Serialize budget admission only for capped deployments. The target
		// transaction uses READ COMMITTED, separate from the source snapshot.
		if _, e = dst.ExecContext(ctx, "SELECT pg_advisory_xact_lock(21017,1)"); e != nil {
			return nil, e
		}
		if e = dst.QueryRowContext(ctx, "SELECT coalesce(sum(octet_length(payload)),0) FROM replay_block").Scan(&used); e != nil {
			return nil, e
		}
	}

	return &byteBudget{limit: limit, used: used}, nil
}

// put only loads and sends a staged payload if the database doesn't own it.
// An earlier publisher could have rolled back, or raced with the collector.
func (b *byteBudget) put(ctx context.Context, dst *sql.Tx, key string, load func() ([]byte, error)) error {
	hashOnly, err := b.hashing.enabled(ctx, dst)
	if err != nil {
		return err
	}
	query := "SELECT payload FROM replay_block WHERE digest=$1 FOR KEY SHARE"
	if hashOnly {
		query = "SELECT pg_catalog.sha256(payload) FROM replay_block WHERE digest=$1 FOR KEY SHARE"
	}
	read := func() error {
		var stored []byte
		err := dst.QueryRowContext(ctx, query, key).Scan(&stored)
		observeRead(ctx, "publish", hashOnly, stored, err)
		if err != nil {
			return err
		}
		if actual := checkedDigest(stored, hashOnly); actual == "" || actual != key {
			return corrupt
		}
		return nil
	}
	if err := read(); err != sql.ErrNoRows {
		if err == nil && b.limit > 0 && b.used > b.limit {
			return errors.New("REPLAY_CAPACITY_EXCEEDED")
		}
		return err
	}
	payload, err := load()
	if err != nil {
		return err
	}
	res, err := dst.ExecContext(ctx, "INSERT INTO replay_block(digest,payload) VALUES($1,$2) ON CONFLICT DO NOTHING", key, payload)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	added := n * int64(len(payload))
	b.used += added
	replaymetrics.Add(ctx, "block_bytes", added)
	if b.limit > 0 && b.used > b.limit {
		return errors.New("REPLAY_CAPACITY_EXCEEDED")
	}
	return read()
}

func readDays(ctx context.Context, src *sql.Tx, job *j.BacktestJob) ([]time.Time, error) {
	var days []time.Time
	rows, e := src.QueryContext(ctx, "SELECT trade_date FROM trading_calendar WHERE is_open AND trade_date BETWEEN $1 AND $2 ORDER BY trade_date", job.Range.Start, job.Range.End)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	for rows.Next() {
		var d time.Time
		if e = rows.Scan(&d); e != nil {
			return nil, e
		}
		days = append(days, d)
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	if len(days) == 0 {
		return nil, missing
	}
	return days, nil
}

func publishManifest(ctx context.Context, dst *sql.Tx, job *j.BacktestJob, id string, days []time.Time, parts []part) error {
	proofID, e := proof(job)
	if e != nil {
		return e
	}
	a := manifest{RuleProof: true, Days: days, Parts: parts, Proof: proofID, Coverage: digest([]byte(job.Config.CoverageDigest))}
	raw, e := json.Marshal(a)
	if e != nil {
		return e
	}
	key := digest(raw)
	if _, e = dst.ExecContext(ctx, "INSERT INTO replay_manifest(snapshot_id,owner_id,manifest) VALUES($1,$2,$3) ON CONFLICT DO NOTHING", key, job.UserID, raw); e != nil {
		return e
	}
	var existing []byte
	if e = dst.QueryRowContext(ctx, "SELECT manifest FROM replay_manifest WHERE snapshot_id=$1 AND owner_id=$2 AND state='ready' FOR KEY SHARE", key, job.UserID).Scan(&existing); e != nil {
		return e
	}
	if digest(existing) != key {
		return corrupt
	}
	for _, p := range a.Parts {
		if _, e = dst.ExecContext(ctx, "INSERT INTO replay_part(snapshot_id,digest) VALUES($1,$2) ON CONFLICT DO NOTHING", key, p.Digest); e != nil {
			return e
		}
	}
	if _, e = dst.ExecContext(ctx, "INSERT INTO replay_ref(kind,subject_id,snapshot_id) VALUES('preview',$1,$2)", id, key); e != nil {
		return e
	}
	job.Config.SnapshotID = key
	job.Config.SnapshotFormat = 2
	return nil
}

func block(ctx context.Context, src *sql.Tx, job *j.BacktestJob, start, end time.Time) ([]byte, error) {
	replaymetrics.Add(ctx, "source_scans", 1)
	rows, e := src.QueryContext(ctx, `SELECT stock_code,trade_date,open_price,high_price,low_price,close_price,volume,coalesce(amount,0)
 FROM market_bar WHERE stock_code=ANY($1) AND trade_date BETWEEN $2 AND $3 AND period='day' AND data_version=$4 ORDER BY stock_code,trade_date`, pq.Array(job.Universe), start, end, job.DataVersion)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	bars := map[string][]m.Bar{}
	for rows.Next() {
		var b m.Bar
		if e = rows.Scan(&b.StockCode, &b.TradeDate, &b.Open, &b.High, &b.Low, &b.Close, &b.Volume, &b.Amount); e != nil {
			return nil, e
		}
		bars[b.StockCode] = append(bars[b.StockCode], b)
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	return encodeBlock(ctx, job, start, end, bars)
}

func encodeBlock(ctx context.Context, job *j.BacktestJob, start, end time.Time, bars map[string][]m.Bar) ([]byte, error) {
	if e := app.ApplySessions(bars, job.Config.Sessions, job.Universe, start, end); e != nil {
		return nil, e
	}
	var buf bytes.Buffer
	z, e := zlib.NewWriterLevel(&buf, zlib.BestSpeed)
	if e != nil {
		return nil, e
	}
	enc := gob.NewEncoder(z)
	for _, code := range job.Universe {
		if e = enc.Encode(bars[code]); e != nil {
			return nil, e
		}
	}
	if e = z.Close(); e != nil {
		return nil, e
	}
	replaymetrics.Add(ctx, "blocks", 1)
	replaymetrics.Add(ctx, "compressions", 1)
	return buf.Bytes(), nil
}

func (s Store) open(ctx context.Context, job *j.BacktestJob) (*reader, error) {
	if s.DB == nil {
		return nil, missing
	}
	return openSnapshot(ctx, s.DB, job)
}

func openSnapshot(ctx context.Context, source snapshotSource, job *j.BacktestJob) (*reader, error) {
	if job.Config.SnapshotFormat != 2 || job.Config.SnapshotID == "" || job.ReplayMigration != nil {
		return nil, missing
	}
	var raw []byte
	if e := source.QueryRowContext(ctx, "SELECT manifest FROM replay_manifest WHERE snapshot_id=$1 AND owner_id=$2 AND state='ready'", job.Config.SnapshotID, job.UserID).Scan(&raw); e != nil {
		return nil, readError(e)
	}
	r := &reader{source: source, version: job.DataVersion}
	if digest(raw) != job.Config.SnapshotID || json.Unmarshal(raw, &r.manifest) != nil || len(r.Parts) == 0 {
		return nil, corrupt
	}
	h, e := inputProof(job, r.RuleProof)
	if e != nil {
		return nil, changed
	}
	if h != r.Proof {
		if actual := digest([]byte(job.Config.CoverageDigest)); r.Coverage != "" && actual != r.Coverage {
			return nil, discrepancy{changed, "coverage_digest", job.Range.Start, job.Range.End, r.Coverage, actual}
		}
		return nil, discrepancy{changed, "input_proof", job.Range.Start, job.Range.End, r.Proof, h}
	}
	r.universe = poolIdentity(job.Universe)
	return r, nil
}

func (s Store) Open(c context.Context, j *j.BacktestJob) (m.Provider, error) { return s.open(c, j) }
func (r *reader) fetch(c context.Context, p part) ([]byte, error) {
	return r.readBlock(c, p, "load")
}
func (r *reader) readBlock(c context.Context, p part, phase string) ([]byte, error) {
	var hashOnly bool
	var row *sql.Row
	if r.pinned != "" {
		row = r.source.QueryRowContext(c, `SELECT b.payload FROM replay_part p JOIN replay_block b USING(digest)
 WHERE p.digest=$1 AND p.snapshot_id=$2 FOR SHARE OF p,b`, p.Digest, r.pinned)
	} else {
		query := "SELECT payload FROM replay_block WHERE digest=$1"
		if phase != "load" {
			var err error
			hashOnly, err = r.hashing.enabled(c, r.source)
			if err != nil {
				return nil, readError(err)
			}
			if hashOnly {
				query = "SELECT pg_catalog.sha256(payload) FROM replay_block WHERE digest=$1"
			}
		}
		row = r.source.QueryRowContext(c, query, p.Digest)
	}
	var raw []byte
	e := row.Scan(&raw)
	observeRead(c, phase, hashOnly, raw, e)
	if e != nil {
		return nil, readError(e)
	}
	if actual := checkedDigest(raw, hashOnly); actual == "" || actual != p.Digest {
		return nil, discrepancy{corrupt, "market_block", p.Start, p.End, p.Digest, actual}
	}
	return raw, nil
}

func (s Store) Verify(c context.Context, j *j.BacktestJob) error {
	r, e := s.open(c, j)
	if e != nil {
		return e
	}
	if x := j.Config.Execution; x != nil {
		switch x.Stage {
		case "PRE_RUN_VERIFICATION":
			r.verifyPhase = "pre"
		case "POST_RUN_VERIFICATION":
			r.verifyPhase = "post"
		}
	}
	return r.verify(c)
}

// VerifyRetry checks an already locked job and manifest. Hold the part and
// block locks until the replacement reference commits in the same transaction.
// Missing or invalid input can be rejected permanently. SQL failures propagate.
func VerifyRetry(ctx context.Context, tx *sql.Tx, job *j.BacktestJob) (bool, error) {
	r, err := openSnapshot(ctx, tx, job)
	if err == nil {
		r.pinned = job.Config.SnapshotID
		r.verifyPhase = "retry"
		err = r.verify(ctx)
	}
	if errors.Is(err, missing) || errors.Is(err, corrupt) || errors.Is(err, changed) {
		return false, nil
	}
	return err == nil, err
}

func (r *reader) verify(c context.Context) error {
	phase := r.verifyPhase
	if phase == "" {
		phase = "verify"
	}
	for _, p := range r.Parts {
		if _, e := r.readBlock(c, p, phase); e != nil {
			return e
		}
	}
	return nil
}

func (r *reader) TradingDays(c context.Context, q m.CalendarRequest) ([]time.Time, error) {
	return (j.ReplayArchive{Calendar: r.Days}).TradingDays(c, q)
}

// FrozenReplayWindow identifies the verified format-2 reader. This marker
// does not grant permission to mutate a map already passed to a strategy.
func (*reader) FrozenReplayWindow() {}

func (r *reader) LoadBars(c context.Context, q m.BarsRequest) (out map[string][]m.Bar, err error) {
	var stats *replaymetrics.WindowStats
	if replaymetrics.Enabled(c) || replaymetrics.HasWindowSink(c) {
		stats = &replaymetrics.WindowStats{}
		defer func() { reportDecode(c, q, stats, out, err) }()
	}

	// Concurrent calls must never borrow or overwrite an in-flight suffix.
	var w *windowState
	if r.window.mu.TryLock() {
		if r.window.enabled {
			w = &r.window
			w.begin(c)
			defer func() {
				if err != nil {
					w.dropTail()
					w.releaseSpare()
				}
				w.mu.Unlock()
			}()
		} else {
			r.window.mu.Unlock()
		}
	}
	if q.DataVersion != r.version {
		return nil, changed
	}
	if e := c.Err(); e != nil {
		return nil, readError(e)
	}
	replaymetrics.Add(c, "windows", 1)
	out = make(map[string][]m.Bar, len(q.StockCodes))
	for _, k := range q.StockCodes {
		out[k] = nil
	}
	verified := w != nil && poolIdentity(q.StockCodes) == r.universe
	reuse := verified && !replaymetrics.Disabled(c, "carry")
	output := blockOutput{q: q, bars: out, window: w, fast: !replaymetrics.Disabled(c, "decode"), stats: stats}
	reason := output.planSegments(c, r.Parts, verified)
	if stats != nil {
		stats.Reason = reason
	}
	first := true
	for i, p := range r.Parts {
		if !p.overlaps(q) {
			continue
		}
		output.currentPart = i + 1
		if first && w != nil {
			first = false
			if reuse && w.tail.matches(i, p, q) {
				if _, e := r.readBlock(c, p, "hit"); e != nil {
					return nil, e
				}
				used, e := output.consumeTail(c, w.tail.first)
				if e != nil {
					return nil, e
				}
				replaymetrics.Add(c, "used", used)
				replaymetrics.Add(c, "carry_hits", 1)
				if stats != nil {
					stats.CarryHits++
				}
				w.dropTail()
				continue
			}
			w.dropTail()
		}
		raw, e := r.fetch(c, p)
		if e != nil {
			return nil, e
		}
		output.save = false
		if reuse && p.End.After(q.Range.End) && len(r.Days) > 0 && r.Days[len(r.Days)-1].After(q.Range.End) {
			if r.tailFits(p, q) && w.startTail(i, p, q) {
				output.save = true
			} else {
				replaymetrics.Add(c, "cache_rejections", 1)
				replaymetrics.Add(c, "cache_reject_start", 1)
			}
		}
		if e = output.decode(c, raw); e != nil {
			return nil, e
		}
		if output.save && w.tail.first == nil {
			w.dropTail()
		}
	}
	if first && w != nil {
		w.dropTail()
	}
	if e := c.Err(); e != nil {
		return nil, readError(e)
	}
	if output.slots != nil {
		if e := output.finishSegments(c); e != nil {
			return nil, e
		}
		if e := c.Err(); e != nil {
			return nil, readError(e)
		}
	}
	return out, nil
}
