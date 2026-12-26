package frozen

import (
	"testing"

	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
)

func TestStagedFileLifetime(t *testing.T) {
	db, tx, q, job := setupPrepared(t)
	ctx, c := replaymetrics.Observe(t.Context())
	p, err := Prepare(ctx, db, tx, q, false)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	first := p.raw.size
	check := func(live, peak int64) {
		t.Helper()
		m := c.Snapshot()
		if m["stage_file_peak_bytes"] != peak || m["stage_file_live_bytes"] != live || m["stage_file_written_bytes"] != m["spool_bytes"] || peak <= 0 {
			t.Fatalf("stage files: want live %d peak %d, got %v", live, peak, m)
		}
	}
	check(first, first)
	other, err := Prepare(ctx, db, tx, q, false)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	check(2*first, 2*first)
	job.Config.CoverageDigest = p.Coverage.Fingerprint
	job.Config.WarmupStart = p.Coverage.WarmupStart
	job.Config.Sessions = p.Coverage.SessionsProof
	if err := p.Build(ctx, job); err != nil {
		t.Fatal(err)
	}
	info, err := p.payloads.Stat()
	if err != nil {
		t.Fatal(err)
	}
	peak := first*2 + info.Size()
	check(first+info.Size(), peak)
	other.Close()
	other.Close()
	check(info.Size(), peak)
	p.Close()
	p.Close()
	check(0, peak)
}
