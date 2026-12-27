package replaymetrics

import "context"

// WindowStats contains scalars only. Observers must not keep the input or
// any array alive just to measure its size.
type WindowStats struct {
	Decoded, CarryHits                                                      int64
	FromDay, ToDay, Stocks, Rows, Capacity                                  int64
	OldRefs, Copied, Shared, Verified, Built, Misses, Allocations           int64
	Parts, Segments, Moved, Materialized, Buffered, Slots, Reserved, Reason int64
}

type windowKey struct{}
type windowSink func(string, WindowStats)

// WithWindowSink is opt-in for isolated measurements. The sink is synchronous
// and scoped to the attempt. Consumers sharing a context must serialize writes.
func WithWindowSink(ctx context.Context, sink func(string, WindowStats)) context.Context {
	return context.WithValue(ctx, windowKey{}, windowSink(sink))
}

func currentSink(ctx context.Context) windowSink {
	if ctx == nil {
		return nil
	}
	sink, _ := ctx.Value(windowKey{}).(windowSink)
	return sink
}

func HasWindowSink(ctx context.Context) bool { return currentSink(ctx) != nil }
func EmitWindow(ctx context.Context, phase string, s WindowStats) {
	if sink := currentSink(ctx); sink != nil {
		sink(phase, s)
	}
}
