package frozen

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	j "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	m "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	market "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
	mp "github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
)

// Prepared belongs to one coverage group. The caller owns the transaction,
// serializes Build and Publish, and calls Close even on rejected previews.
type Prepared struct {
	Coverage            *market.CoverageDetails
	raw                 *daySpool
	view                *sql.Tx
	start, end, version string
	strict              bool

	key         string
	days        []time.Time
	parts       []part
	payloads    *os.File
	staging     replaymetrics.StageMeter
	payloadSize int64
	offsets     []int64
}

func Prepare(ctx context.Context, db *sql.DB, view *sql.Tx, q *mp.CoverageRequest, strict bool) (*Prepared, error) {
	if db == nil || view == nil || q == nil {
		return nil, missing
	}
	raw, e := newDaySpool(q.Codes, q.End)
	if e != nil {
		return nil, e
	}
	p := &Prepared{raw: raw, staging: replaymetrics.Staging(ctx), view: view, start: q.Start, end: q.End, version: q.DataVersion, strict: strict}
	// Roll out the new session evidence to research only. Strict MCP,
	// web and automatic jobs keep the pre-rollout mapping. Rechecks use
	// the version signed with the original input, outside Prepare.
	if strict {
		ctx = market.WithFrozenVenues(ctx, nil)
	}
	p.Coverage, e = market.PreviewWithRows(ctx, db, view, q, strict, raw)
	if e == nil {
		e = raw.finish()
	}
	p.staging.Resize(raw.size)
	replaymetrics.Add(ctx, "spool_bytes", raw.size)
	if e != nil {
		p.Close()
		return nil, e
	}
	return p, nil
}

func (p *Prepared) closeRaw() {
	if p.raw != nil {
		p.raw.file.Close()
		p.staging.Resize(-p.raw.size)
		p.raw = nil
		p.view = nil
	}
}

func (p *Prepared) Close() {
	p.closeRaw()
	if p.payloads != nil {
		p.payloads.Close()
		p.staging.Resize(-p.payloadSize)
		p.payloads = nil
	}
}

// Keep per-strategy dependency and reference proofs out of this key.
// They are validated by preflight and bound by proof(job) on each publication.
func blockInputs(job *j.BacktestJob) (string, error) {
	c := job.Config
	values := []any{job.UserID, job.Universe, job.Range, job.DataVersion, job.DailySnapshotID, job.AccountSnapshotID, job.IndicatorRevision, c.Adjustment, c.CoverageDigest, c.WarmupStart, c.LookbackBars, c.Sample, c.Sessions, c.ResearchIndex, c.RequiresAmount}
	if c.BacktestExclusion != nil {
		values = append(values, c.BacktestExclusion)
	}
	raw, e := json.Marshal(values)
	return digest(raw), e
}

// The caller applies its own sample policy. Check the exact partition again
// before accepting a job as the representative for the shared payload.
func (p *Prepared) matches(job *j.BacktestJob) bool {
	c := job.Config
	if job.DataVersion != p.version || job.Range.Start.Format(time.DateOnly) != p.start || job.Range.End.Format(time.DateOnly) != p.end ||
		c.CoverageDigest != p.Coverage.Fingerprint || c.WarmupStart != p.Coverage.WarmupStart || !reflect.DeepEqual(c.Sessions, p.Coverage.SessionsProof) {
		return false
	}
	if _, ok := c.BacktestExclusion.Candidates(p.raw.codes); !ok {
		return false
	}
	if p.strict {
		return p.Coverage.Ready && c.Sample == nil && slices.Equal(job.Universe, p.raw.codes)
	}
	if (!p.Coverage.Ready && p.Coverage.Reason != "PRICE_GAP") || c.Sample == nil || c.Sample.RequestedCount != len(p.raw.codes) ||
		!slices.Equal(p.Coverage.MissingCodes, c.Sample.Excluded) {
		return false
	}
	pool := append(slices.Clone(job.Universe), c.Sample.Excluded...)
	slices.Sort(pool)
	return slices.Equal(pool, p.raw.codes)
}

// Build consumes the raw spool once, after sample selection. It needs the
// source transaction for the calendar only. All output is still private.
func (p *Prepared) Build(ctx context.Context, job *j.BacktestJob) error {
	if p.raw == nil || job == nil || job.UserID <= 0 || len(job.Universe) == 0 || p.Coverage.Fingerprint == "" {
		return missing
	}
	defer p.closeRaw()
	if !p.matches(job) {
		return changed
	}
	first, e := vo.ParseDate(job.Config.WarmupStart)
	if e != nil || first.After(job.Range.Start) {
		return missing
	}
	p.days, e = readDays(ctx, p.view, job)
	if e != nil {
		return e
	}
	p.payloads, e = temporary()
	if e != nil {
		return e
	}
	allow := make(map[string]bool, len(job.Universe))
	for _, code := range job.Universe {
		if _, ok := p.raw.id[code]; !ok || allow[code] {
			return changed
		}
		allow[code] = true
	}
	p.offsets = []int64{0}
	for i := range p.raw.buckets {
		if e = ctx.Err(); e != nil {
			return e
		}
		start := first.AddDate(0, 0, i*31)
		end := start.AddDate(0, 0, 30)
		if end.After(job.Range.End) {
			end = job.Range.End
		}
		bars := make(map[string][]m.Bar, len(allow))
		// PostgreSQL DATE scans use a fixed zone. Preserving it matters to
		// time.Time's binary encoding, even when the UTC instant is identical.
		var dates [31]time.Time
		for k := range dates {
			dates[k] = start.AddDate(0, 0, k).In(p.days[0].Location())
		}
		e = p.raw.read(ctx, i, func(code string, day int, fields string) error {
			if !allow[code] {
				return nil
			}
			bar, e := parseBar(code, dates[day], fields)
			if e != nil {
				return e
			}
			if bars[code] == nil {
				bars[code] = make([]m.Bar, 0, min(24, int(end.Sub(start)/(24*time.Hour))+1))
			}
			bars[code] = append(bars[code], bar)
			return nil
		})
		if e != nil {
			return e
		}
		for _, rows := range bars {
			slices.SortFunc(rows, func(a, b m.Bar) int { return a.TradeDate.Compare(b.TradeDate) })
		}
		payload, e := encodeBlock(ctx, job, start, end, bars)
		if e != nil {
			return e
		}
		n, e := p.payloads.Write(payload)
		p.payloadSize += int64(n)
		p.staging.Resize(int64(n))
		if e != nil {
			return e
		}
		replaymetrics.Add(ctx, "spool_bytes", int64(n))
		p.offsets = append(p.offsets, p.payloadSize)
		p.parts = append(p.parts, part{start, end, digest(payload)})
	}
	key, e := blockInputs(job)
	if e != nil {
		return e
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	p.key = key
	return nil
}

func parseBar(code string, day time.Time, fields string) (m.Bar, error) {
	bar := m.Bar{StockCode: code, TradeDate: day}
	for _, v := range []*float64{&bar.Open, &bar.High, &bar.Low, &bar.Close} {
		val, rest, _ := strings.Cut(fields, ",")
		n, e := strconv.ParseFloat(val, 64)
		if e != nil {
			return bar, e
		}
		*v = n
		fields = rest
	}
	volume, rest, _ := strings.Cut(fields, ",")
	vol, e := strconv.ParseInt(volume, 10, 64)
	if e != nil {
		return bar, e
	}
	bar.Volume = vol
	amount, _, ok := strings.Cut(rest, ",")
	if !ok {
		return bar, corrupt
	}
	if amount != "" {
		bar.Amount, e = strconv.ParseFloat(amount, 64)
	}
	return bar, e
}

// Publish uses only the destination transaction and verified staged bytes.
// Its caller commits the independent preview credential in the same transaction.
func (p *Prepared) Publish(ctx context.Context, dst *sql.Tx, job *j.BacktestJob, id string) error {
	if job == nil || dst == nil || p.key == "" || p.payloads == nil || len(p.parts) == 0 {
		return missing
	}
	key, e := blockInputs(job)
	if e != nil || p.key != key {
		return changed
	}
	budget, e := admission(ctx, dst)
	if e != nil {
		return e
	}
	for i, x := range p.parts {
		e = budget.put(ctx, dst, x.Digest, func() ([]byte, error) {
			b := make([]byte, p.offsets[i+1]-p.offsets[i])
			if _, e := p.payloads.ReadAt(b, p.offsets[i]); e != nil {
				return nil, e
			}
			if digest(b) != x.Digest {
				return nil, corrupt
			}
			return b, nil
		})
		if e != nil {
			return e
		}
	}
	return publishManifest(ctx, dst, job, id, p.days, p.parts)
}
