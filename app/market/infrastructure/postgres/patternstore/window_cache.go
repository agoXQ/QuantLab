package patternstore

import (
	"context"
	"crypto/sha256"
	"fmt"
	"slices"
	"sync"
	"unsafe"
)

// WindowCache contains only the unfiltered, public pool. A returned slice
// owns its stock headers; their quote arrays are immutable after publication.
type WindowCache struct {
	mu      sync.Mutex
	key     [32]byte
	stocks  []Stock
	depth   int
	loading chan struct{}
}

func (c *WindowCache) window(ctx context.Context, k [32]byte, depth int, load func() ([]Stock, error)) ([]Stock, error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		c.mu.Lock()
		if c.stocks != nil && c.key == k && c.depth >= depth {
			out := slices.Clone(c.stocks)
			c.mu.Unlock()
			for i := range out {
				q := out[i].Quotes
				if len(q) > depth {
					out[i].Quotes = q[len(q)-depth:]
				}
			}
			return out, nil
		}
		if wait := c.loading; wait != nil {
			c.mu.Unlock()
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-wait:
				continue
			}
		}
		c.loading = make(chan struct{})
		c.mu.Unlock()
		out, err := load()
		size := cap(out) * int(unsafe.Sizeof(Stock{}))
		for _, v := range out {
			size += cap(v.Quotes)*int(unsafe.Sizeof(Quote{})) + len(v.Code) + len(v.Name) + len(v.symbol)
		}
		c.mu.Lock()
		if err == nil {
			err = ctx.Err()
		}
		if err == nil && size <= 48<<20 {
			c.depth = depth
			c.key = k
			c.stocks = slices.Clone(out)
		}
		close(c.loading)
		c.loading = nil
		c.mu.Unlock()
		return out, err
	}
}
func (s Snapshot) windowKey(stocks []Stock, end string) [32]byte {
	h := sha256.New()
	fmt.Fprintln(h, "daoshare-v2", s.Batch, end)
	for _, v := range stocks {
		fmt.Fprintf(h, "%q %q %q\n", v.Code, v.Name, v.symbol)
	}
	return [32]byte(h.Sum(nil))
}
