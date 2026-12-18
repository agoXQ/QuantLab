package ops

import (
	"context"
	"encoding/json"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type metric struct {
	section, key, expr string
	loki, trend        bool
}

func panelQueries(span string) []metric {
	const access = `{environment="production",kind="access"}`
	const api = access + " | logfmt | path=~\"/api/v1(?:/.*)?\""
	return []metric{
		{"api", "history", `quantlab_service_active and on() (quantlab_snapshot_success{collector="services"} == 1) and on() ((time()-quantlab_snapshot_timestamp_seconds)<720)`, false, true},
		{"traffic", "requestsTrend", "sum(count_over_time(" + access + "[1m]))", true, true},
		{"traffic", "http5xxTrend", `sum(count_over_time({environment="production",kind="access",status=~"5.."}[1m]))`, true, true},
		{"traffic", "requests", "sum(count_over_time(" + access + "[" + span + "]))", true, false},
		{"traffic", "http5xx", `sum(count_over_time({environment="production",kind="access",status=~"5.."}[` + span + "]))", true, false},
		{"host", "cpuPct", `100*(1-avg(rate(node_cpu_seconds_total{mode="idle"}[5m])))`, false, true},
		{"host", "memoryPct", "100*(1-node_memory_MemAvailable_bytes/node_memory_MemTotal_bytes)", false, true},
		{"host", "rootDiskPct", `100*(1-node_filesystem_avail_bytes{mountpoint="/"}/node_filesystem_size_bytes{mountpoint="/"})`, false, true},
		{"api", "qps", "sum(rate(" + api + " [1m]))", true, true},
		{"api", "successPct", "100*(sum(count_over_time(" + api + ` | status=~"[23].." [5m])) or vector(0))/sum(count_over_time(` + api + " [5m]))", true, true},
		{"api", "error", "topk(15,sum by (route,status)(count_over_time(" + api + ` | status=~"[45].." | regexp "^.*path=(?P<route>/api/v1/[a-zA-Z_-]+)" [` + span + "])))", true, false},
		{"api", "service", "quantlab_service_active", false, false},
		{"tasks", "progress", `100*sum by(dataset)(quantlab_market_sessions{status="complete"})/sum by(dataset)(quantlab_market_sessions{status="expected"})`, false, false},
		{"tasks", "task", `{environment="production",kind="task",unit=~"quantlab-(market-(sync|backfill|history)|external@[^ ]+)[.]service"}`, true, false},
		{"meta", "snapshot", "quantlab_snapshot_timestamp_seconds", false, false},
		{"meta", "collectors", "quantlab_snapshot_success", false, false},
	}
}

type panel struct {
	State     string             `json:"state"`
	SampledAt *time.Time         `json:"sampledAt"`
	Values    map[string]float64 `json:"values"`
	Series    object             `json:"series"`
	Rows      []object           `json:"rows"`
	Reason    string             `json:"reason,omitempty"`
}

func (s *server) readMetric(ctx context.Context, m metric, start, end time.Time) ([]series, *failure) {
	base := s.prom + "/api/v1/query"
	if m.loki {
		base = s.loki + "/loki/api/v1/query"
	}
	args := url.Values{"query": {m.expr}}
	if m.trend || m.key == "task" {
		base += "_range"
		args.Set("start", stamp(start))
		args.Set("end", stamp(end.Add(-1)))
		if m.trend {
			args.Set("step", strconv.Itoa(int(end.Sub(start).Seconds()/300)+1))
		} else {
			args.Set("end", stamp(end))
			args.Set("direction", "backward")
			args.Set("limit", "1000")
		}
	} else {
		args.Set("time", stamp(end.Add(-1)))
	}
	c, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	return s.query(c, base, args)
}
func (s *server) dashboard(ctx context.Context, window string, end time.Time) (object, *failure) {
	if window == "" {
		window = "15m"
	}
	span := map[string]time.Duration{"15m": 15 * time.Minute, "1h": time.Hour, "24h": 24 * time.Hour}[window]
	now := time.Now().UTC()
	if end.IsZero() {
		end = now
	}
	if span == 0 || end.After(now) || end.Unix() <= 0 {
		return nil, bad
	}
	start := end.Add(-span)
	sections := map[string]*panel{}
	for _, k := range []string{"traffic", "host", "api", "tasks", "meta"} {
		sections[k] = &panel{"empty", nil, map[string]float64{}, object{}, []object{}, ""}
	}
	type result struct {
		m    metric
		data []series
		err  *failure
	}
	metrics := panelQueries(window)
	out := make(chan result, len(metrics))
	slots := make(chan struct{}, 3)
	for _, m := range metrics {
		go func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			data, f := s.readMetric(ctx, m, start, end)
			out <- result{m, data, f}
		}()
	}
	results := map[string]result{}
	var last *failure
	for range metrics {
		r := <-out
		results[r.m.key] = r
		if r.err != nil {
			last = r.err
		}
	}
	if ctx.Err() != nil {
		return nil, &failure{504, "TIMEOUT"}
	}
	ok := 0
	for _, m := range metrics {
		r := results[m.key]
		p := sections[m.section]
		if r.err != nil {
			p.Reason = r.err.reason
			continue
		}
		if m.section != "meta" {
			ok++
		}
		if m.key == "task" {
			p.tasks(r.data)
			continue
		}
		for _, st := range r.data {
			p.add(m, st)
		}
	}
	if ok == 0 {
		return nil, last
	}
	traffic := sections["traffic"]
	if traffic.Values["requests"] > 0 && results["http5xx"].err == nil && len(results["http5xx"].data) == 0 {
		traffic.Values["http5xx"] = 0
	}
	meta := sections["meta"]
	delete(sections, "meta")
	sample := time.Unix(int64(meta.Values["snapshot"]), 0).UTC()
	for key, collector := range map[string]string{"api": "services", "tasks": "coverage"} {
		p := sections[key]
		valid := meta.Values[collector] == 1 && !sample.After(end) && end.Sub(sample) < 12*time.Minute
		rows := []object{}
		for _, row := range p.Rows {
			if row["type"] == "service" || row["type"] == "progress" {
				if !valid {
					continue
				}
				p.SampledAt = &sample
			}
			rows = append(rows, row)
		}
		p.Rows = rows
		if !valid {
			p.Reason = "SNAPSHOT_UNAVAILABLE"
		}
	}
	for _, p := range sections {
		if len(p.Values)+len(p.Rows)+len(p.Series) > 0 {
			p.State = "ok"
		} else if p.Reason != "" {
			p.State = "error"
		}
	}
	return object{"sections": sections, "start": stamp(start), "end": stamp(end), "updatedAt": stamp(now)}, nil
}
func (p *panel) add(m metric, st series) {
	points := st.Values
	if len(st.Value) > 0 {
		points = [][]json.RawMessage{st.Value}
	}
	var trend [][]any
	for _, pair := range points {
		if len(pair) != 2 {
			continue
		}
		var t float64
		var raw string
		if json.Unmarshal(pair[0], &t) != nil || json.Unmarshal(pair[1], &raw) != nil {
			continue
		}
		at := time.UnixMilli(int64(t * 1000)).UTC()
		v, e := strconv.ParseFloat(raw, 64)
		if e != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			if m.trend {
				trend = append(trend, []any{at, nil})
			}
			continue
		}
		if p.SampledAt == nil || at.After(*p.SampledAt) {
			p.SampledAt = &at
		}
		switch m.key {
		case "history", "requestsTrend", "http5xxTrend":
		// Trend-only series must not override the interval total.
		case "collectors":
			p.Values[st.Metric["collector"]] = v
		case "service":
			p.Rows = append(p.Rows, object{"type": "service", "name": clean(st.Metric["unit"]), "active": v == 1})
		case "progress":
			p.Rows = append(p.Rows, object{"type": "progress", "dataset": clean(st.Metric["dataset"]), "completePct": v})
		case "error":
			p.Rows = append(p.Rows, object{"type": "error", "route": clean(st.Metric["route"]), "status": st.Metric["status"], "count": v})
		default:
			p.Values[m.key] = v
		}
		if m.trend {
			trend = append(trend, []any{at, v})
		}
	}
	if len(trend) > 0 {
		key := strings.TrimSuffix(m.key, "Trend")
		if key == "history" {
			key = "service:" + clean(st.Metric["unit"])
		}
		p.Series[key] = trend
	}
}
func (p *panel) tasks(streams []series) {
	latest := map[string]int64{}
	rows := map[string]object{}
	for _, st := range streams {
		unit := st.Stream["unit"]
		if !unitPattern.MatchString(unit) {
			continue
		}
		for _, pair := range st.Values {
			var t, body string
			if len(pair) < 2 || json.Unmarshal(pair[0], &t) != nil || json.Unmarshal(pair[1], &body) != nil {
				continue
			}
			ts, e := strconv.ParseInt(t, 10, 64)
			if e != nil || ts <= latest[unit] {
				continue
			}
			latest[unit] = ts
			state := "unknown"
			body = strings.ToLower(body)
			if strings.Contains(body, "failed") || strings.Contains(body, "失败") {
				state = "failed"
			} else if strings.Contains(body, "finished ") || strings.Contains(body, "succeeded") || strings.Contains(body, "同步完成") {
				state = "success"
			}
			rows[unit] = object{"type": "task", "unit": unit, "lastAt": stamp(time.Unix(0, ts)), "outcome": state}
		}
	}
	for _, row := range rows {
		p.Rows = append(p.Rows, row)
	}
}
