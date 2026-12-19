package transport

import (
	"context"
	bt "github.com/agoXQ/QuantLab/app/backtest/pb"
	"testing"
	"time"
)

func TestSixBatchItemsQueue(t *testing.T) {
	p := preflightPool{work: make(map[preflightKey]*preflightWork)}
	wait := make(chan struct{})
	defer close(wait)
	started := make(chan byte, 7)
	for i := byte(1); i <= 6; i++ {
		k := preflightKey{owner: 1}
		k.digest[0] = i
		_, _, r := p.wait(context.WithValue(t.Context(), batchQueueKey{}, true), k, "", 0, func(context.Context) (*bt.PreflightResult, error) {
			started <- i
			<-wait
			return &bt.PreflightResult{Reason: "PRICE_GAP"}, nil
		})
		if r == nil || r.IsError {
			t.Fatalf("item %d rejected: %v", i, waitCode(r))
		}
		data := r.StructuredContent.(object)
		if data["sampled_at"] == nil || i > 1 && data["queue_position"] != int(i-1) {
			t.Fatalf("missing position %d: %v", i, data)
		}
	}
	select {
	case v := <-started:
		if v != 1 {
			t.Fatal(v)
		}
	case <-time.After(time.Second):
		t.Fatal("not started")
	}
	select {
	case <-started:
		t.Fatal("concurrent scans for one owner")
	case <-time.After(time.Millisecond * 25):
	}
}
