package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/agoXQ/QuantLab/app/training/internal/config"
	"github.com/agoXQ/QuantLab/app/training/internal/server"
	"github.com/agoXQ/QuantLab/app/training/internal/svc"
	"github.com/agoXQ/QuantLab/app/training/pb"
	authmiddleware "github.com/agoXQ/QuantLab/app/user/interfaces/middleware"
	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/service"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

var configFile = flag.String("f", "etc/training.yaml", "the config file")

func main() {
	flag.Parse()

	var c config.Config
	conf.MustLoad(*configFile, &c)
	ctx := svc.NewServiceContext(c)

	s := zrpc.MustNewServer(c.RpcServerConf, func(grpcServer *grpc.Server) {
		pb.RegisterTrainingServiceServer(grpcServer, server.NewTrainingServiceServer(ctx))
		if c.Mode == service.DevMode || c.Mode == service.TestMode {
			reflection.Register(grpcServer)
		}
	})
	s.AddUnaryInterceptors(authmiddleware.GRPCAuth(nil))
	defer s.Stop()
	defer ctx.Close()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		fmt.Println("shutdown signal received, releasing training resources...")
		ctx.Close()
		s.Stop()
		os.Exit(0)
	}()

	fmt.Printf("Starting training rpc server at %s...\n", c.ListenOn)
	s.Start()
}
