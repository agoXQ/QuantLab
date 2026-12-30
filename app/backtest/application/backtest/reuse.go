package backtest

import (
	"container/list"
	"context"
	"crypto/sha256"
	"encoding/json"
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	domexec "github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	"regexp"
	"slices"
	"sync"
	"time"
)

type resultKey [32]byte
type resultEntry struct {
	key   resultKey
	value []domexec.Signal
	size  int
}
type signalCache struct {
	mu      sync.Mutex
	entries map[resultKey]*list.Element
	lru     list.List
	pending map[resultKey]chan struct{}
	bytes   int
}

const budget = 16 << 20

// Cache only complete, pure daily expressions. Identifiers outside this
// small grammar (including account or strategy variables) bypass reuse.
var pureDaily = regexp.MustCompile(`^(CLOSE|HIGH|LOW|OPEN|VOL|VOLUME|AMOUNT|MA|EMA|REF|HHV|LLV|SUM|CROSS|AND|OR|NOT|[0-9.,()+*/<>=! -])+$`)
var manifestKey = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

func reuseKey(j *job.BacktestJob, formula string, day time.Time) (resultKey, bool) {
	c := j.Config
	if j.Generation <= 0 || j.UserID <= 0 || j.ReplayMigration != nil || j.FormulaProfile != "tdx_daily_v1" || c.SnapshotFormat != 2 || !manifestKey.MatchString(c.SnapshotID) || !pureDaily.MatchString(formula) {
		return resultKey{}, false
	}
	raw, e := json.Marshal([]any{"daily-v1/plan-2/pure-1", j.UserID, c.SettlementVersion, c.SnapshotID, j.IndicatorRevision, j.DataVersion, c.DependencyDigest, c.Adjustment, c.LookbackBars, c.WarmupStart, day, formula})
	return sha256.Sum256(raw), e == nil
}

// Each successful caller receives its own mutable slice. A cancelled waiter
// leaves the producer alone. If the producer fails, waiters elect a new one.
func (c *signalCache) load(ctx context.Context, k resultKey, run func() ([]domexec.Signal, error)) ([]domexec.Signal, error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		c.mu.Lock()
		if elem := c.entries[k]; elem != nil {
			c.lru.MoveToFront(elem)
			v := elem.Value.(resultEntry).value
			c.mu.Unlock()
			return slices.Clone(v), nil
		}
		if wait := c.pending[k]; wait != nil {
			c.mu.Unlock()
			select {
			case <-wait:
				continue
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		if c.pending == nil {
			c.pending = make(map[resultKey]chan struct{})
			c.entries = make(map[resultKey]*list.Element)
		}
		wait := make(chan struct{})
		c.pending[k] = wait
		c.mu.Unlock()
		defer func() { c.mu.Lock(); delete(c.pending, k); close(wait); c.mu.Unlock() }()
		signals, err := run()
		if err != nil {
			return nil, err
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		size := 256 + len(signals)*64
		for _, v := range signals {
			size += len(v.StockCode)
		}
		if size <= budget {
			entry := resultEntry{k, slices.Clone(signals), size}
			c.mu.Lock()
			for c.bytes+size > budget {
				last := c.lru.Back()
				victim := c.lru.Remove(last).(resultEntry)
				delete(c.entries, victim.key)
				c.bytes -= victim.size
			}
			c.entries[k] = c.lru.PushFront(entry)
			c.bytes += size
			c.mu.Unlock()
		}
		return signals, nil
	}
}
