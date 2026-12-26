package main

import (
	"flag"
	"fmt"
	"github.com/agoXQ/QuantLab/app/backtest/interfaces/forwardrpc"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/agoXQ/QuantLab/pkg/serveraddr"

	"github.com/gin-gonic/gin"

	httpHandler "github.com/agoXQ/QuantLab/app/backtest/interfaces/http"
	"github.com/agoXQ/QuantLab/app/backtest/internal/config"
	"github.com/agoXQ/QuantLab/app/backtest/internal/server"
	"github.com/agoXQ/QuantLab/app/backtest/internal/svc"
	"github.com/agoXQ/QuantLab/app/backtest/pb"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/service"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

var configFile = flag.String("f", "etc/backtest.yaml", "the config file")

func main() {
	flag.Parse()

	var c config.Config
	conf.MustLoad(*configFile, &c)
	ctx := svc.NewServiceContext(c)

	// gRPC server: kept for the eventual queued worker path. The MVP
	// surface is HTTP, but we keep the goctl-generated gRPC server alive
	// so service discovery (etcd) can still register the backtest service.
	s := zrpc.MustNewServer(researchRPC(c.RpcServerConf), func(grpcServer *grpc.Server) {
		pb.RegisterBacktestServiceServer(grpcServer, server.NewBacktestServiceServer(ctx))
		if ctx.Forward != nil {
			pb.RegisterForwardServiceServer(grpcServer, &forwardrpc.ForwardServer{Backend: ctx.Forward})
		}

		if c.Mode == service.DevMode || c.Mode == service.TestMode {
			reflection.Register(grpcServer)
		}
	})
	defer s.Stop()
	defer ctx.Close()

	// Listen for OS signals so we drain the worker pool before the
	// process exits; ungraceful shutdowns leave QUEUED jobs that have
	// to be reconciled at next boot.
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		fmt.Println("shutdown signal received, draining workers...")
		ctx.Close()
		s.Stop()
		os.Exit(0)
	}()

	go func() {
		gin.SetMode(gin.ReleaseMode)
		router := gin.New()
		router.Use(gin.Recovery())

		apiGroup := router.Group("/api/v1/backtests")
		handler := httpHandler.NewHandler(ctx.BacktestSvc)
		handler.RegisterRoutes(apiGroup)

		addr := serveraddr.HTTP(c.HttpPort)
		fmt.Printf("Starting HTTP server at %s...\n", addr)
		if err := http.ListenAndServe(addr, router); err != nil {
			fmt.Printf("HTTP server error: %v\n", err)
		}
	}()

	fmt.Printf("Starting rpc server at %s...\n", c.ListenOn)
	s.Start()
}

// Coverage is rechecked at commit time. Keep other RPC deadlines unchanged.
func researchRPC(c zrpc.RpcServerConf) zrpc.RpcServerConf {
	// The streaming RPC enforces an aggregate deadline and per-slot budgets.
	// zrpc method timeouts apply to unary methods only.
	c.Middlewares.StatConf.IgnoreContentMethods = append(c.Middlewares.StatConf.IgnoreContentMethods,
		pb.BacktestService_PreflightBatch_FullMethodName, pb.BacktestService_AcknowledgePreview_FullMethodName)

	for _, method := range []string{pb.ForwardService_Preview_FullMethodName, pb.ForwardService_Create_FullMethodName} {
		c.MethodTimeouts = append(c.MethodTimeouts, zrpc.MethodTimeoutConf{FullMethod: method, Timeout: 10 * time.Second})
		c.Middlewares.StatConf.IgnoreContentMethods = append(c.Middlewares.StatConf.IgnoreContentMethods, method)
	}
	for _, method := range []string{pb.BacktestService_Preflight_FullMethodName, pb.BacktestService_CreateFromPreview_FullMethodName} {
		c.MethodTimeouts = append(c.MethodTimeouts, zrpc.MethodTimeoutConf{FullMethod: method, Timeout: 165 * time.Second})
	}
	return c
}
