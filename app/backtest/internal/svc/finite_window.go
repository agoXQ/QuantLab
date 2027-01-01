package svc

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/lib/pq"

	"github.com/agoXQ/QuantLab/app/backtest/application/forward"
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	fw "github.com/agoXQ/QuantLab/app/backtest/domain/forwardwindow"
	"github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
)

type finiteCheck struct {
	facts  map[string]*fw.Facts
	roles  forward.Protected
	report forward.WindowReport
}

func observeBars(bars []marketdata.Bar, days []time.Time, f *fw.Facts) {
	i := 0
	for _, b := range bars {
		for i < len(days) && days[i].Before(b.TradeDate) {
			f.Missing = append(f.Missing, days[i].Format(time.DateOnly))
			i++
		}
		if i >= len(days) || !days[i].Equal(b.TradeDate) || b.Open <= 0 || b.Close <= 0 || b.Low <= 0 || b.High < b.Low || b.Amount < 0 || b.Volume < 0 ||
			math.IsNaN(b.Open+b.High+b.Low+b.Close+b.Amount) || math.IsInf(b.Open+b.High+b.Low+b.Close+b.Amount, 0) {
			f.InvalidReason = "invalid_input"
			return
		}
		i++
		if i == len(days) {
			f.HaltedToday = b.Halted
		}
	}
	for ; i < len(days); i++ {
		f.Missing = append(f.Missing, days[i].Format(time.DateOnly))
	}
}

func (w *finiteCheck) selectBars(ctx context.Context, tx *sql.Tx, j *job.BacktestJob, day string, bars historyBars, symbols map[string]string, batched bool) (historyBars, string, error) {
	r := &w.report
	days, err := finiteDates(ctx, tx, day, j.Config.LookbackBars, batched)
	if err != nil {
		return nil, "", err
	}
	r.First = days[0].Format(time.DateOnly)
	if err := verifyWindowDays(ctx, tx, r.First, day, batched); err != nil {
		return nil, "", err
	}
	frontier, err := strconv.ParseInt(j.DailySnapshotID, 10, 64)
	if err != nil {
		return nil, "", err
	}
	ids, revision, err := finiteListings(ctx, tx, frontier, day, symbols)
	if err != nil {
		return nil, "", err
	}
	r.Catalog = revision
	for code := range w.roles {
		if _, ok := ids[code]; !ok {
			ids[code] = finiteStock{conflict: true}
		}
	}
	facts := map[string]*fw.Facts{}
	for code, id := range ids {
		if id.retired && w.roles[code] == 0 {
			if b := bars[code]; len(b) > 0 && b[len(b)-1].TradeDate.Equal(days[len(days)-1]) {
				return nil, "", forward.MissingInput{Dependency: "证券身份"}
			}
			continue
		}
		facts[code] = &fw.Facts{Symbol: id.symbol, Listed: id.listed, First: r.First, Day: day, Roles: w.roles[code], IdentityOK: !id.conflict && !id.retired}
	}
	w.facts = facts
	codes := slices.Sorted(maps.Keys(facts))
	if batched {
		if err := w.preflight(ctx, tx, j, bars, days, codes, facts); err != nil {
			return nil, "", err
		}
	} else {
		for _, c := range codes {
			observeBars(bars[c], days, facts[c])
		}
		if err := verifyHalts(ctx, tx, r.First, day, facts, true); err != nil {
			return nil, "", err
		}
	}
	sum := sha256.New()
	fmt.Fprintf(sum, "finite-v1/%d/%s/", revision, r.First)
	selected := historyBars{}
	var identity, required bool
	for _, c := range codes {
		f := facts[c]
		d := fw.Classify(*f)
		r.Checked++
		fmt.Fprintf(sum, "%s/%s/%s/%s/%v;", d.Symbol, f.First, d.Action, d.Reason, d.Missing)
		switch d.Action {
		case fw.Include:
			if len(bars[c]) == 0 {
				return nil, "", forward.Unavailable
			}
			selected[c] = bars[c]
			if f.HaltedToday {
				r.Halted++
			} else {
				r.Eligible++
			}
		case fw.SkipIPO:
			r.New++
		case fw.SkipGap:
			r.Gaps++
		case fw.Wait:
			r.Blocked++
			identity = identity || d.Reason == "identity_unverified"
			required = required || f.Roles != 0
		}
		if d.Action == fw.SkipGap || d.Reason == "required_daily" {
			r.Items = append(r.Items, forward.WindowItem{Symbol: d.Symbol, Reason: d.Reason, Dates: d.Missing, First: f.First})
		}
	}
	if r.Blocked > 0 || r.Eligible == 0 {
		r.Result = "blocked"
		dependency := "可参与选股的行情"
		switch {
		case identity:
			dependency = "证券身份或上市资料"
		case required:
			dependency = "持仓、订单或引用所需行情"
		case r.Blocked > 0:
			dependency = "有效的窗口行情"
		}
		return nil, "", forward.MissingInput{Dependency: dependency}
	}
	r.Result = "eligible"
	return selected, fmt.Sprintf("%s/finite-v1/%x", r.Source, sum.Sum(nil)), nil
}

// Audit each batch before allowing any signals, filters or orders. Keep
// only coverage between batches; execution reloads prices in the same tx.
func (w *finiteCheck) preflight(ctx context.Context, tx *sql.Tx, j *job.BacktestJob, current historyBars, days []time.Time, codes []string, facts map[string]*fw.Facts) error {
	temp := *j
	temp.Universe = nil
	active := historyBars{}
	for _, c := range codes {
		f := facts[c]
		observeBars(current[c], days[len(days)-1:], f)
		if f.Listed > f.First || !f.IdentityOK || f.InvalidReason != "" {
			continue
		}
		temp.Universe = append(temp.Universe, c)
		active[c] = current[c]
	}
	if len(active) == 0 {
		return nil
	}
	extra := map[string]int{}
	required := len(days)
	if j.Config.FilterMode != "" {
		var err error
		extra, temp.Config.LookbackBars, err = filterPrefix(ctx, tx, w.report.Day, temp.Universe, required)
		if err != nil {
			return err
		}
	}
	h, err := buildHistory(ctx, tx, &temp, nil, active, facts, extra, required)
	if err != nil {
		return err
	}
	if err := verifyHalts(ctx, tx, h.first, h.last, facts, false); err != nil {
		return err
	}
	covered := make([]bool, len(h.dates))
	for batch := range slices.Chunk(h.codes, min(64, max(1, 100000/len(h.dates)))) {
		if err := ctx.Err(); err != nil {
			return err
		}
		part, err := h.scan(ctx, batch, facts)
		if err != nil {
			return err
		}
		if err := otherVersion(ctx, tx, batch, facts, j.DataVersion); err != nil {
			return err
		}
		for _, c := range batch {
			f := facts[c]
			if f.Listed > f.First {
				continue
			}
			for i, b := range part[c] {
				if !b.TradeDate.IsZero() && !b.Halted {
					covered[h.offsets[c]+i] = true
				}
			}
		}
	}
	for i, ok := range covered {
		if !ok && i >= len(h.dates)-required {
			return forward.MissingInput{Dependency: "历史行情批次"}
		}
	}
	return nil
}

// Probe only actual holes, in bulk. A price from another version cannot
// fill a hole and must not silently shrink the selectable universe.
func otherVersion(ctx context.Context, tx *sql.Tx, codes []string, facts map[string]*fw.Facts, version string) error {
	var stocks, dates []string
	for _, c := range codes {
		f := facts[c]
		if f.Listed > f.First {
			continue
		}
		for _, d := range f.Missing {
			stocks = append(stocks, c)
			dates = append(dates, d)
		}
	}
	if len(stocks) == 0 {
		return nil
	}
	var mismatch bool
	err := tx.QueryRowContext(ctx, `select exists(select from unnest($1::text[],$2::date[]) m(stock_code,trade_date)
 join market_bar p using(stock_code,trade_date) where p.period='day' and p.data_version<>$3
 and not exists(select from market_bar cur where cur.stock_code=m.stock_code and cur.trade_date=m.trade_date and cur.period='day' and cur.data_version=$3))`, pq.Array(stocks), pq.Array(dates), version).Scan(&mismatch)
	if err != nil {
		return err
	}
	if mismatch {
		return forward.MissingInput{Dependency: "历史行情版本"}
	}
	return nil
}
