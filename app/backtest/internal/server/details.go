package server

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/lib/pq"
	"os"
	"slices"
	"strings"
	"time"
)

// One row per event or holding. Daily explanations project only structured
// facts, never strategy text or arbitrary nested payloads.
var projections = map[string]string{
	"orders": `SELECT (submitted_at AT TIME ZONE 'Asia/Shanghai')::date AS day,id k,stock_code symbol,
 jsonb_build_object('order_id',id::text,'side',side,'quantity',quantity,'status',status,'reason',reason,'limit_price',limit_price,'filled_price',filled_price,'filled_qty',filled_qty) || CASE WHEN settlement IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('settlement',settlement) END body FROM backtest_order WHERE job_id=$1`,
	"trades": `WITH signed AS (
 SELECT *, (trade_time AT TIME ZONE 'Asia/Shanghai')::date AS day,
 CASE side WHEN 'BUY' THEN quantity WHEN 'SELL' THEN -quantity END AS shares
 FROM backtest_trade WHERE job_id=$1 AND ($4='' OR stock_code=$4)
 ), balances AS (
 SELECT *,sum(shares) OVER w AS balance FROM signed
 WINDOW w AS (PARTITION BY stock_code ORDER BY trade_time,id ROWS UNBOUNDED PRECEDING)
 ), numbered AS (
 SELECT *,count(*) FILTER(WHERE balance=shares) OVER w AS cycle,
 bool_and(balance>=0 AND shares IS NOT NULL AND quantity>0) OVER w AS valid
 FROM balances WINDOW w AS (PARTITION BY stock_code ORDER BY trade_time,id ROWS UNBOUNDED PRECEDING)
 ), cycles AS (
 SELECT *,first_value(id) OVER w AS opening_id, min(day) OVER w AS opened,
 max(day) OVER w AS last_day,bool_or(balance=0) OVER w AS closed,
 sum(-shares*price-commission-stamp_duty) OVER w AS pnl
 FROM numbered WINDOW w AS (PARTITION BY stock_code,cycle ORDER BY trade_time,id ROWS BETWEEN UNBOUNDED PRECEDING AND UNBOUNDED FOLLOWING)
 )
 SELECT day,id k,stock_code symbol,
 jsonb_build_object('trade_id',id::text,'order_id',order_id::text,'side',side,'quantity',quantity,'price',price,'commission',commission,'stamp_duty',stamp_duty,'slippage',slippage,
 'cycle_id',CASE WHEN valid THEN stock_code||'/'||opening_id::text END,
 'partial_cycle',NOT valid OR NOT closed OR opened<$2::date OR last_day>$3::date,
 'cycle_net_pnl',CASE WHEN valid AND balance=0 AND opened>=$2::date THEN pnl END) body FROM cycles`,
	"positions": `SELECT trade_date AS day,idx k,p->>'stock_code' symbol,
 jsonb_build_object('quantity',p->'quantity','cost_price',p->'cost_price','market_price',p->'market_price','market_value',p->'market_value') body
 FROM backtest_portfolio_snapshot CROSS JOIN LATERAL jsonb_array_elements(nullif(positions,'null'::jsonb)) WITH ORDINALITY a(p,idx) WHERE job_id=$1`,
	"explanations": `SELECT trade_date AS day,1::bigint k,$4::text symbol,
 jsonb_build_object('evaluated',evaluated,'execution_mode',execution_mode,'rebalance_reason',rebalance_reason,
 'universe_size',universe_size,'events',events) body
 FROM backtest_explain_log CROSS JOIN LATERAL (
 SELECT coalesce(jsonb_agg(jsonb_build_object('kind',kind,'symbol',v->>'stock_code','side',v->>'side','action',v->>'action','status',v->>'status','reason',v->>'reason') ORDER BY kind,n),'[]') events
 FROM (VALUES ('buy',buy_signals),('sell',sell_signals),('ranking',ranking_signals),('submitted',submitted_orders),('matched',matched_orders),('trade',trades)) src(kind,arr)
 CROSS JOIN LATERAL jsonb_array_elements(coalesce(nullif(arr,'null'::jsonb),'[]')) WITH ORDINALITY a(v,n)
 WHERE $4='' OR v->>'stock_code'=$4
 ) filtered WHERE job_id=$1 AND ($4='' OR events!='[]'::jsonb)`,
}

type anchor struct {
	Day, Last string
	Key, Max  int64
}

func signature(binding, raw string) string {
	h := hmac.New(sha256.New, []byte(os.Getenv("MCP_BACKTEST_SECRET")))
	fmt.Fprintf(h, "evidence/v1/%s/%s", binding, raw)
	return base64.RawURLEncoding.EncodeToString(h.Sum(nil))
}
func encodeAnchor(binding string, a anchor) string {
	b, _ := json.Marshal(a)
	raw := base64.RawURLEncoding.EncodeToString(b)
	return raw + "." + signature(binding, raw)
}
func (s *BacktestServiceServer) details(ctx context.Context, x *evidence, q *pb.EvidenceQuery, start, end string) (*pb.EvidenceResult, error) {
	projection, ok := projections[q.Kind]
	if !ok || q.Limit < 1 || q.Limit > 100 || len(q.Symbol) > 32 {
		return reason("INVALID_INPUT")
	}
	db := s.svcCtx.DB
	kinds, err := s.activeKinds(ctx, x.j.UserID)
	if err != nil {
		return nil, unavailable
	}
	if !slices.Contains(kinds, q.Kind) {
		return reason("PERMISSION_REQUIRED")
	}
	binding := fingerprint([]any{x.j.UserID, q.ClientId, q.JobId, q.Kind, q.Symbol, start, end, x.report.GeneratedAt})
	a := anchor{Day: "0001-01-01", Last: "9999-12-31", Max: 1<<63 - 1}
	if q.Cursor != "" {
		raw, sig, ok := strings.Cut(q.Cursor, ".")
		b, e := base64.RawURLEncoding.DecodeString(raw)
		if !ok || e != nil || !hmac.Equal([]byte(sig), []byte(signature(binding, raw))) || json.Unmarshal(b, &a) != nil {
			return reason("INVALID_CURSOR")
		}
	}
	query := evidenceQuery(projection)
	rows, e := db.QueryContext(ctx, query, q.JobId, start, end, q.Symbol, a.Day, a.Key, a.Last, a.Max, q.Limit+1)
	if e != nil {
		return nil, unavailable
	}
	defer rows.Close()
	items := []fields{}
	next := ""
	for rows.Next() {
		if len(items) == int(q.Limit) {
			next = encodeAnchor(binding, a)
			break
		}
		var day, last time.Time
		var k, maxKey int64
		var symbol string
		var body []byte
		if rows.Scan(&day, &k, &symbol, &body, &last, &maxKey) != nil {
			return nil, unavailable
		}
		a.Day = day.Format(time.DateOnly)
		a.Key = k
		if q.Cursor == "" {
			a.Last = last.Format(time.DateOnly)
			a.Max = maxKey
		}
		items = append(items, fields{"date": a.Day, "symbol": symbol, "data": json.RawMessage(body), "source": fields{"job_id": fmt.Sprint(q.JobId), "row": fmt.Sprintf("%s/%s/%d", q.Kind, a.Day, k)}})
	}
	if rows.Err() != nil {
		return nil, unavailable
	}
	availability := "available"
	if len(items) == 0 {
		availability = "no_match"
		if q.Kind == "trades" && x.report.TradeCount == 0 {
			availability = "no_trades"
		}
		if q.Kind == "orders" || q.Kind == "trades" && x.report.TradeCount > 0 || q.Kind == "positions" || q.Kind == "explanations" {
			table := map[string]string{"orders": "backtest_order", "trades": "backtest_trade", "positions": "backtest_portfolio_snapshot", "explanations": "backtest_explain_log"}[q.Kind]
			var anyRows bool
			if e = db.QueryRowContext(ctx, "SELECT EXISTS(SELECT FROM "+table+" WHERE job_id=$1)", q.JobId).Scan(&anyRows); e != nil {
				return nil, unavailable
			}
			if !anyRows {
				availability = "unavailable"
			}
		}
	}
	// A page can be blocked on a relation longer than the remaining grant.
	// Discard the entire projection when the grant changes during the read.
	current, err := s.activeKinds(ctx, x.j.UserID)
	if err != nil {
		return nil, unavailable
	}
	if !slices.Contains(current, q.Kind) {
		return reason("PERMISSION_REQUIRED")
	}
	kinds = current
	missing := []string{}
	for _, kind := range []string{"orders", "trades", "positions", "explanations"} {
		if !slices.Contains(kinds, kind) {
			missing = append(missing, kind)
		}
	}
	return response(fields{"unverifiable_kinds": missing, "job_id": fmt.Sprint(q.JobId), "kind": q.Kind, "availability": availability, "items": items, "count": len(items), "has_more": next != "", "next_cursor": next, "truncated": next != "", "units": fields{"quantity": "shares", "price": "CNY/share", "money": "CNY"}})
}

func evidenceQuery(projection string) string {
	// The only interpolated SQL is one of the four static projections above.
	return `WITH evidence AS (` + projection + `), bounded AS NOT MATERIALIZED (
 SELECT * FROM evidence WHERE day BETWEEN $2 AND $3 AND ($4='' OR symbol=$4)
 AND (day,k)>($5::date,$6::bigint) AND (day,k)<=($7::date,$8::bigint))
 SELECT p.day,p.k,p.symbol,p.body,last.day,last.k
 FROM (SELECT * FROM bounded ORDER BY day,k LIMIT $9) p
 CROSS JOIN (SELECT day,k FROM bounded ORDER BY day DESC,k DESC LIMIT 1) last
 ORDER BY p.day,p.k`
}

func (s *BacktestServiceServer) activeKinds(ctx context.Context, owner int64) ([]string, error) {
	var kinds pq.StringArray
	err := s.svcCtx.DB.QueryRowContext(ctx, `SELECT ARRAY(SELECT DISTINCT k FROM backtest_evidence_access CROSS JOIN LATERAL unnest(kinds) k WHERE owner_id=$1 AND expires_at>now() AND k IN ('orders','trades','positions','explanations') ORDER BY k)`, owner).Scan(&kinds)
	return kinds, err
}

func (s *BacktestServiceServer) EvidencePermissions(ctx context.Context, q *pb.EvidencePermissionsRequest) (*pb.EvidencePermissionsResponse, error) {
	id := s.owner(ctx, q)
	if id <= 0 {
		return nil, unavailable
	}
	kinds, err := s.activeKinds(ctx, id)
	if err != nil {
		return nil, unavailable
	}
	return &pb.EvidencePermissionsResponse{Kinds: kinds}, nil
}
