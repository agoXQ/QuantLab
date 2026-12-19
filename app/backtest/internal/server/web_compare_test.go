package server

import (
	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"testing"
)

func TestWebComparisonOwner(t *testing.T) {
	s := &BacktestServiceServer{}
	if _, e := s.WebComparison(t.Context(), &pb.ComparisonQuery{Baseline: 1, Candidate: 2}); status.Code(e) != codes.Unauthenticated {
		t.Fatalf("no caller: %v", e)
	}
}

func TestPreviewWireCompatibility(t *testing.T) {
	f := (&pb.ResearchPreview{}).ProtoReflect().Descriptor().Fields().ByName("warmup_peers")
	if f.Number() != 12 {
		t.Fatalf("warmup_peers=%d conflicts with retry_of_job_id at 11", f.Number())
	}
}
