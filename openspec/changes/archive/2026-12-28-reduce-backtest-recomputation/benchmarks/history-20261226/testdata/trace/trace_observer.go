//go:build integration && replaybench && (darwin || linux)

// History-only observation. Injected using go test -overlay on both clean sources.
package backtest

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash"
	"math"
	"sync"
	"time"

	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	ex "github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	"github.com/agoXQ/QuantLab/app/backtest/domain/explain"
	"github.com/agoXQ/QuantLab/app/backtest/domain/order"
	"github.com/agoXQ/QuantLab/app/backtest/domain/portfolio"
	"github.com/agoXQ/QuantLab/app/backtest/domain/report"
	"github.com/agoXQ/QuantLab/app/backtest/domain/trade"
)

// The two framed streams never retain a per-row slice. Flush at 16 KiB.
type historySink struct {
	h hash.Hash
	b []byte
}

func (s *historySink) init() { s.h = sha256.New(); s.b = make([]byte, 0, 16*1024+256) }
func (s *historySink) flush() {
	if len(s.b) > 0 {
		s.h.Write(s.b)
		s.b = s.b[:0]
	}
}
func (s *historySink) digest() string { s.flush(); return hex.EncodeToString(s.h.Sum(nil)) }
func (s *historySink) uint(v uint64) {
	s.b = binary.AppendUvarint(s.b, v)
	if len(s.b) >= 16*1024 {
		s.flush()
	}
}
func (s *historySink) str(v string) { s.uint(uint64(len(v))); s.b = append(s.b, v...) }
func (s *historySink) score(v float64) {
	s.b = binary.LittleEndian.AppendUint64(s.b, math.Float64bits(v))
}
func (s *historySink) when(v time.Time) { s.uint(uint64(v.Unix())); s.uint(uint64(v.Nanosecond())) }
func (s *historySink) signals(rows []ex.Signal) {
	s.uint(uint64(len(rows)))
	for i := range rows {
		v := &rows[i]
		s.str(v.StockCode)
		s.str(string(v.Action))
		s.score(v.Score)
	}
}

type HistoryTrace struct {
	Signal      string `json:"signal_digest"`
	Trace       string `json:"trace_digest"`
	Days        int    `json:"days"`
	Evaluations int    `json:"evaluations"`
	Raw         int    `json:"raw_signals"`
	Decisions   int    `json:"decision_signals"`
	Orders      int    `json:"orders"`
	Trades      int    `json:"trades"`
	ObservedNS  int64  `json:"observer_ns"`
	Err         string `json:"error,omitempty"`
}

// Only successful, complete jobs are drained by the benchmark. No contents
// of an input market bar are stored or written to the evidence.
type historyCollector struct {
	sig, body historySink
	data      HistoryTrace
	previous  time.Time
}

var historyJobs sync.Map
var historyDone sync.Map

func beginHistory(j *job.BacktestJob) *historyCollector {
	start := time.Now()
	r := &historyCollector{}
	r.body.init()
	r.sig.init()
	if _, loaded := historyJobs.LoadOrStore(j.ID, r); loaded {
		r.fail("duplicate live history job")
	}
	r.body.str("coverage")
	r.body.str(j.DataVersion)
	r.body.str(j.Config.CoverageDigest)
	r.body.str(j.Config.ComparisonProof)
	r.data.ObservedNS += time.Since(start).Nanoseconds()
	return r
}
func (r *historyCollector) fail(s string) {
	if r.data.Err == "" {
		r.data.Err = s
	}
}
func (r *historyCollector) record(v any) {
	// encoding/json sorts map keys and renders every finite float64 with
	// round-trip precision. Numeric hot paths use the original IEEE 754 bits.
	b, err := json.Marshal(v)
	if err != nil {
		r.fail(err.Error())
		return
	}
	r.body.uint(uint64(len(b)))
	r.body.flush()
	r.body.h.Write(b)
}

// Observe at the public formula result boundary after joining both shards
// and after the job's cache lookup. Cache hits must still produce a trace.
func observedHistorySignals(id int64, day time.Time, formula string, rows []ex.Signal) {
	start := time.Now()
	if x, ok := historyJobs.Load(id); ok {
		c := x.(*historyCollector)
		c.sig.str("eval")
		c.sig.when(day)
		c.sig.str(formula)
		c.sig.signals(rows)
		c.data.Evaluations++
		c.data.Raw += len(rows)
		c.data.ObservedNS += time.Since(start).Nanoseconds()
	}
}
func (r *historyCollector) day(log explain.DailyLog, s portfolio.Snapshot, buy, sell, rank []ex.Signal) {
	start := time.Now()
	if !log.TradeDate.Equal(s.TradeDate) || (!r.previous.IsZero() && !s.TradeDate.After(r.previous)) {
		r.fail("different or unordered dates")
	}
	r.previous = s.TradeDate
	r.data.Days++
	r.sig.str("decision")
	r.sig.when(s.TradeDate)
	r.sig.signals(buy)
	r.sig.signals(sell)
	r.sig.signals(rank)
	r.data.Decisions += len(buy) + len(sell) + len(rank)
	r.body.str("close")
	r.body.when(s.TradeDate)
	r.body.score(s.Cash)
	r.body.score(s.MarketValue)
	r.body.score(s.TotalAsset)
	r.body.uint(uint64(len(s.Positions)))
	for _, p := range s.Positions {
		r.body.str(p.StockCode)
		r.body.uint(uint64(p.Quantity))
		r.body.score(p.CostPrice)
		r.body.score(p.MarketPrice)
		r.body.score(p.MarketValue)
	}
	// Value copy; do not touch the persisted job or any nested references.
	log.JobID = 0
	r.record(log)
	r.data.ObservedNS += time.Since(start).Nanoseconds()
}
func (r *historyCollector) finish(id int64, orders []*order.Order, trades []*trade.Trade, dates int, rep *report.PerformanceReport) {
	start := time.Now()
	if r.data.Days == 0 || r.data.Days != dates || len(rep.EquityCurve) != dates || r.data.Evaluations == 0 {
		r.fail("incomplete daily observations")
	}
	// Map a repeated reference (e.g. a rejected order) to its first slot.
	slots := make(map[int64]int64, len(orders))
	r.body.str("orders")
	r.body.uint(uint64(len(orders)))
	for _, v := range orders {
		if v == nil || v.ID <= 0 || v.JobID != id {
			r.fail("missing order identity")
			continue
		}
		pos, ok := slots[v.ID]
		if !ok {
			pos = int64(len(slots) + 1)
			slots[v.ID] = pos
		}
		o := *v
		o.ID = pos
		o.JobID = 0
		r.record(o)
	}
	r.data.Orders = len(slots)
	r.body.str("trades")
	r.body.uint(uint64(len(trades)))
	for i, v := range trades {
		if v == nil || v.JobID != id || slots[v.OrderID] == 0 {
			r.fail("missing parent order")
			continue
		}
		t := *v
		t.JobID = 0
		t.ID = int64(i + 1)
		t.OrderID = slots[v.OrderID]
		r.record(t)
	}
	r.data.Trades = len(trades)
	r.body.str("report")
	a := *rep
	a.JobID = 0
	a.GeneratedAt = time.Time{}
	// Hash the curve incrementally to bound auxiliary heap retention.
	a.EquityCurve = nil
	r.record(a)
	r.body.uint(uint64(len(rep.EquityCurve)))
	for _, v := range rep.EquityCurve {
		r.body.when(v.TradeDate)
		r.body.score(v.TotalAsset)
		r.body.score(v.Drawdown)
		r.body.score(v.Return)
	}
	r.data.Signal = r.sig.digest()
	r.data.Trace = r.body.digest()
	r.data.ObservedNS += time.Since(start).Nanoseconds()
	if _, loaded := historyDone.LoadOrStore(id, r.data); loaded {
		r.fail("undrained history")
		historyDone.Store(id, r.data)
	}
}
func drainHistory(id int64) { historyJobs.Delete(id) }
func TakeHistoryTrace(id int64) (HistoryTrace, error) {
	if x, ok := historyDone.LoadAndDelete(id); ok {
		v := x.(HistoryTrace)
		if v.Err == "" {
			return v, nil
		}
		return v, fmt.Errorf("history %d: %s", id, v.Err)
	}
	return HistoryTrace{}, fmt.Errorf("missing history %d", id)
}
