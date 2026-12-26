package backtestjob

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
)

// ReportEvidence keeps comparison inputs only. The opening digest covers
// the original revisions and hits, which are discarded after execution.
type ReportEvidence struct {
	HasSessions   bool                   `json:"has_sessions"`
	HaltCount     int                    `json:"halt_count"`
	ListingCount  int                    `json:"listing_count"`
	Opening       *replaydata.Opening    `json:"opening,omitempty"`
	OpeningDigest string                 `json:"opening_digest,omitempty"`
	History       *replaydata.History    `json:"history,omitempty"`
	Retired       *replaydata.Retirement `json:"retired,omitempty"`
	IndexDigest   string                 `json:"index_digest,omitempty"`
	Checksum      string                 `json:"checksum,omitempty"`
}

func evidenceDigest(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("sha256:%x", sha256.Sum256(b))
}

func (c Config) ProjectEvidence() *ReportEvidence {
	p := &ReportEvidence{}
	if s := c.Sessions; s != nil {
		p.HasSessions = true
		p.HaltCount = s.Count()
		p.ListingCount = len(s.Listing)
		p.History = s.History
		p.Retired = s.Retired
		if o := s.Opening; o != nil {
			p.OpeningDigest = evidenceDigest(o)
			p.Opening = &replaydata.Opening{HistorySHA: o.HistorySHA, Checked: o.Checked, Unknown: o.Unknown, Up: o.Up, Down: o.Down}
		}
	}
	if r := c.ReplayData; r != nil && len(r.IndexEvidence) > 0 {
		p.IndexDigest = evidenceDigest(r.IndexEvidence)
	}
	p.Checksum = evidenceDigest(p)
	return p
}

// EvidenceValid checks the complete source before compaction and the typed
// projection afterwards. Legacy jobs only have the original fields.
func (c Config) EvidenceValid() bool {
	if c.Evidence == nil {
		return true
	}
	p := *c.Evidence
	sum := p.Checksum
	p.Checksum = ""
	if sum == "" || sum != evidenceDigest(&p) {
		return false
	}
	return c.Sessions == nil && c.ReplayData == nil || sum == c.ProjectEvidence().Checksum
}
