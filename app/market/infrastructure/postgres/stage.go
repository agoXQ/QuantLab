package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"sync"
)

// Keep one detached result per process. Even unrelated commits may cause
// a miss. Never use this for a frozen preview's submission or execution.
type previewSlot struct {
	sync.Mutex
	key     string
	payload []byte
}
type cachedProof struct {
	Result            *pb.CoverageResult
	Proof             *replaydata.Sessions
	Missing, Tradable []string
	Examples          []GapExample
}

func previewKey(s string, q *pb.CoverageRequest, strict bool) string {
	b, _ := json.Marshal([]any{s, q, strict})
	return string(b)
}
func (c *previewSlot) put(s string, q *pb.CoverageRequest, strict bool, d *CoverageDetails) {
	raw, e := json.Marshal(cachedProof{d.CoverageResult, d.SessionsProof, d.MissingCodes, d.TradableCodes, d.Examples})
	if e != nil || len(raw) > 8<<20 {
		return
	}
	key := previewKey(s, q, strict)
	c.Lock()
	defer c.Unlock()
	c.key, c.payload = key, raw
}
func (c *previewSlot) get(s string, q *pb.CoverageRequest, strict bool) *CoverageDetails {
	key := previewKey(s, q, strict)
	c.Lock()
	match, raw := key == c.key, c.payload
	c.Unlock()
	if !match {
		return nil
	}
	var d cachedProof
	if json.Unmarshal(raw, &d) != nil {
		return nil
	}
	return &CoverageDetails{CoverageResult: d.Result, SessionsProof: d.Proof, MissingCodes: d.Missing, TradableCodes: d.Tradable, Examples: d.Examples}
}

var lastPreview previewSlot

func PreviewCoverage(ctx context.Context, db *sql.DB, q *pb.CoverageRequest, strict bool) (*CoverageDetails, error) {
	ctx, e := historyContext(ctx, q, strict)
	if e != nil {
		return nil, e
	}
	return scanSnapshot(ctx, db, q, true, true, strict, &lastPreview)
}
