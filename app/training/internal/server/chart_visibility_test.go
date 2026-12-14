package server

import (
	"context"
	"database/sql"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	app "github.com/agoXQ/QuantLab/app/training/application/training"
	dom "github.com/agoXQ/QuantLab/app/training/domain/training"
	"github.com/agoXQ/QuantLab/app/training/internal/svc"
	"github.com/agoXQ/QuantLab/app/training/pb"
	"os"
	"testing"
	"time"
)

type sessionChartStub struct {
	app.Service
	blind bool
}

func (s sessionChartStub) ListSessionBars(ctx context.Context, uid int64, id string, before, limit int) (*app.SessionBarsResult, error) {
	return &app.SessionBarsResult{Session: &dom.Session{CreatedAt: time.Now(), Symbol: "000002", BlindMode: s.blind, CurrentBarIndex: 1, CurrentStage: dom.StageOpen, Status: dom.SessionRunning}, Bars: []dom.Bar{{BarIndex: 0, Open: 10, High: 11, Low: 9, Close: 10, TradeDate: "2019-01-03"}, {BarIndex: 1, Close: 99, TradeDate: "2025-06-06"}}}, nil
}
func TestChartVisibility(t *testing.T) {
	for _, blind := range []bool{true, false} {
		s := NewTrainingServiceServer(&svc.ServiceContext{Service: sessionChartStub{blind: blind}})
		q := &pb.ChartContextRequest{SessionId: "s", FromBar: 0, ToBar: 1, Groups: "board"}
		r, e := s.ChartContext(context.Background(), q)
		if e != nil || len(r.Rows) != 2 || r.Rows[1].Status != "restricted" || len(r.Rows[1].Values) != 0 || blind && r.Rows[0].Status != "restricted" {
			t.Fatal(r, e)
		}
		q.ToBar = 2
		if _, e := s.ChartContext(context.Background(), q); e == nil {
			t.Fatal("accepted unrevealed bars")
		}
	}
}

func TestFrozenSessionContext(t *testing.T) {
	dsn := os.Getenv("TRAINING_CHART_TEST_DSN")
	if dsn == "" {
		t.Skip("requires disposable market database")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	store, err := marketingest.Open(ctx, db, "daoshare")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	day, _ := time.Parse(time.DateOnly, "2019-01-03")
	write := func(dataset string, delay time.Duration, v map[string]any) {
		v["ts_code"] = "000002.SZ"
		v["trade_date"] = "20190103"
		if err := store.SaveWithVisibility(ctx, dataset, day, day.Add(delay), []map[string]any{v}); err != nil {
			t.Fatal(err)
		}
	}
	write("daily", time.Hour, map[string]any{"open": 10, "high": 11, "low": 9, "close": 10, "pre_close": 9, "vol": 1, "amount": 1})
	write("cyq_perf", time.Hour, map[string]any{"winner_rate": 50})
	write("cyq_perf", 48*time.Hour, map[string]any{"winner_rate": 90})
	s := NewTrainingServiceServer(&svc.ServiceContext{Service: sessionChartStub{}, MarketDataDB: db})
	q := &pb.ChartContextRequest{SessionId: "s", FromBar: 0, ToBar: 1, Groups: "chips"}
	r, e := s.ChartContext(ctx, q)
	if e != nil || r.Rows[0].Values["winner"] != 50 {
		t.Fatal("expected historical 50, excluding late revision", r, e)
	}
}
