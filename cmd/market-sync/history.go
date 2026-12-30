package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/agoXQ/QuantLab/app/market/application/dailysync"
	ingest "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/provider/tushare"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
)

// This mode never writes market_bar. Only a verified overlap is published.
// A source change gets separate checkpoints. Replaying the command skips
// completed year slices, including after interruption or budget exhaustion.
func stageHistory(ctx context.Context, db *sql.DB, symbol string, first, last time.Time, source string, interval time.Duration, budget int) error {
	if !regexp.MustCompile(`^[0-9]{6}\.(SH|SZ|BJ)$`).MatchString(symbol) || !first.Before(last) {
		return errors.New("require qualified symbol, listing date and first main bar")
	}
	var anchor replaydata.CrossBar
	err := db.QueryRowContext(ctx, `select trade_date::text,open_price,high_price,low_price,close_price,volume,amount from market_bar b join security s using(stock_code) where stock_code=$1 and period='day' and data_version=$2 and s.exchange=$3 order by trade_date limit 1`, symbol[:6], dailysync.Version, map[string]string{"SH": "SSE", "SZ": "SZSE", "BJ": "BSE"}[symbol[7:]]).Scan(&anchor.Day, &anchor.Open, &anchor.High, &anchor.Low, &anchor.Close, &anchor.Volume, &anchor.Amount)
	if err != nil {
		return err
	}
	if anchor.Day != last.Format(time.DateOnly) {
		return errors.New("end must match first main bar")
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	var locked bool
	if err = conn.QueryRowContext(ctx, "select pg_try_advisory_lock(734819204)").Scan(&locked); err != nil || !locked {
		return errors.New("history writer unavailable")
	}
	defer conn.ExecContext(context.Background(), "select pg_advisory_unlock(734819204)")
	_, err = conn.ExecContext(ctx, `create schema if not exists market_ingest;
 create table if not exists market_ingest.request_budget(source text not null,budget_date date not null,calls integer not null check(calls>0),primary key(source,budget_date));
 create table if not exists market_sync_request_budget(budget_date date primary key,calls integer not null);
 create table if not exists market_ingest.prefix_checkpoint(symbol text,source text,first_day date,last_day date,body jsonb,observed_at timestamptz default now(),primary key(symbol,source,first_day,last_day));
 create table if not exists market_ingest.equity_prefix(symbol text,data_version text,first_day date,join_day date,source text,stamp text,body jsonb,observed_at timestamptz default now(),primary key(symbol,data_version,stamp))`)
	if err != nil {
		return err
	}
	token := os.Getenv("TUSHARE_TOKEN")
	opts := []tushare.Option{tushare.WithHTTPClient(&http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}), tushare.WithRequestInterval(interval), tushare.WithBeforeRequest(func(ctx context.Context) error {
		if source == "daoshare" {
			return ingest.ReserveDaoShare(ctx, db, budget)
		}
		var count int
		err := conn.QueryRowContext(ctx, `insert into market_sync_request_budget values((now() at time zone 'Asia/Shanghai')::date,1) on conflict(budget_date) do update set calls=market_sync_request_budget.calls+1 where market_sync_request_budget.calls<$1 returning calls`, budget).Scan(&count)
		if err == sql.ErrNoRows {
			return errors.New("history budget exhausted")
		}
		return err
	})}
	if source == "daoshare" {
		token = os.Getenv("DAOSHARE_API_KEY")
		opts = append(opts, tushare.WithEndpoint("https://teajoin.com"))
	}
	if token == "" {
		return errors.New("missing provider token")
	}
	client, err := tushare.NewClient(token, opts...)
	if err != nil {
		return err
	}
	var bars []replaydata.CrossBar
	for from := first; !from.After(last); {
		end := from.AddDate(1, 0, -1)
		if end.After(last) {
			end = last
		}
		var raw []byte
		e := conn.QueryRowContext(ctx, "select body from market_ingest.prefix_checkpoint where symbol=$1 and source=$2 and first_day=$3 and last_day=$4", symbol, source, from, end).Scan(&raw)
		if e == sql.ErrNoRows {
			chunk, e := historySlice(ctx, client, symbol, from, end)
			if e != nil {
				return fmt.Errorf("history %s %s: %s", source, from.Format(time.DateOnly), strings.ReplaceAll(e.Error(), token, "[redacted]"))
			}
			raw, e = json.Marshal(chunk)
			if e != nil {
				return e
			}
			if _, e = conn.ExecContext(ctx, "insert into market_ingest.prefix_checkpoint(symbol,source,first_day,last_day,body) values($1,$2,$3,$4,$5)", symbol, source, from, end, string(raw)); e != nil {
				return e
			}
		} else if e != nil {
			return e
		}
		var chunk []replaydata.CrossBar
		if err = json.Unmarshal(raw, &chunk); err != nil {
			return err
		}
		bars = append(bars, chunk...)
		from = end.AddDate(0, 0, 1)
	}
	if len(bars) < 2 || bars[0].Day != first.Format(time.DateOnly) || bars[len(bars)-1] != anchor {
		return errors.New("history listing or overlap mismatch")
	}
	raw, err := json.Marshal(bars)
	if err != nil {
		return err
	}
	stamp := fmt.Sprintf("%x", sha256.Sum256(raw))
	_, err = conn.ExecContext(ctx, `insert into market_ingest.equity_prefix(symbol,data_version,first_day,join_day,source,stamp,body)values($1,$2,$3,$4,$5,$6,$7) on conflict do nothing`, symbol, dailysync.Version, first, last, source, stamp, string(raw))
	if err == nil {
		fmt.Printf("verified %s %d bars including overlap %s\n", symbol, len(bars), stamp)
	}
	return err
}

func historySlice(ctx context.Context, c *tushare.Client, symbol string, first, last time.Time) ([]replaydata.CrossBar, error) {
	// Year slices contain fewer than 367 daily rows. Refuse any truncated page.
	fetch := func(api, fields string) ([]map[string]any, error) {
		params := map[string]any{"ts_code": symbol, "start_date": first.Format("20060102"), "end_date": last.Format("20060102")}
		if api == "trade_cal" {
			delete(params, "ts_code")
			params["exchange"] = map[string]string{"SH": "SSE", "SZ": "SZSE", "BJ": "BSE"}[symbol[7:]]
		}
		res, err := c.Call(ctx, api, params, fields)
		if err != nil {
			return nil, err
		}
		if res.Data.HasMore {
			return nil, errors.New("incomplete history page")
		}
		var list []map[string]any
		for _, row := range res.Data.Items {
			m := map[string]any{}
			for _, k := range strings.Split(fields, ",") {
				i := res.Data.Index(k)
				if i < 0 || i >= len(row) {
					return nil, errors.New("missing column " + k)
				}
				m[k] = row[i]
			}
			if api != "trade_cal" && m["ts_code"] != symbol {
				return nil, errors.New("identity mismatch")
			}
			list = append(list, m)
		}
		return list, nil
	}
	xs, err := fetch("daily", "ts_code,trade_date,open,high,low,close,vol,amount")
	if err != nil {
		return nil, err
	}
	if len(xs) == 0 {
		return nil, errors.New("no historical prices")
	}
	byDay := map[string]replaydata.CrossBar{}
	for _, r := range xs {
		day, _ := r["trade_date"].(string)
		var b replaydata.CrossBar
		for k, p := range map[string]*float64{"open": &b.Open, "high": &b.High, "low": &b.Low, "close": &b.Close, "vol": &b.Volume, "amount": &b.Amount} {
			n, ok := r[k].(float64)
			if !ok || n <= 0 {
				return nil, fmt.Errorf("invalid %s %s", day, k)
			}
			*p = n
		}
		if b.Low > math.Min(b.Close, b.Open) || b.High < math.Max(b.Close, b.Open) || byDay[day].Volume != 0 {
			return nil, errors.New("conflicting daily bar")
		}
		b.Volume = math.Round(b.Volume * 100)
		b.Amount = math.Round(b.Amount*1e7) / 1e4
		byDay[day] = b
	}
	calendar, err := fetch("trade_cal", "cal_date,is_open")
	if err != nil {
		return nil, err
	}
	days := map[string]bool{}
	for _, r := range calendar {
		day, _ := r["cal_date"].(string)
		if _, ok := days[day]; ok {
			return nil, errors.New("duplicate calendar day")
		}
		status := fmt.Sprint(r["is_open"])
		if status != "0" && status != "1" {
			return nil, errors.New("invalid calendar flag")
		}
		days[day] = status == "1"
	}
	var result []replaydata.CrossBar
	var halted map[string]bool
	for d := first; !d.After(last); d = d.AddDate(0, 0, 1) {
		day := d.Format("20060102")
		open, known := days[day]
		if !known {
			return nil, errors.New("missing calendar " + day)
		}
		if !open {
			continue
		}
		b, ok := byDay[day]
		if !ok {
			if halted == nil {
				events, e := fetch("suspend_d", "ts_code,trade_date,suspend_type,suspend_timing")
				if e != nil {
					return nil, e
				}
				halted = map[string]bool{}
				for _, r := range events {
					if r["suspend_type"] == "S" && (r["suspend_timing"] == nil || r["suspend_timing"] == "") {
						halted[fmt.Sprint(r["trade_date"])] = true
					}
				}
			}
			if !halted[day] {
				return nil, errors.New("unverified open day " + day)
			}
			continue
		}
		b.Day = d.Format(time.DateOnly)
		result = append(result, b)
		delete(byDay, day)
	}
	if len(byDay) > 0 {
		return nil, errors.New("unexpected bar outside calendar")
	}
	return result, nil
}
