package patternstore

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
)

func TestWindowCache(t *testing.T) {
	var c WindowCache
	var calls atomic.Int32
	var wg sync.WaitGroup
	load := func() ([]Stock, error) { calls.Add(1); return []Stock{{Code: "688017"}}, nil }
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, e := c.window(context.Background(), [32]byte{1}, 49, load)
			if e != nil || v[0].Code != "688017" {
				t.Error("cache shared request state")
			}
			v[0].Code = ""
		}()
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatal(calls.Load())
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := c.window(ctx, [32]byte{1}, 49, load); e != context.Canceled {
		t.Fatal(e)
	}
	if _, e := c.window(context.Background(), [32]byte{2}, 49, load); e != nil || calls.Load() != 2 {
		t.Fatal("stale")
	}
}
