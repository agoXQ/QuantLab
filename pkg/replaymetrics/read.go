package replaymetrics

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"slices"
	"time"
)

// ReadSpec describes the requested order and the actual traversal order.
// ReadEvidence keeps digests only. No symbol or price data escapes the read.
type ReadSpec struct {
	Requested, Ordered              []string
	Path, Start, End, Version, Mode string
}

type BatchEvidence struct {
	From      int    `json:"from"`
	To        int    `json:"to"`
	Codes     string `json:"codes"`
	Planned   string `json:"planned"`
	Rows      int64  `json:"rows"`
	Bytes     int64  `json:"bytes"`
	Canonical int64  `json:"canonical"`
	BeginNS   int64  `json:"begin_ns"`
	EndNS     int64  `json:"end_ns"`
	Failed    bool   `json:"failed"`
}
type ReadEvidence struct {
	Requested string          `json:"requested"`
	Ordered   string          `json:"ordered"`
	Count     int             `json:"count"`
	Path      string          `json:"path"`
	Start     string          `json:"start"`
	End       string          `json:"end"`
	Version   string          `json:"version"`
	Mode      string          `json:"mode"`
	Complete  bool            `json:"complete"`
	Batches   []BatchEvidence `json:"batches"`
}

// ReadTrace is owned by one serial reader. Counters may receive many reads.
type ReadTrace struct {
	counter                    *Counter
	result                     *ReadEvidence
	order                      []string
	next                       int
	pending, invalid, finished bool
}

func codesDigest(codes []string) string {
	h := sha256.New()
	var n [8]byte
	for _, code := range codes {
		binary.BigEndian.PutUint64(n[:], uint64(len(code)))
		h.Write(n[:])
		h.Write([]byte(code))
	}
	return hex.EncodeToString(h.Sum(nil))
}
func BeginRead(ctx context.Context, s ReadSpec) *ReadTrace {
	if !Enabled(ctx) {
		return nil
	}
	c := ctx.Value(key{}).(*Counter)
	r := &ReadEvidence{Requested: codesDigest(s.Requested), Ordered: codesDigest(s.Ordered), Count: len(s.Ordered), Path: s.Path, Start: s.Start, End: s.End, Version: s.Version, Mode: s.Mode}
	tr := &ReadTrace{counter: c, result: r, order: slices.Clone(s.Ordered)}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.reads = append(c.reads, r)
	c.values["source_path_"+s.Path]++
	if len(s.Requested) != len(s.Ordered) || !slices.Equal(s.Requested, s.Ordered) && !samePool(s.Requested, s.Ordered) {
		tr.reject()
	}
	return tr
}
func samePool(a, b []string) bool {
	counts := make(map[string]int, len(a))
	for _, v := range a {
		counts[v]++
	}
	for _, v := range b {
		counts[v]--
		if counts[v] < 0 {
			return false
		}
	}
	return true
}

// Called under the counter lock, including on an error without Complete.
func (tr *ReadTrace) reject() {
	if !tr.invalid {
		tr.invalid = true
		tr.counter.values["source_invalid"]++
		if tr.result.Complete {
			tr.result.Complete = false
			tr.counter.values["source_completed"]--
		}
	}
}
func (tr *ReadTrace) StartBatch(codes []string) {
	if tr == nil {
		return
	}
	c := tr.counter
	c.mu.Lock()
	defer c.mu.Unlock()
	c.values["source_sql"]++
	b := BatchEvidence{From: tr.next, To: tr.next + len(codes), Codes: codesDigest(codes), BeginNS: time.Now().UnixNano()}
	if tr.pending || tr.finished || b.To > len(tr.order) || len(codes) == 0 {
		tr.reject()
	} else {
		b.Planned = codesDigest(tr.order[b.From:b.To])
		if b.Planned != b.Codes {
			tr.reject()
		}
	}
	tr.pending = true
	tr.result.Batches = append(tr.result.Batches, b)
}
func (tr *ReadTrace) EndBatch(rows, fieldBytes, canonicalBytes int64, err error) {
	if tr == nil {
		return
	}
	c := tr.counter
	c.mu.Lock()
	defer c.mu.Unlock()
	if !tr.pending || tr.finished {
		tr.reject()
		return
	}
	tr.pending = false
	b := &tr.result.Batches[len(tr.result.Batches)-1]
	b.Rows, b.Bytes, b.Canonical, b.EndNS, b.Failed = rows, fieldBytes, canonicalBytes, time.Now().UnixNano(), err != nil
	c.values["source_field_bytes"] += fieldBytes
	c.values["source_canonical_bytes"] += canonicalBytes
	if err != nil || min(rows, fieldBytes, canonicalBytes) < 0 {
		tr.reject()
		return
	}
	c.values["source_codes"] += int64(b.To - b.From)
	tr.next = b.To
}
func (tr *ReadTrace) Complete() {
	if tr == nil {
		return
	}
	c := tr.counter
	c.mu.Lock()
	defer c.mu.Unlock()
	if tr.pending || tr.finished || tr.next != len(tr.order) {
		tr.reject()
	}
	tr.finished = true
	tr.order = nil
	if !tr.invalid {
		tr.result.Complete = true
		c.values["source_completed"]++
	}
}
func (c *Counter) Reads() []ReadEvidence {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]ReadEvidence, len(c.reads))
	for i, r := range c.reads {
		out[i] = *r
		out[i].Batches = slices.Clone(r.Batches)
	}
	return out
}

// Trials are internal to explicit local comparisons. RPC metadata is ignored.
type trialKey string

func WithTrial(ctx context.Context, feature string) context.Context {
	return context.WithValue(ctx, trialKey(feature), true)
}
func Trial(ctx context.Context, feature string) bool {
	return ctx != nil && ctx.Value(trialKey(feature)) == true && !Disabled(ctx, feature)
}
