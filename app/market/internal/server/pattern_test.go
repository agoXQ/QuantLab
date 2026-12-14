package server

import (
	"context"
	"testing"

	"github.com/agoXQ/QuantLab/app/market/pb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestPatternInvalid(t *testing.T) {
	s := NewPatternServer(nil)
	for _, q := range []*pb.PatternQuery{{}, {Preview: &pb.PatternPreview{StockCode: "600000"}, Start: "2026-05-01", End: "2026-05-22", Weights: map[string]float64{"shape": -1}}} {
		if _, err := s.Screen(context.Background(), q); status.Code(err) != codes.InvalidArgument {
			t.Fatal(err)
		}
	}
}
