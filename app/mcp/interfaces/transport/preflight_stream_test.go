package transport

import (
	"context"
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	bt "github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/app/mcp/infrastructure/oauth"
	"github.com/agoXQ/QuantLab/pkg/privatecommand"
	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type mockPreviewClient struct {
	bt.BacktestServiceClient
	unary atomic.Int32
	batch atomic.Int32
	issue func(context.Context, *bt.PreflightBatchRequest) (bt.BacktestService_PreflightBatchClient, error)
}

func (m *mockPreviewClient) Preflight(ctx context.Context, q *bt.ResearchPreview, _ ...grpc.CallOption) (*bt.PreflightResult, error) {
	m.unary.Add(1)
	return nil, status.Error(codes.DeadlineExceeded, "mock")
}
func (m *mockPreviewClient) PreflightBatch(ctx context.Context, q *bt.PreflightBatchRequest, _ ...grpc.CallOption) (bt.BacktestService_PreflightBatchClient, error) {
	m.batch.Add(1)
	md, _ := metadata.FromOutgoingContext(ctx)
	return m.issue(metadata.NewIncomingContext(ctx, md), q)
}

type previewFrames struct {
	grpc.ClientStream
	frames []*bt.PreflightEvent
	err    error
}

func (p *previewFrames) Recv() (*bt.PreflightEvent, error) {
	if len(p.frames) == 0 {
		if p.err != nil {
			return nil, p.err
		}
		return nil, io.EOF
	}
	x := p.frames[0]
	p.frames = p.frames[1:]
	return x, nil
}
func newPreviewAccess(t *testing.T, client bt.BacktestServiceClient) Access {
	t.Helper()
	t.Setenv("MCP_BACKTEST_SECRET", strings.Repeat("k", 32))
	return Access{Owner: 5, Principal: oauth.Principal{Owner: 5, Grant: uuid.NewString(), Client: "batch"}, Backtest: client}
}
func previewArgs() object {
	return object{"strategy_id": "1", "version_id": "2", "start": "2025-01-01", "end": "2025-01-31", "options": object{}}
}
func TestScheduleSignedPreflight(t *testing.T) {
	seen := make(chan *bt.PreflightBatchRequest, 6)
	m := new(mockPreviewClient)
	m.issue = func(ctx context.Context, q *bt.PreflightBatchRequest) (bt.BacktestService_PreflightBatchClient, error) {
		if !privatecommand.Valid(ctx, 5, q) {
			t.Error("unsigned envelope")
		}
		if end, ok := ctx.Deadline(); !ok || time.Until(end) < 4*previewBudget || time.Until(end) > 5*previewBudget {
			t.Errorf("wrong aggregate deadline %v", end)
		}
		seen <- q
		stream := new(previewFrames)
		for _, item := range q.Items {
			stream.frames = append(stream.frames,
				&bt.PreflightEvent{Slot: item.Slot, Event: &bt.PreflightEvent_Phase{Phase: bt.PreflightPhase_RESOLVING}},
				&bt.PreflightEvent{Slot: item.Slot, Event: &bt.PreflightEvent_Phase{Phase: bt.PreflightPhase_WAITING}},
				&bt.PreflightEvent{Slot: item.Slot, Event: &bt.PreflightEvent_ErrorCode{ErrorCode: bt.PreflightError_DEADLINE_EXCEEDED}})
		}
		return stream, nil
	}
	a := newPreviewAccess(t, m)
	raw := a.batch(t.Context(), object{"previews": []any{previewArgs(), previewArgs(), previewArgs(), previewArgs(), previewArgs()}})
	rows := raw.StructuredContent.(object)["items"].([]any)
	select {
	case q := <-seen:
		if len(q.Items) != 5 {
			t.Fatal(q)
		}
		for i, item := range q.Items {
			if item.Slot != uint32(i+1) || len(item.Preview.WarmupPeers) != 5 {
				t.Fatal(item)
			}
		}
	case <-time.After(time.Second):
		t.Fatalf("wanted one signed stream, got %d unary calls", m.unary.Load())
	}
	ids := map[string]bool{}
	for _, r := range rows {
		id, _ := r.(object)["preflight_id"].(string)
		if id == "" || ids[id] {
			t.Fatal("invalid receipt", rows)
		}
		ids[id] = true
		poll := previewArgs()
		poll["options"].(object)["preflight_id"] = id
		deadline := time.Now().Add(time.Second)
		for {
			x := a.preflight(t.Context(), poll)
			if waitCode(x) == "PREFLIGHT_TIMEOUT" {
				break
			}
			if x.IsError || time.Now().After(deadline) {
				t.Fatal("lost slot", x.StructuredContent)
			}
			time.Sleep(time.Millisecond)
		}
		if code := waitCode(a.preflight(t.Context(), poll)); code != "PREFLIGHT_EXPIRED" {
			t.Fatal("replay", code)
		}
	}
	if m.batch.Load() != 1 || m.unary.Load() != 0 {
		t.Fatal(m.batch.Load(), m.unary.Load())
	}
}

func TestPreflightStreamRecovery(t *testing.T) {
	finished := &bt.PreflightEvent{Slot: 2, Event: &bt.PreflightEvent_ErrorCode{ErrorCode: bt.PreflightError_DEADLINE_EXCEEDED}}
	for _, tc := range []struct {
		name          string
		frames        []*bt.PreflightEvent
		last          error
		fallback      bool
		first, second codes.Code
	}{
		{"legacy", nil, status.Error(codes.Unimplemented, "old server"), true, codes.DeadlineExceeded, codes.DeadlineExceeded},
		{"failure", nil, status.Error(codes.Unavailable, "offline"), false, codes.Unavailable, codes.Unavailable},
		{"after final", []*bt.PreflightEvent{finished}, status.Error(codes.Unimplemented, "too late"), false, codes.Unavailable, codes.DeadlineExceeded},
		{"missing", []*bt.PreflightEvent{finished}, nil, false, codes.Unavailable, codes.DeadlineExceeded},
		{"duplicate", []*bt.PreflightEvent{finished, finished}, nil, false, codes.Unavailable, codes.DeadlineExceeded},
		{"out of range", []*bt.PreflightEvent{{Slot: 7, Event: finished.Event}}, nil, false, codes.Unavailable, codes.Unavailable},
		{"missing phase", []*bt.PreflightEvent{{Slot: 1, Event: &bt.PreflightEvent_Phase{Phase: bt.PreflightPhase_WAITING}}}, nil, false, codes.Unavailable, codes.Unavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := new(mockPreviewClient)
			m.issue = func(context.Context, *bt.PreflightBatchRequest) (bt.BacktestService_PreflightBatchClient, error) {
				return &previewFrames{frames: tc.frames, err: tc.last}, nil
			}
			a := newPreviewAccess(t, m)
			p := preflightPool{work: make(map[preflightKey]*preflightWork)}
			calls := make([]previewCall, 2)
			for i := range calls {
				calls[i] = previewCall{query: &bt.ResearchPreview{ClientId: "batch", GrantId: a.Principal.Grant}, key: preflightKey{owner: a.Owner, slot: i + 1}}
			}
			p.submit(t.Context(), calls, true, 0, a.dispatchPreviews)
			for i, want := range []codes.Code{tc.first, tc.second} {
				w := calls[i].work
				select {
				case <-w.done:
				case <-time.After(time.Second):
					t.Fatal("stuck", i)
				}
				if status.Code(w.err) != want {
					t.Fatal(i, w.err, want)
				}
			}
			if m.batch.Load() != 1 || tc.fallback && m.unary.Load() != 2 || !tc.fallback && m.unary.Load() != 0 {
				t.Fatalf("stream %d unary %d", m.batch.Load(), m.unary.Load())
			}
		})
	}
}

func TestPreflightSlotBounds(t *testing.T) {
	p := preflightPool{work: make(map[preflightKey]*preflightWork)}
	gate := make(chan struct{})
	defer close(gate)
	block := func(context.Context) (*bt.PreflightResult, error) {
		<-gate
		return &bt.PreflightResult{Reason: "PRICE_GAP"}, nil
	}
	ctx := context.WithValue(t.Context(), batchQueueKey{}, true)
	for i := 0; i < 16; i++ {
		_, _, r := p.wait(ctx, preflightKey{owner: int64(i/6 + 1), slot: i%6 + 1}, "", 0, block)
		if r == nil || r.IsError {
			t.Fatal(i, r)
		}
		if i == 5 {
			_, _, tooMany := p.wait(ctx, preflightKey{owner: 1, digest: [32]byte{1}}, "", 0, block)
			if waitCode(tooMany) != "PREFLIGHT_BUSY" {
				t.Fatal("per-owner budget")
			}
		}
	}
	if _, _, r := p.wait(ctx, preflightKey{owner: 8}, "", 0, block); waitCode(r) != "PREFLIGHT_BUSY" {
		t.Fatal("global budget")
	}
}

func TestPreflightSlotTime(t *testing.T) {
	now := time.Now()
	w := preflightWork{queued: true, changed: now}
	w.setQueued(false, now.Add(10*time.Second))
	w.setQueued(true, now.Add(25*time.Second))
	w.setQueued(false, now.Add(80*time.Second))
	if w.queueTime != 65*time.Second || w.queued {
		t.Fatal(w.queueTime)
	}
}

func TestPreflightRetryOwnSlot(t *testing.T) {
	m := new(mockPreviewClient)
	reqs := make(chan *bt.PreflightBatchRequest, 3)
	m.issue = func(ctx context.Context, q *bt.PreflightBatchRequest) (bt.BacktestService_PreflightBatchClient, error) {
		reqs <- q
		return &previewFrames{err: status.Error(codes.Unavailable, "test")}, nil
	}
	a := newPreviewAccess(t, m)
	p := preflightPool{work: make(map[preflightKey]*preflightWork)}
	calls := make([]previewCall, 3)
	for i := range calls {
		q := &bt.ResearchPreview{ClientId: "batch", GrantId: a.Principal.Grant}
		if i == 1 {
			q.RetryOfJobId = 12
		}
		calls[i] = previewCall{key: preflightKey{owner: a.Owner, slot: i + 1}, query: q}
	}
	p.submit(t.Context(), calls, true, 0, a.dispatchPreviews)
	for _, c := range calls {
		select {
		case <-c.work.done:
		case <-time.After(time.Second):
			t.Fatal("not scheduled")
		}
	}
	if len(reqs) != 2 {
		t.Fatal("wrong call count", len(reqs))
	}
	first, last := <-reqs, <-reqs
	if len(first.Items) != 2 || first.Items[0].Slot != 1 || first.Items[1].Slot != 3 || len(last.Items) != 1 || last.Items[0].Slot != 2 || last.Items[0].Preview.RetryOfJobId != 12 {
		t.Fatal(first, last)
	}
}
