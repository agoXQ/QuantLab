package server

import (
	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/pkg/privatecommand"
	"google.golang.org/grpc/metadata"
	"testing"
)

func TestPrivateCapitalSignature(t *testing.T) {
	t.Setenv("MCP_BACKTEST_SECRET", "01234567890123456789012345678901")
	fen := int64(10000000)
	q := &pb.ResearchPreview{RunOptions: &pb.ResearchRunOptions{Version: 1, InitialCapitalFen: &fen}}
	md, _ := metadata.FromOutgoingContext(privatecommand.Sign(t.Context(), 17, q))
	ctx := metadata.NewIncomingContext(t.Context(), md)
	if !privatecommand.Valid(ctx, 17, q) {
		t.Fatal("valid signature")
	}
	fen++
	if privatecommand.Valid(ctx, 17, q) {
		t.Fatal("changed amount")
	}
	q.RunOptions = nil
	if privatecommand.Valid(ctx, 17, q) {
		t.Fatal("stripped amount")
	}
}
