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
	app "github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	"io"
	"os"
	"strconv"
	"time"

	j "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	m "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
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
	Proof    string
	Coverage string `json:",omitempty"`
	Days     []time.Time
	Parts    []part
}
type reader struct {
	Store
	manifest
	version string
}

func digest(b []byte) string { return fmt.Sprintf("sha256:%x", sha256.Sum256(b)) }
func proof(job *j.BacktestJob) (string, error) {
	c := job.Config
	b, e := json.Marshal([]any{2, job.UserID, job.Universe, job.Range, job.DataVersion, job.DailySnapshotID, job.AccountSnapshotID, job.IndicatorRevision, c.Adjustment, c.CoverageDigest, c.DependencyDigest, c.WarmupStart, c.LookbackBars, c.Sample, c.Sessions, c.ReplayData})
	return digest(b), e
}
func readError(e error) error {
	if errors.Is(e, sql.ErrNoRows) {
		return missing
	}
	return fmt.Errorf("MARKET_DATA_READ_FAILED: %w", e)
}
func (s Store) Capture(ctx context.Context, src, dst *sql.Tx, job *j.BacktestJob, id string) error {
	var limit, used int64
	if raw := os.Getenv("QL_REPLAY_MAX_BYTES"); raw != "" {
		n, e := strconv.ParseInt(raw, 10, 64)
		if e != nil || n <= 0 {
			return errors.New("invalid QL_REPLAY_MAX_BYTES")
		}
		limit = n
		// Serialize budget admission only for capped deployments. The target
		// transaction uses READ COMMITTED, separate from the source snapshot.
		if _, e = dst.ExecContext(ctx, "SELECT pg_advisory_xact_lock(21017,1)"); e != nil {
			return e
		}
		if e = dst.QueryRowContext(ctx, "SELECT coalesce(sum(octet_length(payload)),0) FROM replay_block").Scan(&used); e != nil {
			return e
		}
	}
	first, e := vo.ParseDate(job.Config.WarmupStart)
	if e != nil || first.After(job.Range.Start) || job.Config.CoverageDigest == "" || len(job.Universe) == 0 {
		return missing
	}
	proofID, e := proof(job)
	if e != nil {
		return e
	}
	a := manifest{Proof: proofID, Coverage: digest([]byte(job.Config.CoverageDigest))}
	rows, e := src.QueryContext(ctx, "SELECT trade_date FROM trading_calendar WHERE is_open AND trade_date BETWEEN $1 AND $2 ORDER BY trade_date", job.Range.Start, job.Range.End)
	if e != nil {
		return e
	}
	defer rows.Close()
	for rows.Next() {
		var d time.Time
		if e = rows.Scan(&d); e != nil {
			return e
		}
		a.Days = append(a.Days, d)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	if len(a.Days) == 0 {
		return missing
	}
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
		res, e := dst.ExecContext(ctx, "INSERT INTO replay_block(digest,payload) VALUES($1,$2) ON CONFLICT DO NOTHING", key, payload)
		if e != nil {
			return e
		}
		if limit > 0 {
			rows, e := res.RowsAffected()
			if e != nil {
				return e
			}
			used += rows * int64(len(payload))
			if used > limit {
				return errors.New("REPLAY_CAPACITY_EXCEEDED")
			}
		}
		var stored []byte
		if e = dst.QueryRowContext(ctx, "SELECT payload FROM replay_block WHERE digest=$1 FOR KEY SHARE", key).Scan(&stored); e != nil {
			return e
		}
		if digest(stored) != key {
			return corrupt
		}
		a.Parts = append(a.Parts, part{start, end, key})
		start = end.AddDate(0, 0, 1)
	}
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
	if e = app.ApplySessions(bars, job.Config.Sessions, job.Universe, start, end); e != nil {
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
	return buf.Bytes(), nil
}
func (s Store) open(ctx context.Context, job *j.BacktestJob) (*reader, error) {
	if s.DB == nil || job.Config.SnapshotFormat != 2 || job.Config.SnapshotID == "" || job.ReplayMigration != nil {
		return nil, missing
	}
	var raw []byte
	if e := s.DB.QueryRowContext(ctx, "SELECT manifest FROM replay_manifest WHERE snapshot_id=$1 AND owner_id=$2 AND state='ready'", job.Config.SnapshotID, job.UserID).Scan(&raw); e != nil {
		return nil, readError(e)
	}
	r := &reader{Store: s, version: job.DataVersion}
	if digest(raw) != job.Config.SnapshotID || json.Unmarshal(raw, &r.manifest) != nil || len(r.Parts) == 0 {
		return nil, corrupt
	}
	h, e := proof(job)
	if e != nil {
		return nil, changed
	}
	if h != r.Proof {
		if actual := digest([]byte(job.Config.CoverageDigest)); r.Coverage != "" && actual != r.Coverage {
			return nil, discrepancy{changed, "coverage_digest", job.Range.Start, job.Range.End, r.Coverage, actual}
		}
		return nil, discrepancy{changed, "input_proof", job.Range.Start, job.Range.End, r.Proof, h}
	}
	return r, nil
}
func (s Store) Open(c context.Context, j *j.BacktestJob) (m.Provider, error) { return s.open(c, j) }
func (r *reader) fetch(c context.Context, p part) ([]byte, error) {
	var raw []byte
	if e := r.DB.QueryRowContext(c, "SELECT payload FROM replay_block WHERE digest=$1", p.Digest).Scan(&raw); e != nil {
		return nil, readError(e)
	}
	if actual := digest(raw); actual != p.Digest {
		return nil, discrepancy{corrupt, "market_block", p.Start, p.End, p.Digest, actual}
	}
	return raw, nil
}
func (s Store) Verify(c context.Context, j *j.BacktestJob) error {
	r, e := s.open(c, j)
	if e != nil {
		return e
	}
	for _, p := range r.Parts {
		if _, e = r.fetch(c, p); e != nil {
			return e
		}
	}
	return nil
}
func (r *reader) TradingDays(c context.Context, q m.CalendarRequest) ([]time.Time, error) {
	return (j.ReplayArchive{Calendar: r.Days}).TradingDays(c, q)
}
func (r *reader) LoadBars(c context.Context, q m.BarsRequest) (map[string][]m.Bar, error) {
	if q.DataVersion != r.version {
		return nil, changed
	}
	out := make(map[string][]m.Bar, len(q.StockCodes))
	for _, k := range q.StockCodes {
		out[k] = nil
	}
	for _, p := range r.Parts {
		if p.End.Before(q.Range.Start) || p.Start.After(q.Range.End) {
			continue
		}
		raw, e := r.fetch(c, p)
		if e != nil {
			return nil, e
		}
		z, e := zlib.NewReader(bytes.NewReader(raw))
		if e != nil {
			return nil, corrupt
		}
		dec := gob.NewDecoder(z)
		for {
			var bars []m.Bar
			e = dec.Decode(&bars)
			if e == io.EOF {
				break
			}
			if e != nil {
				z.Close()
				return nil, corrupt
			}
			for _, b := range bars {
				if _, ok := out[b.StockCode]; ok && !b.TradeDate.Before(q.Range.Start) && !b.TradeDate.After(q.Range.End) {
					out[b.StockCode] = append(out[b.StockCode], b)
				}
			}
		}
		if e = z.Close(); e != nil {
			return nil, corrupt
		}
	}
	return out, nil
}
