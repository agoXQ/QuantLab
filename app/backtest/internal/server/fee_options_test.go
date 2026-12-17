package server

import (
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/pkg/privatecommand"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/proto"
	"testing"
	"time"
)

func TestPrivateFeeOptions(t *testing.T) {
	t.Setenv("MCP_BACKTEST_SECRET", "01234567890123456789012345678901")
	day := time.Date(2024, 1, 8, 0, 0, 0, 0, time.UTC)
	o := &pb.ResearchRunOptions{Version: 1, CommissionPpm: proto.Int64(200), MinCommissionFen: proto.Int64(0), SlippagePpm: proto.Int64(1000), StampDutyMode: proto.String("historical")}
	c := job.DefaultConfig()
	s := map[string]string{}
	capital, ok := applyResearchOptions(o, &c, day, day, s)
	if !ok || capital != 1000000 || s["capital"] != "" || s["commission_rate"] != "options" || c.MinCommission != 0 || c.CommissionRate != 0.0002 || c.SlippageRate != 0.001 || c.StampDutyVersion != job.HistoricalStampDutyVersion || c.StampDutyRate != 0 {
		t.Fatal(capital, c, s)
	}
	q := &pb.ResearchPreview{RunOptions: o}
	md, _ := metadata.FromOutgoingContext(privatecommand.Sign(t.Context(), 17, q))
	ctx := metadata.NewIncomingContext(t.Context(), md)
	if !privatecommand.Valid(ctx, 17, q) {
		t.Fatal("valid fees")
	}
	o.CommissionPpm = proto.Int64(201)
	if privatecommand.Valid(ctx, 17, q) {
		t.Fatal("fee tampering")
	}
	if _, ok := applyResearchOptions(o, &c, day, day.AddDate(5, 0, 0), map[string]string{}); ok {
		t.Fatal("outside schedule")
	}
	for _, bad := range []*pb.ResearchRunOptions{{Version: 1}, {Version: 1, StampDutyMode: proto.String("historical"), StampDutyPpm: proto.Int64(500)}, {Version: 1, CommissionPpm: proto.Int64(0)}, {Version: 1, MinCommissionFen: proto.Int64(-1)}, {Version: 1, SlippagePpm: proto.Int64(1000000)}} {
		if _, ok := applyResearchOptions(bad, &c, day, day, map[string]string{}); ok {
			t.Fatal("accepted bad options", bad)
		}
	}
}
