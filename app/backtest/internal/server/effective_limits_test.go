package server

import (
	"encoding/json"
	"testing"

	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/report"
	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
)

func TestEffectiveLimits(t *testing.T) {
	s, db, seed, q := newBatchFixture(t)
	seed(`insert into security values(2,'000002','2021-01-01',NULL,'SZSE');
 insert into market_bar select '000002',trade_date,'day',20,20,18,20,10,200,1,'tushare-daily-raw-v1' from trading_calendar where trade_date<>'2024-03-01'`)
	mode := "research"
	x := q.Items[0].Preview
	x.Universe = []string{"000001", "000002"}
	preview := func() *pb.PreflightResult { a, _ := collectBatch(t, s, q.Items[:1]); return a[1] }
	if r := preview(); r.Reason != "PRICE_GAP" {
		t.Fatal("strict", r.Reason)
	}
	x.RunOptions = &pb.ResearchRunOptions{Version: 1, DataQualityMode: &mode}
	r := preview()
	if r.Reason != "" || r.PreviewId == "" {
		t.Fatal("excluded price prevented submission", r.Reason)
	}
	var data map[string]any
	if e := json.Unmarshal([]byte(r.SummaryJson), &data); e != nil {
		t.Fatal(e)
	}
	effective, _ := data["effective_opening_limits"].(map[string]any)
	if effective["verified_bars"] != float64(12) || effective["unverified_bars"] != float64(0) || data["opening_limits"].(map[string]any)["unverified_bars"] != float64(12) {
		t.Error("wrong effective counters", effective)
	}
	var wire []byte
	if err := db.QueryRow("select body from backtest_preflight where id=$1", r.PreviewId).Scan(&wire); err != nil {
		t.Fatal(err)
	}
	a, err := cryptPreview()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := a.Open(nil, nil, wire, []byte(r.PreviewId+r.Digest))
	if err != nil {
		t.Fatal(err)
	}
	var f frozen
	if err = json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	verify := func(want bool) {
		t.Helper()
		if ok, e := recheckPreview(t.Context(), s.svcCtx, f.Job); ok != want || e != nil {
			t.Fatal("frozen proof changed", ok, e)
		}
	}
	verify(true)
	seed("update market_ingest.daily_revision set id=2000 where trade_date='2024-04-02'")
	verify(false)
	seed("update market_ingest.daily_revision set id=1+(date '2024-04-02'-date '2023-01-01') where trade_date='2024-04-02'")
	verify(true)
	seed("update market_bar set close_price=19 where stock_code='000002' and trade_date='2024-04-04'")
	verify(false)
	seed("update market_bar set open_price=20 where stock_code='000001' and trade_date='2024-04-03'")
	if r = preview(); r.Reason != "OPENING_EVIDENCE_MISSING" || r.PreviewId != "" {
		t.Fatal("retained stock", r.Reason)
	}
	seed("delete from market_bar where trade_date='2024-03-01'")
	if r = preview(); r.Reason != "NO_COMPLETE_SAMPLE" {
		t.Fatal("empty sample", r.Reason)
	}
}

// New strict and research requests can share a batch, but only research
// should use the new three-exchange evidence during the first rollout.
func TestResearchRollout(t *testing.T) {
	s, _, seed, q := newBatchFixture(t)
	seed(`update security set exchange='BSE',stock_code='920001';
 update market_bar set stock_code='920001';
 create or replace view market_ingest.daily_revision_row as select r.id revision_id,s.stock_code||'.BJ' object_code,
 jsonb_build_object('ts_code',s.stock_code||'.BJ','trade_date',to_char(r.trade_date,'YYYYMMDD'),'up_limit',12,'down_limit',8) payload
 from market_ingest.daily_revision r cross join security s`)
	strict, research := "strict", "research"
	items := q.Items[:3]
	for _, item := range items {
		item.Preview.Universe = []string{"920001"}
	}
	items[1].Preview.RunOptions = &pb.ResearchRunOptions{Version: 1, DataQualityMode: &research}
	items[2].Preview.RunOptions = &pb.ResearchRunOptions{Version: 1, DataQualityMode: &strict}
	for _, order := range [][]*pb.PreflightItem{items, {items[1], items[2], items[0]}} {
		results, _ := collectBatch(t, s, order)
		for _, item := range order {
			r := results[item.Slot]
			if item == items[1] {
				if r.Reason != "" || r.PreviewId == "" {
					t.Fatal("research failed", r.Reason)
				}
			} else if r.Reason != "OPENING_EVIDENCE_MISSING" || r.PreviewId != "" {
				t.Errorf("strict unexpectedly used research evidence, slot=%d reason=%q", item.Slot, r.Reason)
			}
		}
	}
}

// Older reports contain only the original pool aggregate. Do not relabel
// it as a measurement of the retained sample.
func TestReportOpeningScope(t *testing.T) {
	cfg := job.DefaultConfig()
	cfg.Sample = &job.SampleSelection{RequestedCount: 2, Excluded: []string{"000002"}}
	o := &replaydata.Opening{Checked: 20}
	cfg.Sessions = &replaydata.Sessions{Opening: o}
	e := &evidence{j: &job.BacktestJob{Config: cfg}, report: &report.PerformanceReport{}, complete: true, engine: engine}
	if c := e.summary()["config"].(fields); c["effective_opening_limits"] != nil {
		t.Fatal("legacy report invented effective counts")
	}
	o.Effective = &replaydata.OpeningCounts{Checked: 12}
	if c := e.summary()["config"].(fields); c["effective_opening_limits"] == nil {
		t.Fatal("missing retained counts")
	}
	e.j.Config.Sample = nil
	if c := e.summary()["config"].(fields); c["effective_opening_limits"] != nil {
		t.Fatal("strict report included sample evidence")
	}
}
