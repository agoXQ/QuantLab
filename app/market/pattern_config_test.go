package main

import (
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/market/internal/config"
	"github.com/zeromicro/go-zero/core/conf"
)

func TestPatternTimeout(t *testing.T) {
	var c config.Config
	if err := conf.Load("etc/market.yaml", &c); err != nil {
		t.Fatal(err)
	}
	for _, v := range c.MethodTimeouts {
		if v.FullMethod == "/market.PatternService/Screen" && v.Timeout == 5*time.Second {
			return
		}
	}
	t.Fatal("no dedicated screening timeout")
}

func TestPreviewDeadline(t *testing.T) {
	var c config.Config
	if err := conf.Load("etc/market.yaml", &c); err != nil {
		t.Fatal(err)
	}
	for _, v := range c.MethodTimeouts {
		if v.FullMethod == "/market.PatternService/Preview" && v.Timeout == 2*time.Second {
			return
		}
	}
	t.Fatal("no dedicated preview deadline")
}
