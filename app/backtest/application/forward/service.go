// Package forward runs version-pinned paper accounts independently of historical jobs.
package forward

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/strategysync"
)

type M = map[string]any
type Service struct {
	CalendarRange func(context.Context, time.Time, time.Time) (map[string]bool, error)
	PublishedDays func(context.Context, time.Time) ([]time.Time, bool, error)
	Runtime
	versions, analyses, calendars preparationCache
	AnalysisVersion               string
	DB                            *sql.DB
	Resolver                      strategysync.Resolver
	Now                           func() time.Time
	Days                          func(context.Context, time.Time) ([]time.Time, error)
}

var zone = time.FixedZone("Asia/Shanghai", 28800)
var Invalid = errors.New("invalid account or input")
var Conflict = errors.New("预览条件已改变，请重新预览")
var Unavailable = errors.New("missing evidence")
var money = regexp.MustCompile("^[0-9]{1,12}([.][0-9]{1,2})?$")

func str(p M, k string) string { v, _ := p[k].(string); return v }

func id(p M, k string) int64 {
	v, e := strconv.ParseInt(str(p, k), 10, 64)
	if e != nil || v < 1 {
		return 0
	}
	return v
}

func hash(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

func stamp(t time.Time) string { return t.In(zone).Format(time.RFC3339) }

func date(t time.Time) string { return t.In(zone).Format(time.DateOnly) }

func midnight(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, zone)
}

func (s *Service) now(ctx context.Context, tx rowReader) (time.Time, error) {
	if s.Now != nil {
		return s.Now().In(zone), nil
	}
	var t time.Time
	e := tx.QueryRowContext(ctx, "select clock_timestamp()").Scan(&t)
	return t.In(zone), e
}

const engine = "daily-v1"

// Pre-plan consumers only check Engine. Fence off new checkpoints even
// when a decoder silently ignores Plan and all FILTER state.
const filterEngine = "daily-filter-v2"

type frozen struct {
	Plan          *backtestjob.ExecutionPlan `json:",omitempty"`
	Engine        string
	Snapshot      strategysync.StrategySnapshot
	Config        backtestjob.Config
	Capital       float64
	First, Open   time.Time
	Pool          string
	Season        int64
	End, Revision string
}

func (f frozen) validFilterPlan() bool {
	if f.Plan == nil || f.Plan.Version == 1 {
		return f.Engine == engine && f.Config.FilterMode == "" && f.Config.FilterStart == ""
	}
	return f.Engine == filterEngine && f.Plan.Version == 2 && f.Config.FilterBars == f.Plan.FilterBars && f.Config.FilterMode == "run_start_v1" && !f.First.IsZero() && date(f.First) == f.Config.FilterStart && f.Config.DependencyDigest != ""
}
func thaw(b []byte, sum string) (f frozen, e error) {
	if hash(b) != sum || json.Unmarshal(b, &f) != nil || !f.validFilterPlan() {
		return f, Unavailable
	}
	return f, nil
}

func (s *Service) Call(ctx context.Context, owner int64, op, key string, p M) (M, error) {
	if op == "seasons" || op == "board" || op == "entry" {
		return s.public(ctx, op, p)
	}
	if owner <= 0 {
		return nil, Invalid
	}
	switch op {
	case "admin_seasons", "season_request", "preview_season", "create_season":
		return s.admin(ctx, owner, op, key, p)
	}
	if op == "preview" || op == "create" {
		timer := newStageTimer(ctx, op)
		var digest string
		if op == "create" {
			if key == "" || len(key) > 128 {
				return nil, issue(46013)
			}
			raw, err := json.Marshal(p)
			if err != nil {
				return nil, Invalid
			}
			digest = hash(raw)
			cached, e := s.replay(ctx, owner, key, digest)
			timer.record("replay", e)
			if e != nil || cached != nil {
				return cached, e
			}
		}
		out, e := s.create(ctx, owner, op, key, digest, p, &timer)
		if e != nil && op == "create" && ctx.Err() == nil {
			if cached, err := s.replay(ctx, owner, key, digest); cached != nil || err != nil {
				return cached, err
			}
		}
		return out, e
	}
	write := op == "stop" || op == "remove"
	opts := &sql.TxOptions{}
	if !write {
		opts.ReadOnly = true
		opts.Isolation = sql.LevelRepeatableRead
	}
	tx, e := s.DB.BeginTx(ctx, opts)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	if write {
		if key == "" || len(key) > 128 {
			return nil, Invalid
		}
		b, e := json.Marshal(p)
		if e != nil {
			return nil, Invalid
		}
		var sum string
		var cached []byte
		e = tx.QueryRowContext(ctx, "insert into forward_requests values($1,$2,$3,$4,null) on conflict(owner_id,op,token) do update set token=excluded.token returning digest,result", owner, op, key, hash(b)).Scan(&sum, &cached)
		if e != nil {
			return nil, e
		}
		if sum != hash(b) {
			return nil, Conflict
		}
		if cached != nil {
			var m M
			e = json.Unmarshal(cached, &m)
			if e == nil && op == "stop" {
				return replayAccount(ctx, tx, owner, m)
			}
			return m, e
		}
	}
	var out M
	switch op {
	case "remove":
		out, e = removeAccount(ctx, tx, owner, id(p, "account_id"))
	case "stop":
		out, e = stop(ctx, tx, owner, id(p, "account_id"))
	case "list", "daily", "orders":
		out, e = history(ctx, tx, owner, op, p)
	case "detail":
		out, e = detail(ctx, tx, owner, id(p, "account_id"))
	default:
		return nil, Invalid
	}
	if e != nil {
		return nil, e
	}
	if write {
		b, e := json.Marshal(out)
		if e != nil {
			return nil, e
		}
		if _, e = tx.ExecContext(ctx, "update forward_requests set result=$4 where owner_id=$1 and op=$2 and token=$3", owner, op, key, string(b)); e != nil {
			return nil, e
		}
	}
	return out, tx.Commit()
}

func (s *Service) create(ctx context.Context, owner int64, op, key, digest string, p M, timer *stageTimer) (result M, failure error) {
	defer func() { timer.record("finish", failure) }()
	preview := op == "preview"
	sid, vid := id(p, "strategy_id"), id(p, "version_id")
	if sid == 0 || vid == 0 {
		return nil, issue(46003)
	}
	mode := str(p, "mode")
	if mode == "" {
		mode = "private"
	}
	allowed := map[string]bool{"mode": true, "version_id": true, "strategy_id": true, "digest": true}
	fields := []string{"start_date", "capital"}
	if mode == "contest" {
		fields = []string{"season_id", "nickname", "display_name", "public_consent"}
	}
	for _, k := range fields {
		allowed[k] = true
	}
	for k := range p {
		if !allowed[k] {
			return nil, Invalid
		}
	}
	capital, startDate, end := str(p, "capital"), str(p, "start_date"), ""
	season := id(p, "season_id")
	var seasonTitle string
	if mode == "contest" {
		if season == 0 || capital != "" || startDate != "" || str(p, "account_id") != "" || op == "create" && p["public_consent"] != true {
			return nil, issue(46012)
		}
		for _, k := range []string{"nickname", "display_name"} {
			if len(strings.TrimSpace(str(p, k))) == 0 || len(str(p, k)) > 96 {
				return nil, issue(46012)
			}
		}
		query := "select capital::text,starts::text,ends::text,title from forward_seasons where id=$1 and rules_version=$2 and closed_at is null and published is distinct from ends"
		if e := s.DB.QueryRowContext(ctx, query, season, engine).Scan(&capital, &startDate, &end, &seasonTitle); e != nil {
			if errors.Is(e, sql.ErrNoRows) {
				return nil, issue(46012)
			}
			return nil, e
		}
	} else if mode != "private" || season != 0 {
		return nil, Invalid
	}
	amount, e := strconv.ParseFloat(capital, 64)
	if e != nil || !money.MatchString(capital) || amount <= 0 {
		return nil, issue(46002)
	}
	start, e := time.ParseInLocation(time.DateOnly, startDate, zone)
	if e != nil {
		return nil, issue(46001)
	}
	if r, ok := s.Resolver.(interface {
		ForwardAuthorize(context.Context, int64, int64) (bool, error)
	}); ok {
		allowed, err := r.ForwardAuthorize(ctx, sid, owner)
		if err != nil {
			return nil, issue(46008)
		}
		if !allowed {
			return nil, issue(46011)
		}
	}
	if e := s.available(ctx, sid); e != nil {
		return nil, e
	}
	v, e := s.version(ctx, owner, sid, vid, preview)
	timer.record("version", e)
	if e != nil {
		if errors.Is(e, strategysync.ErrVersionMismatch) {
			return nil, issue(46003)
		}
		return nil, issue(46008)
	}
	if v != nil && v.AuthorID == 0 {
		return nil, issue(46008)
	}
	if v == nil || v.AuthorID != owner {
		return nil, issue(46011)
	}
	if v.StrategyID != sid || v.VersionID != vid || v.FormulaText == "" {
		return nil, issue(46003)
	}
	cfg := backtestjob.DefaultConfig()
	cfg.StampDutyRate = .0005
	cfg.TradingPlan = v.TradingPlan
	cfg.BuyRule = v.BuyRule
	cfg.SellRule = v.SellRule
	cfg.RiskRule = v.RiskRule
	cfg.PositionRule = v.PositionRule
	cfg.RebalanceRule = v.RebalanceRule
	cfg.RankingRule = v.RankingRule
	if v.TradingPlan == nil {
		cfg.DecisionPolicy = &backtestjob.DecisionPolicy{Version: 1}
	}
	cfg.Normalize()
	revision := ""
	if s.Revision != nil {
		revision, e = s.Revision(ctx)
		timer.record("revision", e)
		if e != nil {
			return nil, issue(46009)
		}
	}
	var plan *backtestjob.ExecutionPlan
	if s.Prepare != nil {
		j := backtestjob.BacktestJob{UserID: owner, Formula: v.FormulaText, FormulaProfile: v.FormulaProfile, Config: cfg}
		inputs, err := json.Marshal([]any{"execution-plan-v1", s.AnalysisVersion, revision, owner, v, cfg})
		if err != nil {
			return nil, Invalid
		}
		analysisKey := hash(inputs)
		var a analysisResult
		if s.analyses.get(analysisKey, &a) {
			cfg.Adjustment, cfg.DependencyDigest, cfg.RequiresAmount, cfg.LookbackBars = a.Adjustment, a.Digest, a.Amount, a.Bars
			plan = a.Plan
			timer.record("analysis_hit", nil)
		} else {
			e = s.Prepare(ctx, &j)
			timer.record("analysis", e)
			if e != nil {
				return nil, e
			}
			plan = j.Execution
			cfg = j.Config
			if cfg.ValidPolicy() {
				s.analyses.put(ctx, analysisKey, analysisResult{Plan: plan, Adjustment: cfg.Adjustment, Digest: cfg.DependencyDigest, Amount: cfg.RequiresAmount, Bars: cfg.LookbackBars}, 5*time.Minute)
			}
		}
	}
	if !cfg.ValidPolicy() {
		return nil, issue(46004)
	}
	days, e := s.calendar(ctx, start, preview)
	timer.record("calendar", e)
	if e != nil {
		return nil, issue(46010)
	}
	now, e := s.now(ctx, s.DB)
	if e != nil {
		return nil, e
	}
	if season > 0 && s.CalendarRange != nil {
		days, _, err := s.calendarWindow(ctx, start, parseDay(end))
		if err != nil {
			return nil, issue(46010)
		}
		if len(days) < 2 || date(days[0]) != startDate || date(days[len(days)-1]) != end {
			return nil, issue(46012)
		}
	}
	if season > 0 && !now.Before(start.Add(570*time.Minute)) {
		return nil, issue(46006)
	}
	if start.Before(midnight(now)) {
		if !preview && str(p, "digest") != "" {
			return nil, Conflict
		}
		return nil, issue(46001)
	}
	f := frozen{Plan: plan, Engine: engine, Snapshot: *v, Config: cfg, Capital: amount, Pool: "A", Season: season, End: end}
	f.Revision = revision
	for _, day := range days {
		d := midnight(day)
		if d.Before(start) || !d.Add(15*time.Hour).After(now) {
			continue
		}
		if f.First.IsZero() {
			f.First = d.Add(15 * time.Hour)
		} else if d.After(f.First) {
			f.Open = d.Add(570 * time.Minute)
			break
		}
	}
	if season > 0 {
		last, err := time.ParseInLocation(time.DateOnly, end, zone)
		if err != nil {
			return nil, issue(46012)
		}
		sessions, err := s.Days(ctx, last)
		if err != nil || len(sessions) == 0 {
			return nil, issue(46010)
		}
		if !midnight(sessions[0]).Equal(last) {
			return nil, issue(46012)
		}
	}
	if season > 0 && date(f.First) != startDate {
		return nil, issue(46012)
	}
	if f.Open.IsZero() {
		return nil, issue(46010)
	}
	if plan != nil && plan.Version == 2 {
		f.Engine = filterEngine
		f.Config.FilterMode = "run_start_v1"
		f.Config.FilterBars = plan.FilterBars
		f.Config.FilterStart = date(f.First)
	}
	b, e := json.Marshal(f)
	if e != nil {
		return nil, e
	}
	sum := hash(b)
	out := M{"version_no": v.VersionNo, "version_id": str(p, "version_id"), "first_close": stamp(f.First), "earliest_open": stamp(f.Open), "capital": capital, "digest": sum, "rules": "A 股（满足预热窗口）· 佣金 0.03%（最低 5 元）· 卖出印花税 0.05% · 滑点 0.1%"}
	if season > 0 {
		out["season_title"] = seasonTitle
		out["season_id"] = str(p, "season_id")
		out["deadline"] = stamp(start.Add(570 * time.Minute))
	}
	if f.Config.FilterMode != "" {
		out["filter_mode"] = f.Config.FilterMode
		out["filter_start"] = f.Config.FilterStart
	}
	warmup := fmt.Sprintf("预热 %d 个交易日", cfg.LookbackBars)
	if plan != nil && plan.History {
		warmup = "从各证券上市日起预热"
	}
	out["rules"] = fmt.Sprintf("%s · %s · 最多 %d 只", out["rules"], warmup, cfg.MaxPositionCount)
	if op == "preview" {
		return out, nil
	}
	if str(p, "digest") != sum {
		return nil, Conflict
	}
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	timer.record("begin", err)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var existing string
	var raw []byte
	err = tx.QueryRowContext(ctx, "insert into forward_requests values($1,'create',$2,$3,null) on conflict(owner_id,op,token) do update set token=excluded.token returning digest,result", owner, key, digest).Scan(&existing, &raw)
	timer.record("idempotency", err)
	if err != nil {
		return nil, err
	}
	if existing != digest {
		return nil, issue(46013)
	}
	if raw != nil {
		var m M
		err = json.Unmarshal(raw, &m)
		if err == nil {
			return replayAccount(ctx, tx, owner, m)
		}
		return m, err
	}
	if err = lockStrategy(ctx, tx, sid); err != nil {
		return nil, err
	}
	if err = s.available(ctx, sid); err != nil {
		return nil, err
	}
	if err = lockOwner(ctx, tx, owner); err != nil {
		return nil, err
	}
	if season > 0 {
		var c, d, last string
		var unavailable bool
		err = tx.QueryRowContext(ctx, "select capital::text,starts::text,ends::text,calendar_gap is not null from forward_seasons where id=$1 and rules_version=$2 and closed_at is null and published is distinct from ends for update", season, engine).Scan(&c, &d, &last, &unavailable)
		if err == sql.ErrNoRows {
			return nil, issue(46006)
		}
		if unavailable {
			return nil, issue(46010)
		}
		if err != nil {
			return nil, err
		}
		if c != capital || d != startDate || last != end {
			return nil, Conflict
		}
	}
	if err = admit(ctx, tx, owner, season, sid); err != nil {
		return nil, err
	}
	accepted, err := s.now(ctx, tx)
	if err != nil {
		return nil, err
	}
	if season > 0 && !accepted.Before(start.Add(570*time.Minute)) {
		return nil, issue(46006)
	}
	if start.Before(midnight(accepted)) || !accepted.Before(f.First) {
		return nil, Conflict
	}
	var a string
	e = tx.QueryRowContext(ctx, "insert into forward_accounts(owner_id,strategy_id,version_id,version_no,title,mode,status,capital,first_close,due) values($1,$2,$3,$4,$5,$6,'scheduled',$7,$8,$8) returning id::text", owner, sid, vid, v.VersionNo, v.Title, mode, capital, f.First).Scan(&a)
	timer.record("account", e)
	if e != nil {
		return nil, e
	}
	_, e = tx.ExecContext(ctx, "insert into forward_snapshots values($1,$2,$3)", a, b, sum)
	timer.record("snapshot", e)
	if e != nil {
		return nil, e
	}
	if season > 0 {
		res, err := tx.ExecContext(ctx, "insert into forward_entries(season_id,account_id,owner_id,strategy_id,nickname,display_name) values($1,$2,$3,$4,$5,$6) on conflict do nothing", season, a, owner, sid, str(p, "nickname"), str(p, "display_name"))
		if err != nil {
			return nil, err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return nil, issue(46007)
		}
	}
	out["account_id"] = a
	out["status"] = "scheduled"
	saved, err := json.Marshal(out)
	if err != nil {
		return nil, err
	}
	_, err = tx.ExecContext(ctx, "update forward_requests set result=$3 where owner_id=$1 and op='create' and token=$2", owner, key, string(saved))
	timer.record("write", err)
	if err != nil {
		return nil, err
	}
	err = tx.Commit()
	timer.record("commit", err)
	return out, err
}
