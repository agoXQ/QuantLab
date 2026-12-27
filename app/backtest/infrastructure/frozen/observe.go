package frozen

import (
	"context"
	"database/sql"
	"io"
	"time"

	m "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
)

func observeRead(ctx context.Context, phase string, hashOnly bool, raw []byte, err error) {
	if !replaymetrics.Enabled(ctx) {
		return
	}
	if err == sql.ErrNoRows {
		replaymetrics.Add(ctx, "block_misses", 1)
	}
	if err != nil {
		return
	}
	kind := "payload_reads"
	if hashOnly {
		kind = "digest_reads"
	}
	replaymetrics.Add(ctx, kind, 1)
	replaymetrics.Add(ctx, "block_reads", 1)
	replaymetrics.Add(ctx, "block_read_bytes", int64(len(raw)))
	replaymetrics.Add(ctx, phase+"_reads", 1)
	replaymetrics.Add(ctx, phase+"_bytes", int64(len(raw)))
	if phase == "pre" || phase == "post" {
		replaymetrics.Add(ctx, "verify_reads", 1)
	}
}

// The decoder drives Read. Subtract nested inflate time from gob time.
// Only measured runs wrap the stream and sample the per-security clock.
type inflateMeter struct {
	io.Reader
	bytes, inflate, gob int64
}

func (m *inflateMeter) Read(buf []byte) (int, error) {
	start := time.Now()
	n, err := m.Reader.Read(buf)
	m.inflate += time.Since(start).Nanoseconds()
	m.bytes += int64(n)
	return n, err
}
func (m *inflateMeter) report(ctx context.Context, decoded, used int64) {
	replaymetrics.Add(ctx, "decodes", 1)
	replaymetrics.Add(ctx, "inflate_bytes", m.bytes)
	replaymetrics.Add(ctx, "inflate_ns", m.inflate)
	replaymetrics.Add(ctx, "gob_ns", m.gob-m.inflate)
	replaymetrics.Add(ctx, "decoded", decoded)
	replaymetrics.Add(ctx, "used", used)
}

// reportDecode runs once per request, after dropping the reader lock. A
// failed request reports attempted work but never a partially built output.
func reportDecode(ctx context.Context, q m.BarsRequest, s *replaymetrics.WindowStats, out map[string][]m.Bar, err error) {
	replaymetrics.Add(ctx, "decode_moved_rows", s.Moved)
	replaymetrics.Add(ctx, "decode_materialized_rows", s.Materialized)
	replaymetrics.Add(ctx, "decode_allocations", s.Allocations)
	replaymetrics.Add(ctx, "decode_buffered_rows", s.Buffered)
	replaymetrics.Add(ctx, "decode_copied_rows", s.Copied)
	if err == nil && s.Reason == 0 && s.Buffered > 0 {
		replaymetrics.Add(ctx, "decode_segment_windows", 1)
	}
	if s.Slots > 0 {
		replaymetrics.Add(ctx, "decode_segment_admissions", 1)
		replaymetrics.Max(ctx, "decode_slots_peak", s.Slots)
		replaymetrics.Max(ctx, "decode_reserved_peak", s.Reserved)
	}
	if s.Reason != 0 {
		names := [...]string{
			segmentDisabled: "decode_segment_disabled",
			segmentNoOwner:  "decode_segment_no_owner",
			segmentPool:     "decode_segment_pool",
			segmentShape:    "decode_segment_shape",
			segmentBudget:   "decode_segment_budget",
			segmentFallback: "decode_segment_fallbacks",
		}
		replaymetrics.Add(ctx, names[s.Reason], 1)
	}
	if !replaymetrics.HasWindowSink(ctx) {
		return
	}
	day := func(d time.Time) int64 {
		y, m, dn := d.Date()
		return int64(y)*10000 + int64(m)*100 + int64(dn)
	}
	s.FromDay, s.ToDay = day(q.Range.Start), day(q.Range.End)
	s.Stocks = int64(len(q.StockCodes))
	for _, rows := range out {
		s.Rows += int64(len(rows))
		s.Capacity += int64(cap(rows))
	}
	phase := "decode"
	if err != nil {
		phase = "decodeError"
	}
	replaymetrics.EmitWindow(ctx, phase, *s)
}
