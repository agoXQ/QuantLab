package forward

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	fw "github.com/agoXQ/QuantLab/app/backtest/domain/forwardwindow"
	"github.com/agoXQ/QuantLab/app/backtest/domain/order"
	"github.com/agoXQ/QuantLab/app/backtest/domain/portfolio"
)

type badWindowWriter struct{}

func (badWindowWriter) Write([]byte) (int, error) { return 0, errors.New("log failure") }

func TestWindowLogPages(t *testing.T) {
	old := log.Writer()
	defer log.SetOutput(old)
	for _, n := range []int{99, 100, 101, 250} {
		var dst bytes.Buffer
		log.SetOutput(&dst)
		days := make([]string, n)
		for i := range days {
			days[i] = time.Date(2026, 1, 1+i, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
		}
		r := WindowReport{Gaps: 1, Items: []WindowItem{{Symbol: "600001.SH", Dates: days}}}
		r.write(98765432, 2)
		var restored []string
		pages := strings.Split(strings.TrimSpace(dst.String()), "\n")
		for i, line := range pages {
			var msg struct {
				WindowReport
				Tracking             string
				Attempt, Part, Parts int
			}
			if err := json.Unmarshal([]byte(line[strings.Index(line, "{"):]), &msg); err != nil {
				t.Fatal(err)
			}
			if msg.Attempt != 2 || msg.Part != i+1 || msg.Parts != len(pages) || msg.Parts != (n+99)/100 || msg.Gaps != 1 || len(msg.Items[0].Dates) > 100 || msg.Tracking == "" || strings.Contains(line, "98765432") {
				t.Fatal(msg)
			}
			restored = append(restored, msg.Items[0].Dates...)
		}
		if !slices.Equal(restored, days) {
			t.Fatal(n, restored)
		}
		log.SetOutput(badWindowWriter{})
		r.write(98765432, 3)
	}
}
func TestWindowRoleSnapshot(t *testing.T) {
	var a account
	a.Port = portfolio.New(1, 100000)
	a.Port.Positions["600001"] = &portfolio.Position{Quantity: 100}
	a.Pending = []*order.Order{{StockCode: "600001"}, {StockCode: "600002"}}
	p := a.protected(&backtestjob.ExecutionPlan{References: []string{"index:000300.SH", "equity:600003.SH"}})
	delete(a.Port.Positions, "600001")
	a.Pending = nil
	if p["600001"] != fw.HeldBefore|fw.PendingAtOpen || p["600002"] != fw.PendingAtOpen || p["600003"] != fw.ExplicitEquity || len(p) != 3 {
		t.Fatal(p)
	}
	if a.protected(nil) == nil {
		t.Fatal("verified empty portfolio became unknown")
	}
}

// A failed insert after the daily mark must not leave a partial ledger.
func TestWindowAtomicFailure(t *testing.T) {
	s, p := fixture(t)
	market(s)
	create(t, s, p)
	now := s.Now().Add(time.Minute)
	s.Now = func() time.Time { return now }
	if err := s.Step(ctx); err != nil {
		t.Fatal(err)
	}
	now = time.Date(2026, 12, 21, 21, 0, 0, 0, zone)
	run := func(q string) {
		if _, err := s.DB.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	snapshot := func() string {
		var v string
		if e := s.DB.QueryRow(`select concat_ws('/',revision,due,checkpoint, (select count(*) from forward_daily),(select count(*) from forward_fills),(select count(*) from forward_events),(select jsonb_agg(payload) from forward_orders)) from forward_accounts`).Scan(&v); e != nil {
			t.Fatal(e)
		}
		return v
	}
	before := snapshot()
	run("alter table forward_fills add constraint inject_failure check(false)")
	if err := s.Step(ctx); err == nil || !strings.Contains(err.Error(), "inject_failure") {
		t.Fatal("expected injected failure", err)
	}
	if snapshot() != before {
		t.Fatal("partial settlement")
	}
	run("alter table forward_fills drop constraint inject_failure;update forward_accounts set lease_until=null")
	if err := s.Step(ctx); err != nil {
		t.Fatal(err)
	}
	after := snapshot()
	if err := s.Step(ctx); err == nil || snapshot() != after {
		t.Fatal("duplicate after lost receipt", err)
	}
	var rev, gen, days, fills int
	if err := s.DB.QueryRow("select revision,generation,(select count(*) from forward_daily),(select count(*) from forward_fills) from forward_accounts where blocked is null and lease_until is null").Scan(&rev, &gen, &days, &fills); err != nil || rev != 2 || gen != 3 || days != 2 || fills != 1 {
		t.Fatalf("bad recovery %v %s", err, fmt.Sprint(rev, gen, days, fills))
	}
}
