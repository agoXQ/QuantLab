package breadth

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	marketingest "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/provider/tushare"
)

type Call func(context.Context, string, map[string]any, string) (*tushare.Response, error)
type Record struct{ Code, Value, Name, Listed, Kind, Timing, Day string }

const stageSchema = `create schema if not exists breadth;
create table if not exists breadth.request_count(plan text primary key, calls integer not null);
create table if not exists breadth.source_page(
 plan text,day date,dataset text,code text,start_row int,observed_at timestamptz not null default clock_timestamp(),
 hash text not null,body jsonb not null,primary key(plan,day,dataset,code,start_row));`

var fields = map[string]string{
	"daily": "ts_code,trade_date,close", "index_daily": "ts_code,trade_date,close",
	"adj_factor": "ts_code,trade_date,adj_factor", "suspend_d": "ts_code,trade_date,suspend_type,suspend_timing",
	"index_weight": "index_code,trade_date,con_code,weight",
	"bak_basic":    "ts_code,trade_date,name,list_date",
}

const pageSize = 5000

var symbol = regexp.MustCompile(`^[0-9]{6}\.(SH|SZ|BJ)$`)

func normalize(g Gap, d tushare.ResponseData, seen map[string]bool, offset int) ([]Record, error) {
	return normalizePage(g, d, seen, offset, false)
}

func normalizePage(g Gap, d tushare.ResponseData, seen map[string]bool, offset int, checkMaster bool) ([]Record, error) {
	size := len(d.Items)
	invalidEmpty := size == 0 && (d.HasMore || offset == 0 && g.Dataset != "suspend_d" && g.Dataset != "index_weight")
	truncated := d.Count > offset+size && !d.HasMore && size < pageSize
	if fields[g.Dataset] == "" || size > pageSize || d.Items == nil || invalidEmpty || d.Count < 0 || truncated {
		return nil, ErrInvalid
	}
	cols := map[string]int{}
	for i, f := range d.Fields {
		if _, ok := cols[f]; ok {
			return nil, ErrInvalid
		}
		cols[f] = i
	}
	for _, f := range strings.Split(fields[g.Dataset], ",") {
		if _, ok := cols[f]; !ok {
			return nil, ErrInvalid
		}
	}
	var rows []Record
	for _, row := range d.Items {
		if len(row) != len(cols) {
			return nil, ErrInvalid
		}
		get := func(f string) string {
			v := row[cols[f]]
			if v == nil {
				return ""
			}
			return fmt.Sprint(v)
		}
		if g.Dataset == "index_weight" {
			day, e := time.Parse("20060102", get("trade_date"))
			date := day.Format(time.DateOnly)
			member := get("con_code")
			key := date + "/" + member
			value := get("weight")
			w, err := strconv.ParseFloat(value, 64)
			if e != nil || date < g.Day || date > g.End || get("index_code") != g.Code || !symbol.MatchString(member) || err != nil || w <= 0 || math.IsNaN(w) || math.IsInf(w, 0) || seen[key] {
				return nil, ErrInvalid
			}
			seen[key] = true
			rows = append(rows, Record{Code: member, Day: date, Value: value})
			continue
		}
		r := Record{Code: get("ts_code")}
		if !symbol.MatchString(r.Code) || g.Code != "" && r.Code != g.Code || get("trade_date") != strings.ReplaceAll(g.Day, "-", "") {
			return nil, ErrInvalid
		}
		key := r.Code
		switch g.Dataset {
		case "bak_basic":
			r.Name, r.Listed = get("name"), get("list_date")
			if checkMaster && r.Listed == "" {
				break
			}
			if _, e := time.Parse("20060102", r.Listed); e != nil || r.Name == "" || (!checkMaster && r.Listed > get("trade_date")) {
				return nil, ErrInvalid
			}
		case "suspend_d":
			r.Kind, r.Timing = get("suspend_type"), get("suspend_timing")
			if r.Kind != "S" && r.Kind != "R" {
				return nil, ErrInvalid
			}
			key += "/" + r.Kind + "/" + r.Timing
		default:
			f := "close"
			if g.Dataset == "adj_factor" {
				f = "adj_factor"
			}
			r.Value = get(f)
			v, e := strconv.ParseFloat(r.Value, 64)
			if e != nil || v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, ErrInvalid
			}
		}
		if seen[key] {
			return nil, ErrConflict
		}
		seen[key] = true
		rows = append(rows, r)
	}
	return rows, nil
}

func isolated(ctx context.Context, db *sql.DB) error {
	var name string
	if e := db.QueryRowContext(ctx, "select current_database()").Scan(&name); e != nil {
		return e
	}
	if name != "breadth_test" && name != "breadth_stage" {
		return ErrInvalid
	}
	return nil
}

func reserve(ctx context.Context, db *sql.DB, p Plan) error {
	var n int
	e := db.QueryRowContext(ctx, `insert into breadth.request_count values($1,1) on conflict(plan) do update set calls=breadth.request_count.calls+1 where breadth.request_count.calls<$2 returning calls`, p.Digest, p.Limit).Scan(&n)
	if e == sql.ErrNoRows {
		return marketingest.ErrBudget
	}
	if e != nil {
		return e
	}
	return marketingest.ReserveDaoShare(ctx, db, 7800)
}

// Fetch only fills explicitly selected holes. A failed network call consumes
// budget, but never advances the checkpoint. Cached pages are revalidated.
func Fetch(ctx context.Context, db *sql.DB, p Plan, approved string, targets []Gap, call Call) (int, error) {
	if e := isolated(ctx, db); e != nil {
		return 0, e
	}
	fresh, e := AuditWindow(ctx, db, p.To, p.Points, p.Limit, p.Extra)
	if e != nil {
		return 0, e
	}
	if approved != fresh.Digest || p.Digest != approved {
		return 0, ErrConflict
	}
	allowed := map[Gap]bool{}
	for _, g := range fresh.Gaps {
		allowed[g] = true
	}
	if len(targets) == 0 {
		return 0, ErrInvalid
	}
	for _, g := range targets {
		if fields[g.Dataset] == "" || !allowed[g] {
			return 0, ErrInvalid
		}
		delete(allowed, g)
	}
	if _, e = db.ExecContext(ctx, stageSchema); e != nil {
		return 0, e
	}
	pages := 0
	for _, g := range targets {
		seen := map[string]bool{}
		promised := false
		for offset := 0; ; {
			data, e := stagePage(ctx, db, fresh, g, offset, promised, call, seen)
			if e != nil {
				return pages, fmt.Errorf("%s %s %s offset %d: %w", g.Day, g.Dataset, g.Code, offset, e)
			}
			pages++
			if !data.HasMore && len(data.Items) < pageSize {
				break
			}
			promised = data.HasMore
			offset += len(data.Items)
		}
	}
	return pages, nil
}

func stagePage(ctx context.Context, db *sql.DB, p Plan, g Gap, offset int, promised bool, call Call, seen map[string]bool) (tushare.ResponseData, error) {
	var d tushare.ResponseData
	var body []byte
	var hash string
	args := []any{p.Digest, g.Day, g.Dataset, g.Code, offset}
	e := db.QueryRowContext(ctx, `select hash,body from breadth.source_page where plan=$1 and day=$2 and dataset=$3 and code=$4 and start_row=$5`, args...).Scan(&hash, &body)
	if e == nil {
		if json.Unmarshal(body, &d) != nil || digest(d) != hash {
			return d, ErrConflict
		}
		if promised && len(d.Items) == 0 {
			return d, ErrInvalid
		}
		_, e = normalize(g, d, seen, offset)
		return d, e
	}
	if e != sql.ErrNoRows {
		return d, e
	}
	params := map[string]any{"trade_date": strings.ReplaceAll(g.Day, "-", ""), "offset": offset, "limit": pageSize}
	if g.Dataset == "index_weight" {
		delete(params, "trade_date")
		params["index_code"] = g.Code
		params["start_date"] = strings.ReplaceAll(g.Day, "-", "")
		params["end_date"] = strings.ReplaceAll(g.End, "-", "")
	} else if g.Code != "" {
		params["ts_code"] = g.Code
	}
	var resp *tushare.Response
	for attempt := 0; attempt < 3; attempt++ {
		if e = reserve(ctx, db, p); e != nil {
			return d, e
		}
		resp, e = call(ctx, g.Dataset, params, fields[g.Dataset])
		if e == nil {
			break
		}
		var upstream *tushare.UpstreamError
		if !errors.As(e, &upstream) {
			return d, e
		}
		if upstream.HTTPStatus != 429 || attempt == 2 {
			return d, fmt.Errorf("provider HTTP %d API code %d", upstream.HTTPStatus, upstream.Code)
		}
		select {
		case <-ctx.Done():
			return d, ctx.Err()
		case <-time.After(time.Second << attempt):
		}
	}
	if resp == nil || resp.Code != 0 {
		return d, ErrInvalid
	}
	d = resp.Data
	if promised && len(d.Items) == 0 {
		return d, ErrInvalid
	}
	if _, e = normalize(g, d, seen, offset); e != nil {
		return d, e
	}
	body, e = json.Marshal(d)
	if e != nil {
		return d, e
	}
	_, e = db.ExecContext(ctx, `insert into breadth.source_page(plan,day,dataset,code,start_row,hash,body) values($1,$2,$3,$4,$5,$6,$7)`, append(args, digest(d), string(body))...)
	return d, e
}
