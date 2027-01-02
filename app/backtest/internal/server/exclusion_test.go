package server

import (
	"database/sql"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/agoXQ/QuantLab/app/backtest/domain/report"
	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/pkg/privatecommand"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func flaggedFixture(t *testing.T) (*BacktestServiceServer, *sql.DB, func(string, ...any), *pb.PreflightBatchRequest) {
	s, db, seed, q := newBatchFixture(t)
	seed(`insert into security values(2,'000792','2020-01-01',null,'SZSE',true),(3,'600145','2020-01-01','2024-04-03','SSE',true)`)
	q.Items[0].Preview.Universe = []string{"000001", "000792", "600145"}
	return s, db, seed, q
}

func TestFlagPool(t *testing.T) {
	s, _, _, q := flaggedFixture(t)
	for _, mode := range []string{"strict", "research"} {
		x := q.Items[0].Preview
		x.RunOptions = &pb.ResearchRunOptions{Version: 1, DataQualityMode: &mode}
		results, m := collectBatch(t, s, q.Items[:1])
		if r := results[1]; r.Reason != "" || r.PreviewId == "" || m["source_rows"] != 72 {
			t.Errorf("%s: %s rows=%d", mode, r.Reason, m["source_rows"])
		}
	}
}
func TestFlagEmpty(t *testing.T) {
	s, _, seed, q := flaggedFixture(t)
	q.Items[0].Preview.Universe = []string{"000792"}
	a, m := collectBatch(t, s, q.Items[:2])
	if r := a[1]; r.Reason != "ALL_SECURITIES_EXCLUDED" || r.PreviewId != "" || a[2].PreviewId == "" || m["source_scans"] != 1 {
		t.Errorf("reason=%s scans=%v", r.Reason, m["source_scans"])
	}
	seed("alter table security drop column backtest_excluded")
	x := q.Items[1].Preview
	if r, e := batchClient(t, s).Preflight(privatecommand.Sign(t.Context(), 7, x), x); status.Code(e) != codes.Unavailable || r != nil {
		t.Fatal("missing flag column must block")
	}
}
func TestFlagCoverage(t *testing.T) {
	s, _, seed, q := flaggedFixture(t)
	seed(`insert into security values(4,'000002','2021-01-01',NULL,'SZSE');
 insert into market_bar select '000002',trade_date,'day',20,20,18,20,10,200,1,'tushare-daily-raw-v1' from trading_calendar where trade_date<>'2024-03-01'`)
	x := q.Items[0].Preview
	x.Universe = []string{"000001", "000002", "000792"}
	check := func(want string) *pb.PreflightResult {
		t.Helper()
		a, _ := collectBatch(t, s, q.Items[:1])
		r := a[1]
		if r.Reason != want || (r.PreviewId == "") != (want != "") {
			t.Fatalf("got %q want %q", r.Reason, want)
		}
		return r
	}
	check("PRICE_GAP")
	mode := "research"
	x.RunOptions = &pb.ResearchRunOptions{Version: 1, DataQualityMode: &mode}
	r := check("")
	var d struct {
		Excluded []string `json:"excluded_symbols"`
	}
	if e := json.Unmarshal([]byte(r.SummaryJson), &d); e != nil || !slices.Equal(d.Excluded, []string{"000002"}) {
		t.Errorf("wrong daily gaps %v %v", d, e)
	}
	seed("update market_bar set open_price=20 where stock_code='000001' and trade_date='2024-04-03'")
	check("OPENING_EVIDENCE_MISSING")
	seed("delete from market_bar where trade_date='2024-03-01'")
	check("NO_COMPLETE_SAMPLE")
}
func TestFlagDisclosure(t *testing.T) {
	s, _, _, q := flaggedFixture(t)
	x := q.Items[0].Preview
	r, e := batchClient(t, s).Preflight(privatecommand.Sign(t.Context(), 7, x), x)
	if e != nil {
		t.Fatal(e)
	}
	var data struct {
		Requested []string `json:"requested_universe"`
		Effective []string `json:"universe"`
		Proof     struct {
			N        int      `json:"candidate_count"`
			Excluded []string `json:"excluded_symbols"`
		} `json:"backtest_exclusion"`
	}
	if json.Unmarshal([]byte(r.SummaryJson), &data) != nil || data.Proof.N != 3 || !slices.Equal(data.Proof.Excluded, x.Universe[1:]) || !slices.Equal(data.Requested, x.Universe) || !slices.Equal(data.Effective, x.Universe[:1]) {
		t.Fatalf("missing disclosure %+v", data)
	}
}
func TestFlagSubmit(t *testing.T) {
	for _, change := range []string{"000001", "000792", "600145"} {
		t.Run(change, func(t *testing.T) {
			s, db, seed, q := flaggedFixture(t)
			x := q.Items[0].Preview
			client := batchClient(t, s)
			x.Universe = []string{"000001", "000792"}
			mode := "research"
			x.RunOptions = &pb.ResearchRunOptions{Version: 1, DataQualityMode: &mode}
			a, _ := collectBatch(t, s, q.Items[:1])
			r := a[1]
			if r.PreviewId == "" {
				t.Fatal("preview", r.Reason)
			}

			ack := &pb.PreviewAcknowledgement{PreviewId: r.PreviewId, GrantId: x.GrantId, ClientId: "c", Digest: r.Digest}
			if got, e := client.AcknowledgePreview(privatecommand.Sign(t.Context(), 7, ack), ack); e != nil || !got.GetAcknowledged() {
				t.Fatal("ack", e)
			}
			seed("update security set backtest_excluded=not backtest_excluded where stock_code=$1", change)
			cmd := &pb.ResearchCommand{Action: "backtest_run", CommandId: uuid.NewString(), PreviewId: r.PreviewId, GrantId: x.GrantId, ClientId: "c", Digest: r.Digest, AcceptedMs: acceptedAtDB(t, db)}
			receipt, e := client.CreateFromPreview(privatecommand.Sign(t.Context(), 7, cmd), cmd)
			want := "PREVIEW_CHANGED"
			if change == "600145" {
				want = ""
			}
			if e != nil || receipt == nil || receipt.Reason != want {
				t.Fatalf("want %q got %v err=%v", want, receipt, e)
			}
			if want != "" {
				var n int
				if err := db.QueryRow("select count(*) from backtest_job").Scan(&n); err != nil || n != 0 {
					t.Fatal("stale preview inserted job", n, err)
				}
				return
			}
			// A previously accepted input must retry even when live flags cannot be read.
			seed("alter table security drop column backtest_excluded")
			if _, err := db.Exec("update backtest_job set status='FAILED' where id=$1", receipt.JobId); err != nil {
				t.Fatal(err)
			}
			x.RetryOfJobId = receipt.JobId
			x.RunOptions = nil
			x.Universe = nil
			retry, err := client.Preflight(privatecommand.Sign(t.Context(), 7, x), x)
			if err != nil || retry.PreviewId == "" || !strings.Contains(retry.SummaryJson, `"excluded_symbols":["000792"]`) {
				t.Fatal("retry lost snapshot", retry.GetReason(), err)
			}

		})
	}
}
func TestFlagReport(t *testing.T) {
	s, db, _, q := flaggedFixture(t)
	mode := "research"
	q.Items[0].Preview.RunOptions = &pb.ResearchRunOptions{Version: 1, DataQualityMode: &mode}
	a, _ := collectBatch(t, s, q.Items[:1])
	r := a[1]
	var wire []byte
	if e := db.QueryRow("select body from backtest_preflight where id=$1", r.PreviewId).Scan(&wire); e != nil {
		t.Fatal(e)
	}
	cipher, e := cryptPreview()
	if e != nil {
		t.Fatal(e)
	}
	raw, e := cipher.Open(nil, nil, wire, []byte(r.PreviewId+r.Digest))
	if e != nil {
		t.Fatal(e)
	}
	var f frozen
	if e = json.Unmarshal(raw, &f); e != nil {
		t.Fatal(e)
	}
	x := &evidence{j: f.Job, report: &report.PerformanceReport{}, complete: true, engine: engine}
	if x.summary()["config"].(fields)["backtest_exclusion"] == nil || !slices.Equal(f.Job.Universe, []string{"000001"}) {
		t.Fatal("missing frozen exclusion in report")
	}
}
