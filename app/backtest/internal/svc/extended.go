package svc

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lib/pq"

	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/formula/domain/ast"
	domain "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	fn "github.com/agoXQ/QuantLab/app/formula/domain/function"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	ev "github.com/agoXQ/QuantLab/app/formula/infrastructure/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/research"
	"github.com/agoXQ/QuantLab/app/market/domain/accountdata"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/accountstore"
	ingest "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"github.com/agoXQ/QuantLab/pkg/formulaprofile"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
)

// freezeExtended resolves all third-phase inputs from one immutable frontier.
// Only the account grant is pinned, never a copy of private portfolio contents.
func freezeExtended(ctx context.Context, db snapshotReader, j *job.BacktestJob, data *replaydata.Snapshot, report *research.Report, required int, frontier int64, legacy bool) ([]string, string, error) {
	fields := report.Fields
	ctx, err := formulaprofile.With(ctx, j.FormulaProfile)
	if err != nil {
		return nil, "PROFILE_RETIRED", nil
	}
	ctx = domain.WithDailySnapshot(ctx, j.DailySnapshotID)
	port := dataport.NewPublishedReader(db)
	x := &replaydata.Extended{Blocks: map[string]*domain.BlockDay{}, Names: map[string]map[string]string{}, Reports: map[string]map[string]string{}}
	data.Extended = x
	compiler, _ := buildFormulaStackWithDailyFields(true)
	var q domain.BlockQuery
	var sectors []string
	var company domain.CompanyQuery
	company.MergedEvents = report.Version == research.Version && !legacy
	var blocks, dividends []*ast.FunctionCall
	var names, labels, private []string
	var universeNames bool
	var account bool
	crossNeeds := map[string][]string{}
	var crossPoints []domain.CrossFieldPoint
	cfg := j.Config
	for _, rule := range research.Rules(j.Formula, cfg.BuyRule, cfg.SellRule, cfg.RiskRule, cfg.RebalanceRule, cfg.PositionRule, cfg.RankingRule, cfg.TradingPlan) {
		if strings.TrimSpace(rule.Text) == "" {
			continue
		}
		compiled, e := compiler.Compile(ctx, rule.Text)
		if e != nil || compiled == nil || !compiled.Valid {
			return nil, "FORMULA_INVALID", nil
		}
		for _, c := range ev.ReplayCalls(compiled.SourceAST) {
			if !slices.Contains(fields, "snapshot:extended:"+c.Name) {
				continue
			}
			switch c.Name {
			case "ZDBLOCK", "ZHBLOCK", "ZDBLOCKNUM", "ZHBLOCKNUM", "TOKENWORD":
				account = true
				x.AccountMode = replaydata.FixedAccountMode
			case "STKNAME", "NAMELIKE", "NAMEINCLUDE":
				universeNames = true
				names = append(names, j.Universe...)
			case "GETNAMEOFCODE":
				v := ev.ReplayName(c)
				if v == "" {
					return nil, "STATIC_SECURITY_REQUIRED", nil
				}
				names = append(names, v)
			case "MAINBUSINESS":
				company.Reports = true
			case "SPLIT", "SPLITBARS":
				company.Events = true
				company.IncludeEarlierEvents = true
				dividends = append(dividends, c)
			default:
				if c.Name == "INBLOCK" || c.Name == "BLOCKSETNUM" || c.Name == "INSUM" || c.Name == "INSORT" || c.Name == "HORCALC" {
					l, ok := c.Args[0].(*ast.StringLiteral)
					if !ok {
						return nil, "BLOCK_LABEL_REQUIRED", nil
					}
					if c.Name == "HORCALC" {
						if cols := ev.ReplayCrossFields(c); len(cols) > 0 {
							crossNeeds[l.Value] = append(crossNeeds[l.Value], cols...)
						}
					}
					if strings.HasPrefix(l.Value, "MY.") {
						account = true
						private = append(private, strings.TrimPrefix(l.Value, "MY."))
						if c.Name != "INBLOCK" && c.Name != "BLOCKSETNUM" {
							labels = append(labels, l.Value)
						}
						continue
					}
					if !legacy && report.Version == "daily-dependencies-v8" && (strings.HasPrefix(l.Value, "GN.") || strings.HasPrefix(l.Value, "HY.")) {
						sectors = append(sectors, l.Value)
						q.Datasets = append(q.Datasets, "dc_index", "dc_member")
						if c.Name == "INBLOCK" || c.Name == "BLOCKSETNUM" {
							blocks = append(blocks, c)
						} else {
							labels = append(labels, l.Value)
							q.AllMembers = true
						}
						continue
					}
					if c.Name != "INBLOCK" && c.Name != "BLOCKSETNUM" {
						labels = append(labels, l.Value)
						q.MemberLabels = append(q.MemberLabels, strings.TrimPrefix(strings.TrimPrefix(l.Value, "GN."), "HY."))
						q.AllMembers = true
						q.Datasets = append(q.Datasets, "tdx_index", "tdx_member", "index_weight", "index_member_all", "stock_basic")
						continue
					}
				}
				def, ok := fn.TDXBlock(c.Name)
				if !ok || fn.ValidateTDXBlock(c) != nil {
					return nil, "FORMULA_INVALID", nil
				}
				blocks = append(blocks, c)
				q.Datasets = append(q.Datasets, def.DataDependencies...)
				if c.Name == "INDEXADV" || c.Name == "ADVANCE" || c.Name == "DECLINE" {
					q.Widths = true
				}
			}
		}
	}
	if frontier <= 0 && (len(q.Datasets) > 0 || len(names) > 0 || company.Events || company.Reports) {
		return nil, "DEPENDENCY_UNVERIFIED", nil
	}
	// A fixed index has one quote per session, independent of the stock.
	// Keep all per-security limits for automatic market selection and mixed calls.
	blockCodes := j.Universe
	fixedIndex := !legacy && len(blocks) > 0 && len(labels) == 0 && len(names) == 0 && !account && !company.Events && !company.Reports
	for _, call := range blocks {
		if call.Name != "MAINZSHQ" {
			fixedIndex = false
			break
		}
		index, field := ev.ReplayQuote("", call)
		if field != "close" || index == "" {
			fixedIndex = false
			break
		}
	}
	// An explicit GETNAMEOFCODE needs only the named symbols per day.
	// Mixed rules and legacy snapshots retain the full guard.
	if !legacy && len(names) > 0 && !universeNames && len(blocks) == 0 && len(labels) == 0 && !account && !company.Events && !company.Reports {
		blockCodes = nil
	}
	if fixedIndex && len(blockCodes) > 0 {
		blockCodes = blockCodes[:1]
	}
	// Explicit index codes do not use the exchange of the stock being scored.
	// Automatic market selection and every mixed block retain the alias check.
	if !fixedIndex {
		x.Aliases, err = port.ReplayAliases(ctx, j.Universe)
		if err != nil {
			return nil, "", err
		}
		for _, code := range j.Universe {
			if !strings.Contains(code, ".") && x.Aliases[code] == "" {
				return nil, "AMBIGUOUS_SECURITY", nil
			}
		}
	}
	rows, e := db.QueryContext(ctx, `with prior as(select trade_date from trading_calendar where is_open and trade_date<$1 order by trade_date desc limit $3) select trade_date from prior union all select trade_date from trading_calendar where is_open and trade_date between $1 and $2 order by trade_date`, j.Range.Start.Format(time.DateOnly), j.Range.End.Format(time.DateOnly), max(0, j.Config.LookbackBars-1))
	if e != nil {
		return nil, "", e
	}
	for rows.Next() {
		var d time.Time
		if e := rows.Scan(&d); e != nil {
			rows.Close()
			return nil, "", e
		}
		q.Days = append(q.Days, d)
	}
	rows.Close()
	if e = rows.Err(); e != nil {
		return nil, "", e
	}
	if len(q.Days) == 0 {
		return nil, "CALENDAR_GAP", nil
	}
	if len(q.Days)*len(blockCodes) > 1000000 || len(q.Days)*len(names) > 1000000 {
		return nil, "SNAPSHOT_LIMIT", nil
	}
	if !fixedIndex {
		q.Codes = blockCodes
	}
	slices.Sort(names)
	names = slices.Compact(names)
	var keys []domain.SecurityNameKey
	var cutoffs []time.Time
	for _, d := range q.Days {
		cutoffs = append(cutoffs, ingest.VisibilityCutoff(d))
		for _, code := range names {
			keys = append(keys, domain.SecurityNameKey{Code: code, Day: d})
		}
		if company.Events || company.Reports {
			for _, code := range j.Universe {
				company.Points = append(company.Points, domain.CompanyPoint{Code: code, Day: d})
			}
		}
	}
	var targets []string
	if account {
		rev, e := strconv.ParseInt(j.AccountSnapshotID, 10, 64)
		if e != nil || rev <= 0 || j.UserID <= 0 {
			return nil, "ACCOUNT_UNAVAILABLE", nil
		}
		if x.AccountMode != "" {
			if _, err := accountstore.Fixed(ctx, db, j.UserID, rev, false, false); err != nil {
				return nil, "ACCOUNT_UNAVAILABLE", nil
			}
		}
		if len(private) > 0 {
			values, _, e := accountstore.ReadAt(ctx, db, j.UserID, &rev, cutoffs)
			if e != nil || len(values) != len(cutoffs) {
				return nil, "ACCOUNT_UNAVAILABLE", nil
			}
			for i, v := range values {
				if v == nil {
					return nil, "ACCOUNT_UNAVAILABLE", nil
				}
				for _, label := range private {
					members, ok := v.Blocks[label]
					if !ok {
						return nil, "ACCOUNT_UNAVAILABLE", nil
					}
					if slices.Contains(labels, "MY."+label) {
						targets = append(targets, members...)
						if len(crossNeeds["MY."+label]) > 0 {
							for _, code := range members {
								crossPoints = append(crossPoints, domain.CrossFieldPoint{Code: code, Date: q.Days[i].Format(time.DateOnly)})
							}
						}
					}
				}
			}
		}
		x.Owner = j.UserID
		x.Grant = rev
	}
	if len(keys) > 0 {
		values, e := port.LoadSecurityNames(ctx, j.Range.End, keys)
		if e != nil {
			return nil, "", e
		}
		for _, k := range keys {
			day := k.Day.Format(time.DateOnly)
			if values[k] == "" {
				return nil, "NAME_HISTORY_GAP", nil
			}
			if x.Names[day] == nil {
				x.Names[day] = map[string]string{}
			}
			x.Names[day][k.Code] = values[k]
		}
	}
	if len(company.Points) > 0 {
		values, e := port.LoadCompanyData(ctx, j.Range.End, company)
		if e != nil {
			return nil, "", e
		}
		if j.Config.ResearchIndex {
			if err := reconstructDisclosures(ctx, db, frontier, company, values, data); err != nil {
				return nil, "", err
			}
		}
		for _, p := range company.Points {
			day := p.Day.Format(time.DateOnly)
			if company.Reports {
				if values.Reports[p] == "" {
					return nil, "DISCLOSURE_GAP", nil
				}
				if x.Reports[day] == nil {
					x.Reports[day] = map[string]string{}
				}
				x.Reports[day][p.Code] = values.Reports[p]
			}
			for _, c := range dividends {
				if values.EventStart == "" {
					return nil, "DIVIDEND_GAP", nil
				}
				date, ok := ev.ReplayDividend(ctx, values, p.Code, p.Day, c)
				if !ok {
					return nil, "DIVIDEND_GAP", nil
				}
				if c.Name == "SPLITBARS" {
					d, _ := time.Parse(time.DateOnly, date)
					n := int(j.Range.Start.Sub(d).Hours()/24) + max(1, required)
					if n > 10000 {
						return nil, "SNAPSHOT_LIMIT", nil
					}
					j.Config.LookbackBars = max(j.Config.LookbackBars, n)
				}
			}
		}
		if company.Events {
			values.Reports = nil
			values.Factors = nil
			x.Events = &replaydata.Distributions{Calendar: values.Calendar, Events: values.Events, AnchorCutoff: values.AnchorCutoff, EventStart: values.EventStart, Aliases: values.Aliases}
		}
	}
	if len(q.Datasets) > 0 {
		if len(q.Days) > 10000 {
			return nil, "SNAPSHOT_LIMIT", nil
		}
		slices.Sort(q.Datasets)
		q.Datasets = slices.Compact(q.Datasets)
		var bindings map[string]string
		if len(sectors) > 0 {
			start := slices.IndexFunc(q.Days, func(d time.Time) bool { return d.Format(time.DateOnly) >= j.Range.Start.Format(time.DateOnly) })
			if start < 0 {
				return nil, "CALENDAR_GAP", nil
			}
			date := q.Days[start]
			catalog, e := port.LoadReplayBlockDays(ctx, j.Range.End, domain.BlockQuery{Days: []time.Time{date}, Datasets: []string{"dc_index"}}, legacy)
			if e != nil {
				return nil, "", e
			}
			bindings = map[string]string{}
			for _, label := range sectors {
				id := ev.BindSector(catalog[date], label)
				if id == "" {
					return nil, "BLOCK_HISTORY_GAP", nil
				}
				bindings[label] = id
				q.MemberLabels = append(q.MemberLabels, id)
			}
		}
		totalBytes := 0
		for batch := range slices.Chunk(q.Days, 16) {
			part := q
			part.Days = batch
			days, e := port.LoadReplayBlockDays(ctx, j.Range.End, part, legacy)
			if e != nil {
				return nil, "", e
			}
			if j.Config.ResearchIndex && (slices.Contains(q.Datasets, "index_daily") || slices.Contains(q.Datasets, "index_daily_major")) {
				if err := pairedBlockQuotes(ctx, db, frontier, blocks, batch, j.Universe, x.Aliases, days, data); err != nil {
					return nil, "", err
				}
			}
			for _, d := range batch {
				day := days[d]
				gap := func(reason, failed string) ([]string, string, error) {
					err := describeBlockGap(ctx, db, frontier, d, q.Datasets, report, failed)
					return nil, reason, err
				}
				if day == nil && (slices.Contains(fields, "snapshot:extended:ZSBLOCKNUM") || slices.Contains(fields, "snapshot:extended:ZSBLOCK")) {
					return gap("INDEX_MEMBERS_GAP", "")
				}
				if day == nil {
					return gap("BLOCK_HISTORY_GAP", "")
				}
				day.BoundLabels = bindings
				for _, c := range blocks {
					for _, code := range blockCodes {
						if c.Name == "ZSBLOCK" || c.Name == "ZSBLOCKNUM" {
							for _, idx := range []string{"000905.SH", "000852.SH"} {
								if !day.Blocks[idx].Complete {
									return gap("INDEX_MEMBERS_GAP", c.Name)
								}
							}
						}
						if !ev.ReplayBlockReady(day, code, c) {
							return gap("BLOCK_HISTORY_GAP", c.Name)
						}
					}
				}
				for _, label := range labels {
					if strings.HasPrefix(label, "MY.") {
						continue
					}
					members, ok := ev.ReplayBoard(day, label)
					if !ok || len(members) == 0 {
						return gap("BLOCK_MEMBERS_GAP", "")
					}
					targets = append(targets, members...)
					if len(crossNeeds[label]) > 0 {
						for _, code := range members {
							crossPoints = append(crossPoints, domain.CrossFieldPoint{Code: code, Date: d.Format(time.DateOnly)})
						}
					}
				}
				encoded, e := json.Marshal(day)
				if e != nil {
					return nil, "", e
				}
				totalBytes += len(encoded)
				if totalBytes > 64<<20 || len(targets) > 1000000 {
					return nil, "SNAPSHOT_LIMIT", nil
				}
				x.Blocks[d.Format(time.DateOnly)] = day
			}
		}
	}
	if len(crossPoints) > 0 {
		var cols []string
		for _, c := range crossNeeds {
			cols = append(cols, c...)
		}
		slices.Sort(cols)
		cols = slices.Compact(cols)
		vals, e := port.LoadCrossFields(ctx, j.Range.End, crossPoints, cols)
		if e != nil {
			return nil, "", e
		}
		x.CrossFields = map[string]map[string]map[string]float64{}
		for _, pt := range crossPoints {
			if len(vals[pt]) != len(cols) {
				return nil, "BLOCK_FIELD_GAP", nil
			}
			if x.CrossFields[pt.Date] == nil {
				x.CrossFields[pt.Date] = map[string]map[string]float64{}
			}
			x.CrossFields[pt.Date][pt.Code] = vals[pt]
		}
	}
	encoded, e := json.Marshal(x)
	if e != nil {
		return nil, "", e
	}
	if len(encoded) > 64<<20 {
		return nil, "SNAPSHOT_LIMIT", nil
	}
	slices.Sort(targets)
	return slices.Compact(targets), "", nil
}

// Inspect metadata only after a failed point. Later rows may explain a gap,
// but must never supply prices, members or a different decision cutoff.
func describeBlockGap(ctx context.Context, db snapshotReader, frontier int64, day time.Time, datasets []string, report *research.Report, failed string) error {
	date := day.Format(time.DateOnly)
	cutoff := ingest.VisibilityCutoff(day)
	if exact, ok := domain.DailyCutoff(ctx); ok && exact.Before(cutoff) {
		cutoff = exact
	}
	if slices.Contains(datasets, "index_daily") {
		datasets = append(slices.Clone(datasets), ingest.BaoClose)
	}
	rows, err := db.QueryContext(ctx, `
 select dataset from market_ingest.daily_revision
 where source='daoshare' and id<=$1 and trade_date=$2 and dataset=any($3::text[])
 group by dataset having min(visible_at)>$4::timestamptz and not (array_agg(withdrawn order by visible_at desc,id desc))[1]
 order by dataset`, frontier, date, pq.Array(datasets), cutoff)
	if err != nil {
		return err
	}
	defer rows.Close()
	var late []string
	for rows.Next() {
		var ds string
		if err = rows.Scan(&ds); err != nil {
			return err
		}
		late = append(late, ds)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	for i, issue := range report.Issues {
		if issue.Reason != "DEPENDENCY_UNVERIFIED" || failed != "" && issue.Function != failed {
			continue
		}
		def, ok := fn.TDXBlock(issue.Function)
		needed := def.DataDependencies
		switch issue.Function {
		case "INSUM", "INSORT", "HORCALC":
			needed = []string{"tdx_index", "tdx_member", "index_weight"}
		default:
			if !ok {
				continue
			}
		}
		var matched []string
		for _, ds := range late {
			if slices.Contains(needed, ds) {
				matched = append(matched, ds)
			}
		}
		if len(matched) > 0 {
			report.Issues[i].Reason = "LATE_PUBLICATION:" + strings.Join(matched, ",") + ":" + date
		}
	}
	return nil
}

// VerifyAccount requires a current revision for new submissions. Retries
// can reuse a superseded version only while its original grant is active.
func VerifyAccount(ctx context.Context, db snapshotReader, j *job.BacktestJob, latest bool) error {
	r := j.Config.ReplayData
	if r == nil || r.Extended == nil || r.Extended.AccountMode == "" {
		return nil
	}
	x := r.Extended
	if db == nil || x.AccountMode != replaydata.FixedAccountMode || j.UserID != x.Owner || strconv.FormatInt(x.Grant, 10) != j.AccountSnapshotID {
		return accountdata.ErrAccess
	}
	_, err := accountstore.Fixed(ctx, db, x.Owner, x.Grant, latest, false)
	return err
}
