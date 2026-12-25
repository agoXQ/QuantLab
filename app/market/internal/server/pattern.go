package server

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"sort"
	"time"

	"github.com/agoXQ/QuantLab/app/market/domain/marketbar"
	"github.com/agoXQ/QuantLab/app/market/domain/pattern"
	"github.com/agoXQ/QuantLab/app/market/domain/valueobject"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/adjustment"
	store "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/patternstore"
	"github.com/agoXQ/QuantLab/app/market/pb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type PatternServer struct {
	pb.UnimplementedPatternServiceServer
	db            *sql.DB
	cache         store.WindowCache
	SampleVersion string
	FactorSource  string
	slots         chan struct{}
}

func NewPatternServer(db *sql.DB) *PatternServer {
	return &PatternServer{db: db, slots: make(chan struct{}, 2)}
}

type window struct {
	Code string        `json:"code"`
	Name string        `json:"name"`
	Bars []pattern.Bar `json:"bars"`
}
type match struct {
	window
	pattern.Score
}

func adjusted(ctx context.Context, b []*marketbar.MarketBar) ([]pattern.Bar, error) {
	for _, x := range b {
		if x.AdjFactor <= 0 || math.IsNaN(x.AdjFactor) || math.IsInf(x.AdjFactor, 0) {
			return nil, store.ErrMissing
		}
	}
	arr, err := adjustment.NewFactorAdjuster().Apply(ctx, b, valueobject.AdjustmentPre)
	if err != nil {
		return nil, err
	}
	out := make([]pattern.Bar, len(arr))
	for i, x := range arr {
		out[i] = pattern.Bar{Date: store.Day(x.TradeDate), Open: x.Open, High: x.High, Low: x.Low, Close: x.Close, Volume: x.Volume}
	}
	return out, nil
}
func unavailable(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return status.FromContextError(ctx.Err()).Err()
	}
	log.Printf("pattern data unavailable: %v", err)
	return status.Error(codes.Unavailable, "日线或复权因子批次尚未就绪，请稍后重试")
}
func invalid(msg string) error { return status.Error(codes.InvalidArgument, msg) }
func validDay(d string) bool   { _, e := time.Parse(time.DateOnly, d); return e == nil }
func result(v any) (*pb.PatternResult, error) {
	b, e := json.Marshal(v)
	if e != nil {
		return nil, invalid("无效行情数据")
	}
	return &pb.PatternResult{Json: b}, nil
}
func (s *PatternServer) Preview(ctx context.Context, p *pb.PatternPreview) (*pb.PatternResult, error) {
	return s.run(ctx, p, nil)
}
func (s *PatternServer) Screen(ctx context.Context, q *pb.PatternQuery) (*pb.PatternResult, error) {
	if !validDay(q.Start) || !validDay(q.End) || q.Start > q.End || !pattern.Weights(q.Weights).Valid() || q.MinScore < 0 || q.MinScore > 100 || math.IsNaN(q.MinScore) || len(q.GuestCodes) > 5000 || (q.Universe != "all" && q.Universe != "watchlist") {
		return nil, invalid("请核对日期、权重、股票池与最低分")
	}
	return s.run(ctx, q.Preview, q)
}
func (s *PatternServer) run(ctx context.Context, p *pb.PatternPreview, q *pb.PatternQuery) (*pb.PatternResult, error) {
	if p == nil || normalizedStockCode(p.StockCode) == "" || p.End != "" && !validDay(p.End) {
		return nil, invalid("证券代码或日期无效")
	}
	if s.db == nil {
		return nil, unavailable(ctx, store.ErrMissing)
	}
	version := marketbar.RawDailyVersion
	if p.Sample {
		version = s.SampleVersion
		if version == "" {
			return nil, invalid("当前环境未启用历史样本")
		}
	}
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		return nil, status.Error(codes.ResourceExhausted, "匹配任务繁忙，请稍后重试")
	}
	tx, e := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if e != nil {
		return nil, unavailable(ctx, e)
	}
	defer tx.Rollback()
	source := s.FactorSource
	if !p.Sample && (source == "" || source == "daoshare") {
		source = "daoshare"
		version = source
	}
	snap := store.Snapshot{Cache: &s.cache, Tx: tx, Version: version, Sample: p.Sample, FactorSource: source}
	if e = snap.Ready(ctx); e != nil {
		return nil, unavailable(ctx, e)
	}
	end := snap.Date
	if p.End != "" && p.End < end {
		end = p.End
	}
	code := normalizedStockCode(p.StockCode)
	stocks, e := snap.Read(ctx, end, 139, []string{code}, "")
	if e != nil {
		return nil, unavailable(ctx, e)
	}
	if len(stocks) == 0 {
		return nil, invalid("该证券没有可用日线")
	}
	ref := stocks[0]
	raw := ref.History()
	// Never join two disjoint stretches across a missing adjustment factor.
	for i := len(raw) - 1; i >= 0; i-- {
		if raw[i].AdjFactor <= 0 {
			raw = raw[i+1:]
			break
		}
	}
	if len(raw) < 10 {
		return nil, invalid("参考历史不足 10 根或复权因子缺失，请调整截止日")
	}
	preview, e := adjusted(ctx, raw)
	if e != nil {
		return nil, invalid("缺少参考复权因子")
	}
	hash := sha256.New()
	json.NewEncoder(hash).Encode([]any{code, version, snap.Batch, snap.Date, raw})
	revision := fmt.Sprintf("%x", hash.Sum(nil))
	offset := max(0, len(raw)-120)
	out := map[string]any{"source": version, "sample": p.Sample, "as_of": snap.Date, "revision": revision, "reference": window{code, ref.Name, preview[offset:]}, "algorithm_version": "v1"}
	if source == "daoshare" && !p.Sample {
		out["factor_source"] = "daoshare"
	} else if snap.Batch != "" {
		out["factor_source"] = "baostock"
		out["snapshot"] = snap.Batch
		out["covered"] = snap.Covered
		out["total"] = snap.Total
	}
	if q == nil {
		return result(out)
	}
	if revision != q.Revision {
		return nil, invalid("参考行情已变化，请刷新预览")
	}
	start, last := -1, -1
	for i, b := range preview {
		if b.Date == q.Start {
			start = i
		}
		if b.Date == q.End {
			last = i
		}
	}
	n := last - start + 1
	if start < offset || last < 0 || n < 10 || n > 60 {
		return nil, invalid("请选择 10 至 60 根日线")
	}
	warm := 0
	if q.Weights["ma"] > 0 {
		warm = 19
	}
	if start < warm {
		return nil, invalid("均线需要额外 19 根历史，请重选或关闭均线")
	}
	selected, e := adjusted(ctx, raw[start-warm:last+1])
	if e != nil {
		return nil, invalid("缺少参考因子")
	}
	w := pattern.Weights(q.Weights)
	f, e := pattern.Extract(selected, n, w)
	if e != nil {
		return nil, invalid("参考价格异常，请重新选择")
	}
	out["reference"] = window{code, ref.Name, selected[warm:]}
	var pool []string
	if q.Universe == "watchlist" {
		if owner, err := dashboardCaller(ctx); err == nil {
			pool, e = snap.Watch(ctx, owner)
			if e != nil {
				return nil, unavailable(ctx, e)
			}
		} else {
			for _, c := range q.GuestCodes {
				if id := normalizedStockCode(c); id != "" {
					pool = append(pool, id)
				}
			}
		}
		if len(pool) == 0 {
			return nil, invalid("自选股为空，请切换到全部 A 股")
		}
	}
	candidates, e := snap.Read(ctx, snap.Date, n+warm, pool, code)
	if e != nil {
		return nil, unavailable(ctx, e)
	}
	if e = tx.Commit(); e != nil {
		return nil, unavailable(ctx, e)
	}
	if len(candidates) == 0 {
		return nil, invalid("没有可比较证券，请切换股票池")
	}
	items := make([]match, 0)
	skipped := map[string]int{}
	valid := 0
	for _, c := range candidates {
		if ctx.Err() != nil {
			return nil, status.FromContextError(ctx.Err()).Err()
		}
		c.Bars = c.History()
		l := len(c.Bars)
		if l == 0 || store.Day(c.Bars[l-1].TradeDate) != snap.Date {
			skipped["suspended"]++
			continue
		}
		if l < n+warm {
			skipped["history"]++
			continue
		}
		b, err := adjusted(ctx, c.Bars)
		if err != nil {
			skipped["factor"]++
			continue
		}
		g, err := pattern.Extract(b, n, w)
		if err != nil {
			skipped["invalid"]++
			continue
		}
		valid++
		score := pattern.Compare(f, g, w)
		if score.Total >= q.MinScore {
			items = append(items, match{window{c.Code, c.Name, b[warm:]}, score})
		}
	}
	if valid == 0 && skipped["factor"] > 0 {
		return nil, unavailable(ctx, store.ErrMissing)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Total == items[j].Total {
			return items[i].Code < items[j].Code
		}
		return items[i].Total > items[j].Total
	})
	out["weights"] = w.Normalized()
	out["scanned"] = len(candidates)
	out["valid"] = valid
	out["excluded"] = skipped
	out["hits"] = len(items)
	out["items"] = items[:min(50, len(items))]
	return result(out)
}

// WarmPattern shares the same snapshot checks and single flight as Screen.
// It never loads a user's watchlist or holds a transaction between refreshes.
func (s *PatternServer) WarmPattern(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	snap := store.Snapshot{Tx: tx, FactorSource: "daoshare", Cache: &s.cache}
	if err = snap.Ready(ctx); err != nil {
		return err
	}
	return snap.Warm(ctx)
}

func (s *PatternServer) RefreshPatterns(ctx context.Context) {
	for ctx.Err() == nil {
		begin := time.Now()
		attempt, cancel := context.WithTimeout(ctx, 30*time.Second)
		err := s.WarmPattern(attempt)
		cancel()
		if err != nil {
			log.Printf("pattern refresh failed after %v: %v", time.Since(begin), err)
		} else if time.Since(begin) > time.Second {
			log.Printf("pattern refresh complete in %v", time.Since(begin))
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Minute):
		}
	}
}
