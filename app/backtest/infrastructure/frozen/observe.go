package frozen

import (
	"context"
	"database/sql"
	"io"
	"time"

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
