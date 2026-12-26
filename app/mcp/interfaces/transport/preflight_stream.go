package transport

import (
	"context"
	"io"
	"log"
	"time"

	bt "github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/pkg/privatecommand"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

// A retry reissues an existing input and cannot participate in preparation.
// Keep its original ordinal even when it travels in a one-slot request.
func (a Access) dispatchPreviews(p *preflightPool, work []*preflightWork) {
	var groups [][]*preflightWork
	current := -1
	for _, w := range work {
		if w.query.RetryOfJobId != 0 {
			groups = append(groups, []*preflightWork{w})
		} else {
			if current < 0 {
				current = len(groups)
				groups = append(groups, nil)
			}
			groups[current] = append(groups[current], w)
		}
	}
	for _, group := range groups {
		a.sendPreviews(p, group)
	}
}

func (a Access) sendPreviews(p *preflightPool, work []*preflightWork) {
	unresolved := make(map[uint32]*preflightWork, len(work))
	q := new(bt.PreflightBatchRequest)
	for _, w := range work {
		slot := uint32(max(w.key.slot, 1))
		unresolved[slot] = w
		q.Items = append(q.Items, &bt.PreflightItem{Slot: slot, Preview: w.query})
	}
	if len(work) > 1 && proto.Size(q) > 4<<20 {
		log.Printf("splitting oversized preflight envelope (%d slots)", len(work))
		for _, w := range work {
			a.sendPreviews(p, []*preflightWork{w})
		}
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(len(work))*previewBudget)
	defer cancel()
	stream, err := a.Backtest.PreflightBatch(privatecommand.Sign(ctx, a.Owner, q), q)
	received := false
	var active uint32
	for err == nil && len(unresolved) > 0 {
		var event *bt.PreflightEvent
		event, err = stream.Recv()
		if err != nil {
			break
		}
		received = true
		err = p.applyFrame(unresolved, &active, event)
	}
	if err == nil {
		return
	}
	if !received && status.Code(err) == codes.Unimplemented {
		// A pre-upgrade server cannot have accepted the request.
		log.Printf("falling back to legacy preflight (%d slots)", len(work))
		for _, w := range work {
			p.mu.Lock()
			w.setQueued(false, time.Now())
			p.mu.Unlock()
			single, stop := context.WithTimeout(ctx, previewBudget)
			r, e := a.Backtest.Preflight(privatecommand.Sign(single, a.Owner, w.query), w.query)
			stop()
			p.complete(w, r, e, false)
		}
		return
	}
	if err == io.EOF || status.Code(err) != codes.DeadlineExceeded && status.Code(err) != codes.PermissionDenied {
		err = status.Error(codes.Unavailable, "incomplete preview stream")
	}
	for _, w := range unresolved {
		p.complete(w, nil, err, false)
	}
}

func (p *preflightPool) applyFrame(pending map[uint32]*preflightWork, active *uint32, x *bt.PreflightEvent) error {
	invalid := func() error { return status.Error(codes.Unavailable, "invalid preview frame") }
	w := pending[x.GetSlot()]
	if w == nil {
		return invalid()
	}
	var r *bt.PreflightResult
	var err error
	switch ev := x.Event.(type) {
	case *bt.PreflightEvent_Phase:
		switch ev.Phase {
		case bt.PreflightPhase_RESOLVING, bt.PreflightPhase_PREPARING, bt.PreflightPhase_PUBLISHING:
			if *active != 0 {
				return invalid()
			}
			*active = x.Slot
		case bt.PreflightPhase_WAITING:
			if *active != x.Slot {
				return invalid()
			}
			*active = 0
		default:
			return invalid()
		}
		p.mu.Lock()
		w.setQueued(*active == 0, time.Now())
		p.mu.Unlock()
		return nil
	case *bt.PreflightEvent_Result:
		r = ev.Result
		if r == nil {
			return invalid()
		}
	case *bt.PreflightEvent_ErrorCode:
		switch ev.ErrorCode {
		case bt.PreflightError_PERMISSION_DENIED, bt.PreflightError_DEADLINE_EXCEEDED:
			err = status.Error(codes.Code(ev.ErrorCode), "preview failed")
		case bt.PreflightError_INTERNAL, bt.PreflightError_UNAVAILABLE:
			err = status.Error(codes.Unavailable, "preview failed")
		default:
			return invalid()
		}
	default:
		return invalid()
	}
	if *active == x.Slot {
		*active = 0
	}
	delete(pending, x.Slot)
	p.complete(w, r, err, true)
	return nil
}
