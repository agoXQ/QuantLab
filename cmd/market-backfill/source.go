package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"regexp"
	"strings"
	"time"

	domainErr "github.com/agoXQ/QuantLab/app/market/domain/errors"

	"github.com/agoXQ/QuantLab/app/market/infrastructure/provider/tushare"
)

const marketDate = "20060102"

const priceFields = "ts_code,trade_date,open,high,low,close,pre_close,pct_chg,vol,amount"

const marketFlowFields = "trade_date,net_amount,net_amount_rate,buy_elg_amount,buy_lg_amount,buy_md_amount,buy_sm_amount"

var dailyFields = map[string]string{
	"bak_daily_name":    "ts_code,trade_date,name",
	"bak_basic":         "ts_code,trade_date,name",
	"cyq_perf":          "ts_code,trade_date,cost_15pct,cost_50pct,cost_85pct,winner_rate",
	"margin_detail":     "ts_code,trade_date,rzye,rzmre,rzche",
	"limit_list_d":      "ts_code,trade_date,limit,first_time,last_time,open_times,fd_amount,limit_times",
	"top_list":          "ts_code,trade_date,reason,net_amount",
	"adj_factor":        "ts_code,trade_date,adj_factor",
	"index_daily_major": priceFields,
	"tdx_index":         "ts_code,trade_date,name,idx_type,idx_count",
	"tdx_member":        "ts_code,trade_date,con_code,con_name",
	"tdx_daily":         "ts_code,trade_date,open,high,low,close,pre_close,pct_change,vol,amount,up_num,down_num,limit_up_num,limit_down_num,3day,pe,pb",
	"sw_daily":          "ts_code,trade_date,name,open,high,low,close,pct_change,vol,amount,pe,pb",
	"daily":             priceFields,
	"index_daily":       priceFields,
	"fund_daily":        priceFields,
	"daily_basic":       "ts_code,trade_date,turnover_rate,pe,pe_ttm,pb,ps,ps_ttm,dv_ratio,total_mv,circ_mv,volume_ratio,turnover_rate_f,total_share,float_share,free_share,dv_ttm",
	"stk_limit":         "ts_code,trade_date,up_limit,down_limit",
	"stock_st":          "ts_code,trade_date,name",
	"suspend_d":         "ts_code,trade_date,suspend_type,suspend_timing",
	"bak_daily":         "ts_code,trade_date,selling,buying",
	"etf_share_size":    "ts_code,trade_date,etf_name,exchange,total_share,total_size,nav,close",
	"dc_daily":          "ts_code,trade_date,close,pct_change,amount,category",
	"dc_index":          "ts_code,trade_date,name,idx_type,up_num,down_num",
	"dc_member":         "ts_code,trade_date,con_code,name",
	"moneyflow_mkt_dc":  marketFlowFields,
	"moneyflow_ind_dc":  "trade_date,ts_code,name,content_type,pct_change,net_amount,net_amount_rate",
	"moneyflow_dc":      "trade_date,ts_code,name,pct_change,net_amount,net_amount_rate,buy_elg_amount,buy_lg_amount,buy_md_amount,buy_sm_amount",
}

var referenceFields = map[string]string{
	"stock_basic": "ts_code,name,exchange,list_date,list_status,delist_date",
	"etf_basic":   "ts_code,csname,exchange,list_date,list_status,index_code,index_name",
}

var fullCode = regexp.MustCompile(`^[[:alnum:]]+\.[[:alnum:]]+$`)

type source struct {
	reportLimit int
	formula     bool
	client      *tushare.Client
	periodsFrom time.Time
}

func (s source) tradingDays(ctx context.Context, start, end time.Time) ([]time.Time, error) {
	return s.calendarSegment(ctx, start, end, false)
}
func (s source) calendarSegment(ctx context.Context, start, end time.Time, planning bool) ([]time.Time, error) {
	fields := "cal_date,is_open"
	if planning {
		fields = "exchange," + fields
	}
	params := map[string]any{"exchange": "SSE", "start_date": start.Format(marketDate), "end_date": end.Format(marketDate)}
	rows, err := s.pages(ctx, "trade_cal", fields, params, func(r map[string]any) (string, error) {
		d, _ := r["cal_date"].(string)
		if planning {
			if r["exchange"] != "SSE" || d < start.Format(marketDate) || d > end.Format(marketDate) {
				return "", fmt.Errorf("unexpected calendar row: %s", d)
			}
			if _, err := time.Parse(marketDate, d); err != nil {
				return "", err
			}
		}
		return d, nil
	})
	if err != nil {
		return nil, err
	}
	open := make(map[string]bool, len(rows))
	for _, row := range rows {
		date, _ := row["cal_date"].(string)
		switch row["is_open"] {
		case "1", float64(1), true:
			open[date] = true
		case "0", float64(0), false:
			open[date] = false
		default:
			return nil, fmt.Errorf("invalid calendar status for %s", date)
		}
	}
	var days []time.Time
	for date := start; !date.After(end); date = date.AddDate(0, 0, 1) {
		active, ok := open[date.Format(marketDate)]
		if !ok {
			return nil, fmt.Errorf("calendar missing %s", date.Format(time.DateOnly))
		}
		if active {
			days = append(days, date)
		}
	}
	return days, nil
}

func (s source) onDay(ctx context.Context, api string, date time.Time) ([]map[string]any, error) {
	if api == "dividend_v2" {
		return s.distributions(ctx, date, true)
	}
	if api == "dividend" {
		return s.exDividends(ctx, date)
	}
	day := date.Format(marketDate)
	key := func(row map[string]any) (string, error) {
		return dailyKey(row, api, day, day)
	}
	if api == "dc_index" {
		var all []map[string]any
		seen := make(map[string]bool)
		for _, category := range []string{"概念板块", "行业板块", "地域板块"} {
			rows, err := s.pages(ctx, api, dailyFields[api], map[string]any{"trade_date": day, "idx_type": category}, key)
			if err != nil {
				return nil, err
			}
			for _, row := range rows {
				code := row["ts_code"].(string)
				name, _ := row["name"].(string)
				if seen[code] || row["idx_type"] != category || strings.TrimSpace(name) == "" || !strings.HasSuffix(code, ".DC") {
					return nil, fmt.Errorf("ambiguous dc_index identity %s on %s", code, day)
				}
				seen[code] = true
				all = append(all, row)
			}
		}
		return all, nil
	}
	// Keep historical names separate from the intraday buying/selling projection.
	if api == "bak_daily_name" {
		return s.pages(ctx, "bak_daily", dailyFields[api], map[string]any{"trade_date": day}, key)
	}
	rows, err := s.pages(ctx, api, dailyFields[api], map[string]any{"trade_date": day}, key)
	if err != nil || api != "daily" {
		return rows, err
	}
	traded := rows[:0]
	for _, row := range rows {
		if !tushare.IsNoTradeDaily(row) {
			traded = append(traded, row)
		}
	}
	return traded, nil
}

func (s source) marketFlowHistory(ctx context.Context, from, to time.Time) (map[string][]map[string]any, error) {
	start, end := from.Format(marketDate), to.Format(marketDate)
	rows, err := s.pages(ctx, "moneyflow_mkt_dc", marketFlowFields, map[string]any{"start_date": start, "end_date": end}, func(row map[string]any) (string, error) {
		return dailyKey(row, "moneyflow_mkt_dc", start, end)
	})
	if err != nil {
		return nil, err
	}
	days := make(map[string][]map[string]any, len(rows))
	for _, row := range rows {
		days[row["trade_date"].(string)] = []map[string]any{row}
	}
	return days, nil
}

func (s source) indexHistory(ctx context.Context, codes []string, from, to time.Time) (map[string][]map[string]any, error) {
	start, end := from.Format(marketDate), to.Format(marketDate)
	days := make(map[string][]map[string]any)
	for _, code := range codes {
		params := map[string]any{"ts_code": code, "start_date": start, "end_date": end}
		rows, err := s.pages(ctx, "index_daily", priceFields, params, func(row map[string]any) (string, error) {
			if row["ts_code"] != code {
				return "", fmt.Errorf("index_daily returned an unexpected code for %s", code)
			}
			return dailyKey(row, "index_daily", start, end)
		})
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			date := row["trade_date"].(string)
			days[date] = append(days[date], row)
		}
	}
	return days, nil
}

func (s source) references(ctx context.Context, api string) ([]map[string]any, error) {
	var result []map[string]any
	for _, status := range []string{"L", "D", "P"} {
		if api == "etf_basic" && status == "P" {
			continue
		}
		rows, err := s.pages(ctx, api, referenceFields[api], map[string]any{"list_status": status}, func(row map[string]any) (string, error) {
			code, _ := row["ts_code"].(string)
			if !fullCode.MatchString(code) || row["list_status"] != status {
				return "", fmt.Errorf("%s returned an invalid code or listing status", api)
			}
			return code, nil
		})
		if err != nil {
			return nil, err
		}
		if status == "L" && len(rows) == 0 {
			return nil, fmt.Errorf("%s returned no listed securities", api)
		}
		for _, row := range rows {
			if api == "etf_basic" {
				row["name"] = row["csname"]
			}
			for _, field := range []string{"list_date", "delist_date"} {
				if raw, ok := row[field].(string); ok && raw != "" {
					date, err := time.Parse(marketDate, raw)
					if err != nil {
						return nil, fmt.Errorf("%s returned an invalid %s", api, field)
					}
					row[field] = date.Format(time.DateOnly)
				} else {
					row[field] = nil
				}
			}
		}
		result = append(result, rows...)
	}
	return result, nil
}

func dailyKey(row map[string]any, api, start, end string) (string, error) {
	code, _ := row["ts_code"].(string)
	date, _ := row["trade_date"].(string)
	_, dateErr := time.Parse(marketDate, date)
	if dateErr != nil || date < start || date > end || (api != "moneyflow_mkt_dc" && !fullCode.MatchString(code)) {
		return "", fmt.Errorf("%s returned an invalid code or trade date", api)
	}
	if api == "top_list" || api == "limit_list_d" || api == "cyq_perf" || api == "margin_detail" {
		id := code + ":" + date
		observed := false
		for _, k := range strings.Split(dailyFields[api], ",")[2:] {
			v, present := row[k]
			if !present {
				return "", fmt.Errorf("%s missing %s", api, k)
			}
			if k == "reason" || k == "limit" {
				label, ok := v.(string)
				if !ok || strings.TrimSpace(label) == "" {
					return "", fmt.Errorf("invalid %s", k)
				}
				id += ":" + label
				continue
			}
			if v == nil || k == "first_time" || k == "last_time" {
				continue
			}
			f, ok := v.(float64)
			// DaoShare can report winner rates just above 100 or a negative
			// repayment sentinel. Neither is evidence of a real measurement.
			if ok && !math.IsInf(f, 0) && ((k == "winner_rate" && (f > 100 || f < 0)) || (k == "rzche" && f < 0)) {
				row[k] = nil
				continue
			}
			if !ok || math.IsNaN(f) || math.IsInf(f, 0) || (k != "net_amount" && f < 0) {
				return "", fmt.Errorf("invalid %s", k)
			}
			observed = true
		}
		if !observed && api != "limit_list_d" && api != "top_list" {
			return "", fmt.Errorf("empty %s", api)
		}
		return id, nil
	}
	if api == "adj_factor" {
		factor, err := nullableNumber(row["adj_factor"])
		if err != nil || factor <= 0 || !companyReportDataset.MatchString("fina_mainbz/"+code) {
			return "", fmt.Errorf("invalid adjustment factor for %s", code)
		}
	}
	if api == "moneyflow_mkt_dc" {
		if _, ok := row["net_amount"].(float64); !ok {
			return "", errors.New("moneyflow_mkt_dc returned invalid net amount")
		}
		return date, nil
	}
	if api == "stk_limit" && row["up_limit"] != nil && row["down_limit"] != nil {
		hi, e := nullableNumber(row["up_limit"])
		lo, f := nullableNumber(row["down_limit"])
		if e != nil || f != nil || hi < lo {
			return "", errors.New("invalid limit pair")
		}
	}
	if api == "stk_limit" && (row["up_limit"] == nil && row["down_limit"] == nil) {
		return "", fmt.Errorf("stk_limit returned no limits for %s", code)
	}
	if api == "daily" && tushare.IsNoTradeDaily(row) {
		return code + ":" + date, nil
	}
	if api == "daily" || api == "index_daily" {
		for _, key := range []string{"open", "high", "low", "close"} {
			v, ok := row[key].(float64)
			if !ok || v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
				return "", fmt.Errorf("%s returned invalid %s for %s", api, key, code)
			}
		}
		low, high := row["low"].(float64), row["high"].(float64)
		open, close := row["open"].(float64), row["close"].(float64)
		if low > math.Min(open, close) || high < math.Max(open, close) {
			return "", fmt.Errorf("%s returned inconsistent OHLC for %s", api, code)
		}
	}
	if api == "suspend_d" {
		kind, _ := row["suspend_type"].(string)
		if kind != "S" && kind != "R" {
			return "", fmt.Errorf("invalid suspension type %q", kind)
		}
		timing, ok := row["suspend_timing"].(string)
		if !ok && row["suspend_timing"] != nil {
			return "", errors.New("invalid suspension timing")
		}
		return code + ":" + date + ":" + kind + ":" + timing, nil
	}
	if api == "tdx_index" {
		count, ok := row["idx_count"].(float64)
		name, _ := row["name"].(string)
		kind, _ := row["idx_type"].(string)
		if !ok || count < 0 || count != math.Trunc(count) || name == "" || kind == "" {
			return "", fmt.Errorf("tdx_index returned invalid catalogue metadata for %s", code)
		}
	}
	if api == "dc_member" || api == "tdx_member" {
		member, _ := row["con_code"].(string)
		if !fullCode.MatchString(member) {
			return "", fmt.Errorf("%s returned an invalid constituent code", api)
		}
		return code + ":" + date + ":" + member, nil
	}
	return code + ":" + date, nil
}

// Read an extra page at the requested limit when has_more is absent/false.
// Some APIs enforce a smaller limit and use has_more to signal more rows.
var errSkipSourceRow = errors.New("skip source row")

func (s source) pages(ctx context.Context, api, fields string, params map[string]any, key func(map[string]any) (string, error)) ([]map[string]any, error) {
	limit := 2000
	switch api {
	case "bak_basic":
		limit = 7000
	case "stock_st", "suspend_d", "tdx_index":
		limit = 1000
	case "tdx_member":
		limit = 3000
	case "fina_mainbz":
		limit = 100
	case "disclosure_date":
		limit = 6000
	case "adj_factor":
		limit = 5000
	case "daily", "daily_basic", "bak_daily", "dc_member", "moneyflow_dc", "stk_limit":
		limit = 5000
	}
	names := strings.Split(fields, ",")
	var all []map[string]any
	seen := make(map[string]map[string]any)
	chart := api == "cyq_perf" || api == "top_list" || api == "limit_list_d" || api == "margin_detail"
	params["limit"] = limit
	for offset := 0; offset < 250000; {
		params["offset"] = offset
		response, err := s.requestPage(ctx, api, params, fields)
		if err != nil {
			return nil, err
		}
		data := response.Data
		if len(data.Items) == 0 {
			if data.HasMore {
				return nil, fmt.Errorf("%s has_more on an empty page", api)
			}
			if offset == 0 && (api == "fina_mainbz" || api == "disclosure_date" || api == "dividend" || api == "namechange" || api == "stock_basic" || api == "index_member_all" || api == "tdx_index" || api == "tdx_member" || api == "tdx_daily" || api == "sw_daily" || api == "index_weight") {
				for _, name := range names {
					if data.Index(name) < 0 {
						return nil, fmt.Errorf("%s returned an empty response without field %s", api, name)
					}
				}
			}
			if api == "suspend_d" && offset == 0 && data.Index("suspend_type") < 0 {
				return nil, errors.New("suspend_d returned an empty response without its schema")
			}
			return all, nil
		}
		indices := make([]int, len(names))
		for i, name := range names {
			indices[i] = data.Index(name)
			if indices[i] < 0 {
				return nil, fmt.Errorf("%s missing column %s", api, name)
			}
		}
		for _, item := range data.Items {
			row := make(map[string]any, len(names))
			for i, name := range names {
				if indices[i] >= len(item) {
					return nil, fmt.Errorf("%s truncated row", api)
				}
				row[name] = item[indices[i]]
			}
			id, err := key(row)
			if errors.Is(err, errSkipSourceRow) {
				continue
			}
			if err != nil {
				return nil, err
			}
			if (chart || api == "index_member_all") && seen[id] != nil && reflect.DeepEqual(seen[id], row) {
				continue
			}
			if id == "" || seen[id] != nil {
				return nil, fmt.Errorf("%s empty or duplicate identity %q", api, id)
			}
			seen[id] = row
			all = append(all, row)
		}
		if len(data.Items) < limit && !data.HasMore {
			return all, nil
		}
		offset += len(data.Items)
	}
	return nil, errors.New("market source pagination exceeded 250000 rows")
}

func (s source) requestPage(ctx context.Context, api string, params map[string]any, fields string) (*tushare.Response, error) {
	for attempt := 0; ; attempt++ {
		response, err := s.client.Call(ctx, api, params, fields)
		if err == nil || attempt == 2 || !retryable(err) {
			return response, err
		}
		timer := time.NewTimer(time.Duration(attempt+1) * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}

func retryable(err error) bool {
	return errors.Is(err, domainErr.ErrProviderUnavailable) ||
		strings.HasPrefix(err.Error(), "tushare http 429:") ||
		strings.HasPrefix(err.Error(), "tushare http 502:") ||
		strings.HasPrefix(err.Error(), "tushare http 503:") ||
		strings.HasPrefix(err.Error(), "tushare http 504:")
}
