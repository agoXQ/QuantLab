package forward

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	fw "github.com/agoXQ/QuantLab/app/backtest/domain/forwardwindow"
)

// Protected is rebuilt per account before any opening orders are cleared.
type Protected map[string]fw.Role

func (a *account) protected(plan *backtestjob.ExecutionPlan) Protected {
	p := Protected{}
	for c := range a.Port.Positions {
		p[c] |= fw.HeldBefore
	}
	for _, o := range a.Pending {
		p[o.StockCode] |= fw.PendingAtOpen
	}
	if plan != nil {
		for _, ref := range plan.References {
			if qualified, ok := strings.CutPrefix(ref, "equity:"); ok {
				code, _, _ := strings.Cut(qualified, ".")
				p[code] |= fw.ExplicitEquity
			}
		}
	}
	return p
}

type FiniteInputs func(context.Context, *backtestjob.BacktestJob, time.Time, Protected, ConsumeClose) (string, WindowReport, error)

type WindowItem struct {
	Symbol string   `json:"symbol"`
	Reason string   `json:"reason"`
	First  string   `json:"first,omitempty"`
	Dates  []string `json:"dates"`
}
type WindowReport struct {
	Day      string       `json:"day"`
	First    string       `json:"first"`
	Last     string       `json:"last"`
	Source   string       `json:"source"`
	Catalog  int64        `json:"catalog_revision"`
	Result   string       `json:"result"`
	Checked  int          `json:"checked"`
	Eligible int          `json:"eligible"`
	New      int          `json:"new"`
	Gaps     int          `json:"gaps"`
	Halted   int          `json:"halted"`
	Blocked  int          `json:"blocked"`
	Items    []WindowItem `json:"items"`
}

// One report per attempt, not per formula or ranking pass. The report
// describes the window only; it is not a receipt for a committed close.
func (r WindowReport) write(account, generation int64) {
	const limit = 100
	n := 0
	for _, it := range r.Items {
		n += len(it.Dates)
	}
	parts := max(1, (n+limit-1)/limit)
	items := r.Items
	tracking := hash([]byte(fmt.Sprintf("forward/%d", account)))[:16]
	offset := 0
	for i := 1; i <= parts; i++ {
		r.Items = nil
		for left := limit; left > 0 && len(items) > 0; {
			it := items[0]
			end := min(len(it.Dates), offset+left)
			it.Dates = it.Dates[offset:end]
			r.Items = append(r.Items, it)
			left -= len(it.Dates)
			offset = end
			if offset == len(items[0].Dates) {
				items = items[1:]
				offset = 0
			}
		}
		b, err := json.Marshal(struct {
			Event    string `json:"event"`
			Tracking string `json:"tracking"`
			Attempt  int64  `json:"attempt"`
			Part     int    `json:"part"`
			Parts    int    `json:"parts"`
			WindowReport
		}{"forward_window_check", tracking, generation, i, parts, r})
		if err == nil {
			log.Print(string(b))
		}
	}
}

// legacyWindow validates pre-plan daily snapshots using only the frozen
// rules. Never change their saved warmup or look up a newer strategy.
func (s *Service) legacyWindow(ctx context.Context, j *backtestjob.BacktestJob) *backtestjob.ExecutionPlan {
	if s.Prepare == nil || j.Config.LookbackBars < 1 || j.Config.FilterMode != "" {
		return nil
	}
	probe := *j
	if s.Prepare(ctx, &probe) != nil || probe.Config.LookbackBars > j.Config.LookbackBars {
		return nil
	}
	p := probe.Execution
	if p == nil || p.Version != 1 || p.History || p.Sessions || len(p.References) != 0 {
		return nil
	}
	for _, field := range p.Fields {
		switch strings.ToLower(field) {
		case "open", "high", "low", "close", "vol", "volume", "amount", "pre_close":
		default:
			return nil
		}
	}
	return p
}
