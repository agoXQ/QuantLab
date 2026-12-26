package server

import (
	"context"
	"errors"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const slotBudget = 150 * time.Second

func (s *BacktestServiceServer) PreflightBatch(q *pb.PreflightBatchRequest, stream pb.BacktestService_PreflightBatchServer) error {
	return s.serveBatch(q, stream, s.prepareBatch)
}

// Validate the signed envelope before invoking any strategy lookup or write.
func (s *BacktestServiceServer) serveBatch(q *pb.PreflightBatchRequest, stream pb.BacktestService_PreflightBatchServer,
	prepare func(context.Context, int64, []*pb.PreflightItem, *previewStream) error) error {
	owner := s.owner(stream.Context(), q)
	if owner <= 0 {
		return denied
	}
	if len(q.Items) == 0 || len(q.Items) > 6 {
		return status.Error(codes.InvalidArgument, "invalid preview count")
	}
	slots := make(map[uint32]time.Duration, len(q.Items))
	first := q.Items[0].GetPreview()
	for _, item := range q.Items {
		slot, preview := item.GetSlot(), item.GetPreview()
		if slot < 1 || slot > 6 || slots[slot] != 0 || preview == nil || preview.RetryOfJobId != 0 && len(q.Items) != 1 {
			return status.Error(codes.InvalidArgument, "invalid preview slot")
		}
		if preview.ClientId == "" || preview.ClientId != first.ClientId || preview.GrantId != first.GrantId || uuid.Validate(preview.GrantId) != nil {
			return denied
		}
		slots[slot] = slotBudget
	}
	ctx, cancel := context.WithTimeout(stream.Context(), time.Duration(len(slots))*slotBudget)
	defer cancel()
	out := &previewStream{ctx: ctx, send: stream.Send, remaining: slots, now: time.Now}
	if err := prepare(ctx, owner, q.Items, out); err != nil {
		return err
	}
	if len(slots) > 0 {
		return status.Error(codes.Internal, "missing preview result")
	}
	return nil
}

// One owner runs serially. A slot may wait between stages while other slots
// run. Only time spent on the slot consumes its budget.
type previewStream struct {
	ctx       context.Context
	send      func(*pb.PreflightEvent) error
	remaining map[uint32]time.Duration
	now       func() time.Time
}

func (p *previewStream) phase(slot uint32, phase pb.PreflightPhase) error {
	return p.send(&pb.PreflightEvent{Slot: slot, Event: &pb.PreflightEvent_Phase{Phase: phase}})
}

func (p *previewStream) run(slot uint32, phase pb.PreflightPhase, fn func(context.Context) error) error {
	left, ok := p.remaining[slot]
	if !ok {
		return status.Error(codes.Internal, "preview already finished")
	}
	if left <= 0 {
		return context.DeadlineExceeded
	}
	if err := p.phase(slot, phase); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(p.ctx, left)
	defer cancel()
	start := p.now()
	err := fn(ctx)
	p.remaining[slot] -= p.now().Sub(start)
	if sendErr := p.phase(slot, pb.PreflightPhase_WAITING); sendErr != nil {
		return sendErr
	}
	if p.remaining[slot] <= 0 || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return context.DeadlineExceeded
	}
	return err
}

func (p *previewStream) finish(slot uint32, r *pb.PreflightResult, err error) error {
	if _, ok := p.remaining[slot]; !ok {
		return status.Error(codes.Internal, "duplicate preview result")
	}
	event := &pb.PreflightEvent{Slot: slot}
	if err == nil && r != nil {
		event.Event = &pb.PreflightEvent_Result{Result: r}
	} else {
		code := status.Code(err)
		if errors.Is(err, context.DeadlineExceeded) {
			code = codes.DeadlineExceeded
		}
		switch code {
		case codes.DeadlineExceeded, codes.Unavailable, codes.PermissionDenied:
		default:
			code = codes.Internal
		}
		event.Event = &pb.PreflightEvent_ErrorCode{ErrorCode: pb.PreflightError(code)}
	}
	if e := p.send(event); e != nil {
		return e
	}
	delete(p.remaining, slot)
	return nil
}
