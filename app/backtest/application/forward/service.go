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
	Runtime
	DB       *sql.DB
	Resolver strategysync.Resolver
	Now      func() time.Time
	Days     func(context.Context, time.Time) ([]time.Time, error)
}

var zone = time.FixedZone("Asia/Shanghai", 28800)
var Invalid = errors.New("invalid account or input")
var Conflict = errors.New("preview changed or conflicting request")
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

func (s *Service) now(ctx context.Context, tx *sql.Tx) (time.Time, error) {
	if s.Now != nil {
		return s.Now().In(zone), nil
	}
	var t time.Time
	e := tx.QueryRowContext(ctx, "select clock_timestamp()").Scan(&t)
	return t.In(zone), e
}

const engine = "daily-v1"

type frozen struct {
	Engine        string
	Snapshot      strategysync.StrategySnapshot
	Config        backtestjob.Config
	Capital       float64
	First, Open   time.Time
	Pool          string
	Season        int64
	End, Revision string
}

func thaw(b []byte, sum string) (f frozen, e error) {
	if hash(b) != sum || json.Unmarshal(b, &f) != nil || f.Engine != engine {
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
	write := op == "create" || op == "stop"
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
			return m, e
		}
	}
	var out M
	switch op {
	case "preview", "create":
		out, e = s.create(ctx, tx, owner, op, p)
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

func (s *Service) create(ctx context.Context, tx *sql.Tx, owner int64, op string, p M) (M, error) {
	sid, vid := id(p, "strategy_id"), id(p, "version_id")
	if sid == 0 || vid == 0 {
		return nil, Invalid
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
	if mode == "contest" {
		if season == 0 || capital != "" || startDate != "" || str(p, "account_id") != "" || op == "create" && p["public_consent"] != true {
			return nil, Invalid
		}
		for _, k := range []string{"nickname", "display_name"} {
			if len(strings.TrimSpace(str(p, k))) == 0 || len(str(p, k)) > 96 {
				return nil, Invalid
			}
		}
		query := "select capital::text,starts::text,ends::text from forward_seasons where id=$1 and rules_version=$2"
		if op == "create" {
			query += " for update"
		}
		if e := tx.QueryRowContext(ctx, query, season, engine).Scan(&capital, &startDate, &end); e != nil {
			return nil, e
		}
	} else if mode != "private" || season != 0 {
		return nil, Invalid
	}
	amount, e := strconv.ParseFloat(capital, 64)
	if e != nil || !money.MatchString(capital) || amount <= 0 {
		return nil, Invalid
	}
	start, e := time.ParseInLocation(time.DateOnly, startDate, zone)
	if e != nil {
		return nil, Invalid
	}
	v, e := s.Resolver.Resolve(ctx, sid, vid)
	if e != nil {
		return nil, Unavailable
	}
	if v == nil || v.AuthorID != owner || v.StrategyID != sid || v.VersionID != vid || v.FormulaText == "" {
		return nil, Invalid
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
	if s.Prepare != nil {
		j := backtestjob.BacktestJob{UserID: owner, Formula: v.FormulaText, FormulaProfile: v.FormulaProfile, Config: cfg}
		if e = s.Prepare(ctx, &j); e != nil {
			return nil, e
		}
		cfg = j.Config
	}
	if !cfg.ValidPolicy() {
		return nil, Invalid
	}
	days, e := s.Days(ctx, start)
	if e != nil {
		return nil, e
	}
	now, e := s.now(ctx, tx)
	if e != nil {
		return nil, e
	}
	if season > 0 && !now.Before(start.Add(570*time.Minute)) {
		return nil, Conflict
	}
	if start.Before(midnight(now)) {
		return nil, Invalid
	}
	f := frozen{Engine: engine, Snapshot: *v, Config: cfg, Capital: amount, Pool: "A", Season: season, End: end}
	if s.Revision != nil {
		f.Revision, e = s.Revision(ctx)
		if e != nil {
			return nil, e
		}
	}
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
			return nil, Invalid
		}
		sessions, err := s.Days(ctx, last)
		if err != nil {
			return nil, err
		}
		if len(sessions) == 0 {
			return nil, Unavailable
		}
		if !midnight(sessions[0]).Equal(last) {
			return nil, Invalid
		}
	}
	if season > 0 && date(f.First) != startDate {
		return nil, Invalid
	}
	if f.Open.IsZero() {
		return nil, Unavailable
	}
	b, e := json.Marshal(f)
	if e != nil {
		return nil, e
	}
	sum := hash(b)
	out := M{"version_no": v.VersionNo, "version_id": str(p, "version_id"), "first_close": stamp(f.First), "earliest_open": stamp(f.Open), "capital": capital, "digest": sum, "rules": "A 股（满足预热窗口）· 佣金 0.03%（最低 5 元）· 卖出印花税 0.05% · 滑点 0.1%"}
	out["rules"] = fmt.Sprintf("%s · 预热 %d 个交易日 · 最多 %d 只", out["rules"], cfg.LookbackBars, cfg.MaxPositionCount)
	if op == "preview" {
		return out, nil
	}
	accepted, err := s.now(ctx, tx)
	if err != nil {
		return nil, err
	}
	if !accepted.Before(f.First) || season > 0 && !accepted.Before(start.Add(570*time.Minute)) {
		return nil, Conflict
	}
	if str(p, "digest") != sum {
		return nil, Conflict
	}
	var a string
	e = tx.QueryRowContext(ctx, "insert into forward_accounts(owner_id,strategy_id,version_id,version_no,title,mode,status,capital,first_close,due) values($1,$2,$3,$4,$5,$6,'scheduled',$7,$8,$8) returning id::text", owner, sid, vid, v.VersionNo, v.Title, mode, capital, f.First).Scan(&a)
	if e != nil {
		return nil, e
	}
	if _, e = tx.ExecContext(ctx, "insert into forward_snapshots values($1,$2,$3)", a, b, sum); e != nil {
		return nil, e
	}
	if season > 0 {
		res, err := tx.ExecContext(ctx, "insert into forward_entries(season_id,account_id,owner_id,strategy_id,nickname,display_name) values($1,$2,$3,$4,$5,$6) on conflict do nothing", season, a, owner, sid, str(p, "nickname"), str(p, "display_name"))
		if err != nil {
			return nil, err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return nil, Conflict
		}
	}
	out["account_id"] = a
	out["status"] = "scheduled"
	return out, nil
}
