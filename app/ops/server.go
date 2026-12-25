// Package ops serves a closed set of read-only queries over a private socket.
package ops

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"
)

type object = map[string]any
type failure struct {
	code   int
	reason string
}

var bad = &failure{400, "INVALID_QUERY"}
var upstream = &failure{502, "UPSTREAM"}
var limit = &failure{503, "QUERY_LIMIT"}

type server struct {
	loki, prom string
	http       *http.Client
	mu         sync.Mutex
	active     map[string]int
	aead       cipher.AEAD
}

func New(loki, prom string) http.Handler {
	key := make([]byte, 32)
	rand.Read(key)
	block, _ := aes.NewCipher(key)
	box, _ := cipher.NewGCMWithRandomNonce(block)
	return &server{loki: loki, prom: prom, http: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Transport: &http.Transport{MaxIdleConnsPerHost: 8}}, active: map[string]int{}, aead: box}
}
func (s *server) admit(actor string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	total := 0
	for _, n := range s.active {
		total += n
	}
	if total >= 8 || s.active[actor] >= 2 {
		return false
	}
	s.active[actor]++
	return true
}
func decode(r *http.Request, out any) bool {
	d := json.NewDecoder(io.LimitReader(r.Body, 16385))
	d.DisallowUnknownFields()
	return d.Decode(out) == nil && d.Decode(new(any)) == io.EOF
}
func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	send := func(data any, f *failure) {
		if f != nil {
			w.WriteHeader(f.code)
			json.NewEncoder(w).Encode(object{"code": f.code, "reason": f.reason, "message": "查询未完成，请检查条件或重试"})
			return
		}
		json.NewEncoder(w).Encode(object{"code": 0, "data": data})
	}
	actor := r.Header.Get("X-Actor")
	if id, e := strconv.ParseInt(actor, 10, 64); id <= 0 || e != nil {
		send(nil, &failure{403, "DENIED"})
		return
	}
	if !s.admit(actor) {
		send(nil, &failure{429, "BUSY"})
		return
	}
	defer func() {
		s.mu.Lock()
		s.active[actor]--
		if s.active[actor] == 0 {
			delete(s.active, actor)
		}
		s.mu.Unlock()
	}()
	ctx, cancel := context.WithTimeout(r.Context(), 5500*time.Millisecond)
	defer cancel()
	switch r.Method + " " + r.URL.Path {
	case "POST /database":
		send(s.database(ctx, r))
	case "POST /dashboard":
		var q struct {
			Window string
			End    time.Time
		}
		if !decode(r, &q) {
			send(nil, bad)
			return
		}
		send(s.dashboard(ctx, q.Window, q.End))
	case "POST /logs/search":
		var q filters
		if !decode(r, &q) {
			send(nil, bad)
			return
		}
		send(s.search(ctx, actor, q))
	default:
		send(nil, bad)
	}
}

type series struct {
	Stream, Metric map[string]string
	Values         [][]json.RawMessage
	Value          []json.RawMessage
}

func (s *server) query(ctx context.Context, base string, args url.Values) ([]series, *failure) {
	req, e := http.NewRequestWithContext(ctx, "GET", base+"?"+args.Encode(), nil)
	if e != nil {
		return nil, upstream
	}
	res, e := s.http.Do(req)
	if e != nil {
		if errors.Is(e, context.DeadlineExceeded) {
			return nil, &failure{504, "TIMEOUT"}
		}
		return nil, upstream
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, upstream
	}
	var response struct {
		Status string
		Data   struct{ Result []series }
	}
	body, e := io.ReadAll(io.LimitReader(res.Body, 17<<20))
	if len(body) >= 17<<20 {
		return nil, limit
	}
	if e != nil || json.Unmarshal(body, &response) != nil || response.Status != "success" || response.Data.Result == nil {
		return nil, upstream
	}
	return response.Data.Result, nil
}
func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }
