package main

import (
	"context"
	"net"
	"slices"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

func TestForwardBudget(t *testing.T) {
	c := researchRPC(zrpc.RpcServerConf{Timeout: 2000})
	if len(c.MethodTimeouts) != 4 || c.Timeout != 2000 {
		t.Error("only two extra deadlines expected", c.MethodTimeouts)
	}
	for _, m := range []string{pb.ForwardService_Preview_FullMethodName, pb.ForwardService_Create_FullMethodName} {
		if !slices.ContainsFunc(c.MethodTimeouts, func(x zrpc.MethodTimeoutConf) bool { return x.FullMethod == m && x.Timeout == 10*time.Second }) {
			t.Error("missing ten seconds", m)
		}
		if !slices.Contains(c.Middlewares.StatConf.IgnoreContentMethods, m) {
			t.Error("request logged", m)
		}
	}
}

type latencyServer struct {
	pb.UnimplementedForwardServiceServer
}

func (latencyServer) Preview(ctx context.Context, in *pb.ForwardRequest) (*pb.ForwardResult, error) {
	d := 3 * time.Second
	if in.Key == "expire" {
		d = 15 * time.Second
	}
	select {
	case <-time.After(d):
		return &pb.ForwardResult{}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
func (s latencyServer) Create(ctx context.Context, in *pb.ForwardRequest) (*pb.ForwardResult, error) {
	return s.Preview(ctx, in)
}
func TestForwardWire(t *testing.T) {
	l, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	addr := l.Addr().String()
	l.Close()
	c := zrpc.RpcServerConf{Timeout: 2000, ListenOn: addr}
	c.Name = "forward-wire"
	s, e := zrpc.NewServer(researchRPC(c), func(g *grpc.Server) { pb.RegisterForwardServiceServer(g, latencyServer{}) })
	if e != nil {
		t.Fatal(e)
	}
	go s.Start()
	defer s.Stop()
	conn, e := grpc.NewClient("passthrough:///"+addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if e != nil {
		t.Fatal(e)
	}
	defer conn.Close()
	cli := pb.NewForwardServiceClient(conn)
	ctx, stop := context.WithTimeout(context.Background(), 14*time.Second)
	defer stop()
	t.Run("calls", func(t *testing.T) {
		for name, call := range map[string]func(context.Context, *pb.ForwardRequest, ...grpc.CallOption) (*pb.ForwardResult, error){"preview": cli.Preview, "create": cli.Create} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				if _, e := call(ctx, &pb.ForwardRequest{}, grpc.WaitForReady(true)); e != nil {
					t.Fatal(e)
				}
			})
		}
		t.Run("caller_cancel", func(t *testing.T) {
			t.Parallel()
			c, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
			defer cancel()
			start := time.Now()
			_, err := cli.Create(c, &pb.ForwardRequest{}, grpc.WaitForReady(true))
			if status.Code(err) != codes.DeadlineExceeded || time.Since(start) > time.Second {
				t.Fatal("caller deadline ignored", err)
			}
		})
		t.Run("deadline", func(t *testing.T) {
			t.Parallel()
			start := time.Now()
			_, err := cli.Create(ctx, &pb.ForwardRequest{Key: "expire"}, grpc.WaitForReady(true))
			elapsed := time.Since(start)
			if status.Code(err) != codes.DeadlineExceeded || elapsed < 9900*time.Millisecond || elapsed > 13*time.Second {
				t.Fatal(elapsed, err)
			}
		})
	})
}
