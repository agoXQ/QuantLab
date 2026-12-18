package ops

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

type filters struct {
	Start, End                                 time.Time
	Kind, Unit, Status, Level, Keyword, Cursor string
}

var unitPattern = regexp.MustCompile(`^quantlab[-@][a-zA-Z0-9@_.:-]{1,120}\.service$`)
var statusPattern = regexp.MustCompile(`^([1-5][0-9]{2}|5xx)$`)
var sensitive = regexp.MustCompile(`(?i)authorization|(?:set-)?cookie|password|passwd|api[_-]?key|token|bearer\s|basic\s|secret|/invite/|eyJ[\w-]+\.\w+|://[^ /]+@`)
var queryString = regexp.MustCompile(`\?[^\s"]*`)

func clean(v string) string {
	v = queryString.ReplaceAllString(v, "")
	if sensitive.MatchString(v) {
		return "[已隐藏敏感日志]"
	}
	return v
}
func fold(v string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + 32
		}
		return r
	}, v)
}
func (q filters) selector() string {
	if !slices.Contains([]string{"", "access", "service", "task", "nginx_error"}, q.Kind) {
		return ""
	}
	parts := []string{`environment="production"`}
	if q.Kind != "" {
		parts = append(parts, "kind="+strconv.Quote(q.Kind))
	} else {
		parts = append(parts, `kind=~"access|service|task|nginx_error"`)
	}
	if q.Status != "" {
		if q.Kind != "access" || !statusPattern.MatchString(q.Status) {
			return ""
		}
		parts = append(parts, "status=~"+strconv.Quote(strings.ReplaceAll(q.Status, "x", ".")))
	}
	if q.Unit != "" {
		if !unitPattern.MatchString(q.Unit) || !(q.Kind == "task" && strings.HasPrefix(q.Unit, "quantlab-") || q.Kind == "service" && strings.HasPrefix(q.Unit, "quantlab@")) {
			return ""
		}
		parts = append(parts, "unit="+strconv.Quote(q.Unit))
	}
	if q.Level != "" {
		if q.Kind == "" || q.Kind == "access" || !slices.Contains(strings.Fields("debug info notice warn warning err error crit critical fatal panic alert emerg"), q.Level) {
			return ""
		}
		parts = append(parts, "level="+strconv.Quote(q.Level))
	}
	return "{" + strings.Join(parts, ",") + "}"
}

type position struct {
	Until   int64
	Skip    int
	Expires int64
}
type line struct {
	ts        int64
	key, text string
	labels    map[string]string
}

func (s *server) fetch(ctx context.Context, selector string, start, end int64, n int) ([]line, *failure) {
	args := url.Values{"query": {selector}, "direction": {"backward"}, "start": {strconv.FormatInt(start, 10)}, "end": {strconv.FormatInt(end, 10)}, "limit": {strconv.Itoa(n)}}
	streams, f := s.query(ctx, s.loki+"/loki/api/v1/query_range", args)
	if f != nil {
		return nil, f
	}
	var lines []line
	for _, st := range streams {
		if st.Stream["environment"] != "production" {
			return nil, upstream
		}
		labels, _ := json.Marshal(st.Stream)
		for _, v := range st.Values {
			var t, body string
			if len(v) < 2 || json.Unmarshal(v[0], &t) != nil || json.Unmarshal(v[1], &body) != nil {
				return nil, upstream
			}
			ts, e := strconv.ParseInt(t, 10, 64)
			if e != nil || ts < start || ts >= end {
				return nil, upstream
			}
			lines = append(lines, line{ts, fmt.Sprintf("%s:%x", labels, sha256.Sum256([]byte(body))), body, st.Stream})
		}
	}
	slices.SortFunc(lines, func(a, b line) int {
		if a.ts > b.ts {
			return -1
		}
		if a.ts < b.ts {
			return 1
		}
		return strings.Compare(a.key, b.key)
	})
	return lines, nil
}
func (s *server) search(ctx context.Context, actor string, q filters) (object, *failure) {
	now := time.Now().UTC()
	if q.Start.IsZero() && q.End.IsZero() {
		q.End = now
		q.Start = now.Add(-15 * time.Minute)
	}
	sel := q.selector()
	if sel == "" || q.Start.Unix() <= 0 || !q.End.After(q.Start) || q.End.After(now) || q.End.Sub(q.Start) > 24*time.Hour {
		return nil, bad
	}
	q.Keyword = fold(strings.TrimSpace(q.Keyword))
	cursor := q.Cursor
	q.Cursor = ""
	q.Start = q.Start.UTC()
	q.End = q.End.UTC()
	params, _ := json.Marshal(q)
	aad := append([]byte(actor+":"), params...)
	pos := position{q.End.UnixNano(), 0, now.Add(10 * time.Minute).Unix()}
	if cursor != "" {
		b, e := base64.RawURLEncoding.DecodeString(cursor)
		if e != nil {
			return nil, bad
		}
		plain, e := s.aead.Open(nil, nil, b, aad)
		if e != nil || json.Unmarshal(plain, &pos) != nil {
			return nil, bad
		}
		if pos.Expires <= now.Unix() {
			return nil, &failure{410, "CURSOR_EXPIRED"}
		}
	}
	items := []object{}
	page := func(more bool) (object, *failure) {
		var next any
		if more {
			b, _ := json.Marshal(pos)
			next = base64.RawURLEncoding.EncodeToString(s.aead.Seal(nil, nil, b, aad))
		}
		return object{"start": stamp(q.Start), "end": stamp(q.End), "items": items, "nextCursor": next, "hasMore": more}, nil
	}
	start := q.Start.UnixNano()
	count, size := 0, 0
	for pos.Until > start {
		const block = 1000
		batch, f := s.fetch(ctx, sel, start, pos.Until, block)
		if f != nil {
			return nil, f
		}
		full := len(batch) == block
		// A full response may contain only part of its oldest timestamp.
		if full {
			edge := batch[len(batch)-1].ts
			for len(batch) > 0 && batch[len(batch)-1].ts == edge {
				batch = batch[:len(batch)-1]
			}
			bucket, f := s.fetch(ctx, sel, edge, edge+1, 5000)
			if f != nil {
				return nil, f
			}
			if len(bucket) == 5000 {
				bucket, f = s.split(ctx, q, edge)
				if f != nil {
					return nil, f
				}
			}
			if len(bucket) == 0 {
				return nil, limit
			}
			batch = append(batch, bucket...)
		}
		skip := pos.Skip
		for i, l := range batch {
			if l.ts+1 == pos.Until && skip > 0 && i < skip && batch[0].ts == l.ts {
				continue
			}
			if l.ts+1 != pos.Until {
				pos.Until = l.ts + 1
				pos.Skip = 0
			}
			if count >= 20000 || size >= 16<<20 {
				return page(true)
			}
			count++
			size += len(l.text)
			body := clean(l.text)
			if strings.Contains(fold(body), q.Keyword) {
				if len(items) == 100 {
					return page(true)
				}
				row := object{"id": fmt.Sprintf("%d-%d", l.ts, pos.Skip), "time": stamp(time.Unix(0, l.ts)), "text": body}
				for _, k := range []string{"kind", "unit", "level", "status"} {
					if v := l.labels[k]; v != "" {
						row[k] = clean(v)
					}
				}
				items = append(items, row)
			}

			pos.Skip++
		}
		if !full {
			return page(false)
		}
		pos.Until = batch[len(batch)-1].ts
		pos.Skip = 0
	}
	return page(false)
}
func (s *server) split(ctx context.Context, q filters, ts int64) ([]line, *failure) {
	if q.Kind != "" {
		return nil, limit
	}
	var out []line
	for _, k := range []string{"access", "nginx_error", "service", "task"} {
		q.Kind = k
		lines, f := s.fetch(ctx, q.selector(), ts, ts+1, 5000)
		if f != nil {
			return nil, f
		}
		if len(lines) == 5000 {
			return nil, limit
		}
		out = append(out, lines...)
	}
	return out, nil
}
