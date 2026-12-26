package server

import (
	"context"
	"database/sql"
	"io"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/internal/svc"
	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/pkg/privatecommand"
	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

func batchClient(t *testing.T, server pb.BacktestServiceServer) pb.BacktestServiceClient {
	t.Helper()
	t.Setenv("MCP_BACKTEST_SECRET", strings.Repeat("s", 32))
	l := bufconn.Listen(1 << 18)
	g := grpc.NewServer()
	pb.RegisterBacktestServiceServer(g, server)
	go g.Serve(l)
	t.Cleanup(g.Stop)
	c, e := grpc.NewClient("passthrough:///test", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return l.DialContext(ctx) }))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { c.Close() })
	return pb.NewBacktestServiceClient(c)
}
func fivePreviews() *pb.PreflightBatchRequest {
	q := &pb.PreflightBatchRequest{}
	grant := uuid.NewString()
	for i := 1; i <= 5; i++ {
		q.Items = append(q.Items, &pb.PreflightItem{Slot: uint32(i), Preview: &pb.ResearchPreview{ClientId: "c", GrantId: grant, StrategyId: int64(i)}})
	}
	return q
}
func TestPreflightBatchRejects(t *testing.T) {
	c := batchClient(t, NewBacktestServiceServer(&svc.ServiceContext{DB: &sql.DB{}}))
	for _, test := range []struct {
		name   string
		mutate func(*pb.PreflightBatchRequest)
		want   codes.Code
	}{
		{"unsigned", nil, codes.PermissionDenied},
		{"tampered", func(q *pb.PreflightBatchRequest) { q.Items[4].Preview.StrategyId++ }, codes.PermissionDenied},
		{"duplicate", func(q *pb.PreflightBatchRequest) { q.Items[2].Slot = 1 }, codes.InvalidArgument},
		{"bad slot", func(q *pb.PreflightBatchRequest) { q.Items[2].Slot = 7 }, codes.InvalidArgument},
		{"too many", func(q *pb.PreflightBatchRequest) { q.Items = append(q.Items, q.Items[:2]...) }, codes.InvalidArgument},
		{"empty", func(q *pb.PreflightBatchRequest) { q.Items = nil }, codes.InvalidArgument},
		{"grant", func(q *pb.PreflightBatchRequest) { q.Items[2].Preview.GrantId = uuid.NewString() }, codes.PermissionDenied},
		{"client", func(q *pb.PreflightBatchRequest) { q.Items[2].Preview.ClientId = "other" }, codes.PermissionDenied},
		{"retry", func(q *pb.PreflightBatchRequest) { q.Items[2].Preview.RetryOfJobId = 2 }, codes.InvalidArgument},
	} {
		t.Run(test.name, func(t *testing.T) {
			q := fivePreviews()
			ctx := t.Context()
			if test.name == "tampered" {
				ctx = privatecommand.Sign(ctx, 7, q)
			}
			if test.mutate != nil {
				test.mutate(q)
			}
			if test.name != "unsigned" && test.name != "tampered" {
				ctx = privatecommand.Sign(ctx, 7, q)
			}
			stream, err := c.PreflightBatch(ctx, q)
			if err == nil {
				_, err = stream.Recv()
			}
			if status.Code(err) != test.want {
				t.Fatalf("want %s got %v", test.want, err)
			}
		})
	}
}
func TestPreflightBatchRoutes(t *testing.T) {
	data, e := os.ReadFile("../../../../deploy/production/mcp/internal.conf")
	if e != nil {
		t.Fatal(e)
	}
	for _, method := range []string{pb.BacktestService_PreflightBatch_FullMethodName, pb.BacktestService_AcknowledgePreview_FullMethodName} {
		if strings.Count(string(data), "location = "+method+" {") != 1 {
			t.Errorf("missing exact private route %s", method)
		}
	}
}

type testBatchServer struct{ *BacktestServiceServer }

func (s testBatchServer) PreflightBatch(q *pb.PreflightBatchRequest, stream pb.BacktestService_PreflightBatchServer) error {
	return s.serveBatch(q, stream, func(ctx context.Context, owner int64, items []*pb.PreflightItem, out *previewStream) error {
		if owner != 7 {
			return denied
		}
		now := time.Now()
		out.now = func() time.Time { return now }
		for _, item := range items {
			err := out.run(item.Slot, pb.PreflightPhase_RESOLVING, func(context.Context) error { now = now.Add(100 * time.Second); return nil })
			if err != nil {
				return err
			}
		}
		for _, item := range items {
			if item.Slot == 2 {
				if err := out.finish(item.Slot, &pb.PreflightResult{Reason: "REFERENCE_GAP"}, nil); err != nil {
					return err
				}
				continue
			}
			err := out.run(item.Slot, pb.PreflightPhase_PREPARING, func(context.Context) error {
				if item.Slot == 3 {
					now = now.Add(51 * time.Second)
				}
				return nil
			})
			if err := out.finish(item.Slot, &pb.PreflightResult{PreviewId: "ok"}, err); err != nil {
				return err
			}
		}
		return nil
	})
}
func TestPreflightBatchFrames(t *testing.T) {
	c := batchClient(t, testBatchServer{NewBacktestServiceServer(&svc.ServiceContext{DB: &sql.DB{}})})
	q := fivePreviews()
	stream, e := c.PreflightBatch(privatecommand.Sign(t.Context(), 7, q), q)
	if e != nil {
		t.Fatal(e)
	}
	var active uint32
	done := make(map[uint32]bool)
	for {
		x, e := stream.Recv()
		if e == io.EOF {
			break
		}
		if e != nil {
			t.Fatal(e)
		}
		if done[x.Slot] {
			t.Fatal("late event", x)
		}
		switch x.GetPhase() {
		case pb.PreflightPhase_RESOLVING, pb.PreflightPhase_PREPARING:
			if active != 0 {
				t.Fatal("concurrent active slots", x)
			}
			active = x.Slot
		case pb.PreflightPhase_WAITING:
			if active != x.Slot {
				t.Fatal("waiting without activity", x)
			}
			active = 0
		default:
			switch x.Slot {
			case 2:
				if x.GetResult().GetReason() != "REFERENCE_GAP" {
					t.Fatal(x)
				}
			case 3:
				if x.GetErrorCode() != pb.PreflightError_DEADLINE_EXCEEDED {
					t.Fatal(x)
				}
			default:
				if x.GetResult().GetPreviewId() != "ok" {
					t.Fatal(x)
				}
			}
			done[x.Slot] = true
		}
	}
	if len(done) != 5 || active != 0 {
		t.Fatal(done, active)
	}
}
