package worker

import (
	"context"
	"testing"
	"time"
)

func TestWindow(t *testing.T) {
	parent, cancel := context.WithCancel(context.Background())
	cfg := Config{JobTimeout: time.Minute, LongJob: func(context.Context, int64) bool { return true }}
	c, stop := cfg.window(parent, 2)
	defer stop()
	d, _ := c.Deadline()
	if time.Until(d) < 2*time.Hour {
		t.Fatal("long job cutoff")
	}
	cancel()
	if c.Err() != context.Canceled {
		t.Fatal("lost cancellation")
	}
}
