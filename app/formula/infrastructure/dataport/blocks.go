package dataport

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"strconv"
	"strings"
	"time"

	domain "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
	market "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"github.com/lib/pq"
)

type blockPayload struct {
	Name       string   `json:"name"`
	Kind       string   `json:"idx_type"`
	Expected   *int     `json:"idx_count"`
	Count      int      `json:"count"`
	Classified int      `json:"classified"`
	Matching   []string `json:"matching"`
	Level1     string   `json:"l1_code"`
	Level2     string   `json:"l2_code"`
	Level3     string   `json:"l3_code"`
	Level1Name string   `json:"l1_name"`
	Level2Name string   `json:"l2_name"`
	Level3Name string   `json:"l3_name"`
}

type indexDescription struct {
	name  string
	count int
}

var blockIndices = map[string]indexDescription{
	"000300.SH": {"沪深300", 300}, "399001.SZ": {"深证成指", 500}, "399006.SZ": {"创业板指", 100},
	"000688.SH": {"科创50", 50}, "899050.BJ": {"北证50", 50}, "000905.SH": {"中证500", 500}, "000852.SH": {"中证1000", 1000},
}

func (p *RepositoryDataPort) LoadBlockDays(ctx context.Context, asOf time.Time, q domain.BlockQuery) (map[time.Time]*domain.BlockDay, error) {
	return p.loadBlockDays(ctx, asOf, q, false, false)
}

// LoadReplayBlockDays preserves the early index cutoff only for legacy snapshots.
// Other feeds retain their own end-of-session visibility rules.
func (p *RepositoryDataPort) LoadReplayBlockDays(ctx context.Context, asOf time.Time, q domain.BlockQuery, legacy bool) (map[time.Time]*domain.BlockDay, error) {
	return p.loadBlockDays(ctx, asOf, q, true, legacy)
}
func (p *RepositoryDataPort) loadBlockDays(ctx context.Context, asOf time.Time, q domain.BlockQuery, replay, legacy bool) (map[time.Time]*domain.BlockDay, error) {
	id := domain.DailySnapshot(ctx)
	if id == "" || id == "0" || p.publishedDB() == nil || len(q.Days) == 0 {
		return nil, nil
	}
	frontier, err := market.ResolveSnapshot(ctx, p.publishedDB(), market.DailySource, id)
	if err != nil {
		return nil, err
	}
	codes, aliases, err := p.blockCodes(ctx, q.Codes)
	if err != nil {
		return nil, err
	}

	tradeTime, cutoff := dailyQueryTime(ctx, asOf)
	last := tradeTime.Format(time.DateOnly)
	pointsByDate := make(map[string]market.BlockPoint)
	dayKeys := make(map[string][]time.Time)
	for _, day := range q.Days {
		date, visible := last, cutoff
		if !day.IsZero() {
			date = day.Format(time.DateOnly)
			if date > last {
				continue
			}
			if date < last {
				y, m, d := day.Date()
				visible = market.VisibilityCutoff(time.Date(y, m, d, 0, 0, 0, 0, time.UTC))
			}
		}
		dayKeys[date] = append(dayKeys[date], day)
		pointsByDate[date] = market.BlockPoint{Date: date, Cutoff: visible}
	}
	var points []market.BlockPoint
	for _, point := range pointsByDate {
		points = append(points, point)
	}
	labels := append([]string(nil), q.MemberLabels...)
	for _, label := range q.MemberLabels {
		for code, idx := range blockIndices {
			if label == idx.name {
				labels = append(labels, code)
			}
		}
	}
	out := make(map[time.Time]*domain.BlockDay, len(q.Days))
	var regular, indices []string
	for _, ds := range q.Datasets {
		if replay && (ds == "index_daily" || ds == "index_daily_major") {
			indices = append(indices, ds)
		} else {
			regular = append(regular, ds)
		}
	}
	if !legacy && len(indices) > 0 {
		indices = append(indices, market.BaoClose, market.ShanghaiClose, market.CSI300Close)
	}
	const batchSize = 16
	for start := 0; start < len(points); start += batchSize {
		group := points[start:min(start+batchSize, len(points))]
		var observations []market.BlockObservation
		if len(regular) > 0 {
			observations, err = market.BlockObservations(ctx, p.publishedDB(), frontier, group, regular, codes, q.AllMembers, labels)
			if err != nil {
				return nil, err
			}
		}
		if len(indices) > 0 {
			atClose := append([]market.BlockPoint(nil), group...)
			for i, point := range atClose {
				date, err := time.Parse(time.DateOnly, point.Date)
				if err != nil {
					return nil, err
				}
				atClose[i].Cutoff = market.DecisionCutoff(date, &point.Cutoff, legacy)
			}
			quotes, err := market.BlockObservations(ctx, p.publishedDB(), frontier, atClose, indices, codes, false, nil)
			if err != nil {
				return nil, err
			}
			observations = append(observations, quotes...)
		}
		if q.Widths || q.Limits || q.Previous || containsDataset(q.Datasets, "daily") {
			marketRows, err := market.MarketObservations(ctx, p.publishedDB(), frontier, group, q.Limits, q.Previous, q.Widths)
			if err != nil {
				return nil, err
			}
			observations = append(observations, marketRows...)
		}
		byDate := make(map[string][]market.BlockObservation)
		for _, item := range observations {
			byDate[item.Date] = append(byDate[item.Date], item)
		}
		for date, items := range byDate {
			data, err := DecodeBlockDay(items, aliases)
			if err != nil {
				return nil, err
			}
			for _, key := range dayKeys[date] {
				out[key] = data
			}
		}
	}
	return out, nil
}

func containsDataset(xs []string, want string) bool {
	for _, x := range xs {
		if x == want {
			return true
		}
	}
	return false
}

func (p *RepositoryDataPort) ReplayAliases(ctx context.Context, codes []string) (map[string]string, error) {
	_, aliases, e := p.blockCodes(ctx, codes)
	return aliases, e
}
func (p *RepositoryDataPort) blockCodes(ctx context.Context, codes []string) ([]string, map[string]string, error) {
	var bare, qualified []string
	aliases := make(map[string]string)
	for _, code := range codes {
		code = strings.ToUpper(code)
		if strings.Contains(code, ".") {
			qualified = append(qualified, code)
		} else {
			bare = append(bare, code)
		}
	}
	if len(bare) == 0 {
		return qualified, aliases, nil
	}
	rows, err := p.publishedDB().QueryContext(ctx, `
		SELECT stock_code,stock_code||'.'||CASE exchange WHEN 'SSE' THEN 'SH' WHEN 'SZSE' THEN 'SZ' WHEN 'BSE' THEN 'BJ' END
		FROM security WHERE asset_type='STOCK' AND exchange IN ('SSE','SZSE','BSE') AND stock_code=ANY($1)`, pq.Array(bare))
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var code, full string
		if err := rows.Scan(&code, &full); err != nil {
			return nil, nil, err
		}
		if aliases[code] != "" {
			return nil, nil, fmt.Errorf("ambiguous exchange")
		}
		aliases[code] = full
		qualified = append(qualified, full)
	}
	return qualified, aliases, rows.Err()
}

// DecodeBlockDay assembles a day from a single publication frontier.
func DecodeBlockDay(observations []market.BlockObservation, aliases map[string]string) (*domain.BlockDay, error) {
	out := &domain.BlockDay{Published: make(map[string]bool), Blocks: make(map[string]domain.BlockMembership),
		Industries: make(map[string]domain.IndustryMembership), Quotes: make(map[string]map[string]float64),
		Width: make(map[string]map[string]float64), Securities: make(map[string]bool), Aliases: aliases}
	conflict := map[string]bool{}
	memberSets := make(map[string]blockPayload)
	catalogue := make(map[string]blockPayload)
	conflictedIndustry := make(map[string]bool)
	for _, item := range observations {
		if len(item.Payload) == 0 {
			out.Published[item.Dataset] = true
			continue
		}
		var data blockPayload
		switch item.Dataset {
		case "stock_basic":
			if isBlockAShare(item.Code) {
				out.Securities[item.Code] = true
			}
		case market.BaoClose, market.ShanghaiClose, market.CSI300Close, "index_daily", "index_daily_major", "tdx_daily", "sw_daily", "market_total", "market_previous", "index_width":
			fields, err := numericBlockFields(item.Payload)
			if err != nil {
				return nil, err
			}
			switch item.Dataset {
			case "market_total":
				out.Total = fields
			case "market_previous":
				if up, ok := fields["up"]; ok {
					out.PreviousUp = &up
				}
			case "index_width":
				if d, ok := blockIndices[item.Code]; ok && fields["classified"] == float64(d.count) && fields["count"] == float64(d.count) {
					out.Width[item.Code] = fields
				}
			default:
				if out.Quotes[item.Code] == nil {
					out.Quotes[item.Code] = fields
				} else {
					if v, ok := fields["close"]; ok {
						if prev, exists := out.Quotes[item.Code]["close"]; exists && prev != v {
							conflict[item.Code] = true
						}
					}
					maps.Copy(out.Quotes[item.Code], fields)
					if conflict[item.Code] {
						delete(out.Quotes[item.Code], "close")
					}
				}
			}
		default:
			if err := json.Unmarshal(item.Payload, &data); err != nil {
				return nil, err
			}
			switch item.Dataset {
			case "tdx_index", "dc_index", "industry_catalogue":
				catalogue[item.Code] = data
			case "tdx_member", "dc_member", "index_weight", "industry_count":
				memberSets[item.Code] = data
			case "index_member_all":
				member := domain.IndustryMembership{Codes: [3]string{data.Level1, data.Level2, data.Level3},
					Names: [3]string{data.Level1Name, data.Level2Name, data.Level3Name}}
				if old, ok := out.Industries[item.Code]; ok && old != member {
					conflictedIndustry[item.Code] = true
				}
				out.Industries[item.Code] = member
			}
		}
	}
	for code := range conflictedIndustry {
		delete(out.Industries, code)
	}
	for code, info := range catalogue {
		members := memberSets[code]
		if strings.HasSuffix(code, ".SI") {
			out.Blocks[code] = domain.BlockMembership{Name: info.Name, Kind: "sw", Count: members.Count, Complete: out.Published["index_member_all"]}
			continue
		}
		memberSource := "tdx_member"
		if strings.HasSuffix(code, ".DC") {
			memberSource = "dc_member"
		}
		out.Blocks[code] = domain.BlockMembership{Name: info.Name, Kind: info.Kind, Count: members.Count,
			Complete: out.Published[memberSource] && info.Expected != nil && *info.Expected >= 0 && *info.Expected == members.Count,
			Matching: memberMap(members.Matching)}
	}
	for code, info := range blockIndices {
		members, exists := memberSets[code]
		// Legacy five-index batches do not claim the optional CSI extension.
		if !exists && (code == "000905.SH" || code == "000852.SH") {
			continue
		}
		out.Blocks[code] = domain.BlockMembership{Name: info.name, Kind: "index", Count: members.Count,
			Complete: out.Published["index_weight"] && members.Count == info.count, Matching: memberMap(members.Matching)}
	}
	return out, nil
}

func memberMap(codes []string) map[string]bool {
	out := make(map[string]bool, len(codes))
	for _, code := range codes {
		out[code] = true
	}
	return out
}

func numericBlockFields(payload []byte) (map[string]float64, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(payload, &raw); err != nil {
		return nil, err
	}
	out := make(map[string]float64)
	for field, value := range raw {
		text := strings.Trim(string(value), `"`)
		if n, err := strconv.ParseFloat(text, 64); err == nil && !math.IsNaN(n) && !math.IsInf(n, 0) {
			out[field] = n
		}
	}
	return out, nil
}

func isBlockAShare(code string) bool {
	if !isSecuritySymbol(code) {
		return false
	}
	symbol, exchange, _ := strings.Cut(code, ".")
	switch exchange {
	case "SH":
		return strings.HasPrefix(symbol, "60") || strings.HasPrefix(symbol, "68")
	case "SZ":
		return strings.HasPrefix(symbol, "00") || strings.HasPrefix(symbol, "30")
	case "BJ":
		return true
	}
	return false
}

func (p *RepositoryDataPort) LoadBlockBarDates(ctx context.Context, req domain.BarsRequest) (map[string][]series.Bar, error) {
	var boards, stocks []string
	for _, input := range req.StockCodes {
		code := strings.ToUpper(input)
		if strings.HasSuffix(code, ".TDX") || strings.HasSuffix(code, ".SI") || isMarketIndex(code) {
			boards = append(boards, input)
		} else {
			stocks = append(stocks, input)
		}
	}
	result := make(map[string][]series.Bar)
	if len(stocks) > 0 {
		stockReq := req
		stockReq.StockCodes = stocks
		var err error
		result, err = p.LoadDailyFieldBars(ctx, stockReq)
		if err != nil {
			return nil, err
		}
	}
	if len(boards) == 0 {
		return result, nil
	}
	snapshot, err := market.ResolveSnapshot(ctx, p.publishedDB(), market.DailySource, domain.DailySnapshot(ctx))
	if err != nil {
		return nil, err
	}
	local, cutoff := dailyQueryTime(ctx, req.AsOfDate)
	req.AsOfDate = local
	scope := p.barsRange(req)
	rows, err := p.publishedDB().QueryContext(ctx, `
		WITH revisions AS MATERIALIZED (
		  SELECT DISTINCT ON (dataset,trade_date) dataset,trade_date,id,withdrawn
		  FROM market_ingest.daily_revision
		  WHERE source='daoshare' AND dataset IN ('tdx_daily','sw_daily','index_daily','index_daily_major')
		    AND trade_date BETWEEN $3 AND $4 AND id<=$1 AND visible_at<=$2
		    AND visible_at<((trade_date+1)::timestamp AT TIME ZONE 'Asia/Shanghai')
		  ORDER BY dataset,trade_date,visible_at DESC,id DESC
		)
		SELECT code.code,d.trade_date
		FROM (SELECT DISTINCT code FROM unnest($5::text[]) code(code)) code
		JOIN LATERAL (
		  SELECT DISTINCT r.trade_date
		  FROM revisions r JOIN market_ingest.daily_revision_row o ON o.revision_id=r.id
		  WHERE NOT r.withdrawn AND o.object_code=upper(code.code) AND (o.payload->>'close')::numeric>0
		  ORDER BY r.trade_date DESC LIMIT $6
		) d ON true
		ORDER BY code.code,d.trade_date`, snapshot, cutoff, scope.Start.Format(time.DateOnly), scope.End.Format(time.DateOnly),
		pq.Array(boards), req.LookbackBars+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var code string
		var bar series.Bar
		if err := rows.Scan(&code, &bar.Timestamp); err != nil {
			return nil, err
		}
		result[code] = append(result[code], bar)
	}
	return result, rows.Err()
}

func isMarketIndex(code string) bool {
	if _, ok := blockIndices[code]; ok {
		return true
	}
	switch code {
	case "000001.SH", "399107.SZ", "399102.SZ":
		return true
	}
	return false
}
