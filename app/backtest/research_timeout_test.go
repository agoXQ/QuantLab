package main

import (
	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/zeromicro/go-zero/zrpc"
	"testing"
	"time"
)

func TestResearchTimeout(t *testing.T) {
	c := researchRPC(zrpc.RpcServerConf{Timeout: 2000, MethodTimeouts: []zrpc.MethodTimeoutConf{{FullMethod: "/other", Timeout: time.Second}}})
	if c.Timeout != 2000 || len(c.MethodTimeouts) != 5 || c.MethodTimeouts[0].Timeout != time.Second {
		t.Fatal("need two research and two forward timeouts, unrelated methods unchanged", c.MethodTimeouts)
	}
	for _, name := range []string{pb.BacktestService_Preflight_FullMethodName, pb.BacktestService_CreateFromPreview_FullMethodName} {
		found := false
		for _, m := range c.MethodTimeouts {
			if m.FullMethod == name && m.Timeout == 165*time.Second {
				found = true
			}
		}
		if !found {
			t.Error(name)
		}
	}
}
