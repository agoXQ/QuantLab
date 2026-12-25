package ops

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func post(h http.Handler, path, actor, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", path, strings.NewReader(body))
	r.Header.Set("X-Actor", actor)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}
func TestIsolation(t *testing.T) {
	h := New("", "")
	if post(h, "/dashboard", "", "{}").Code != 403 {
		t.Fatal("missing trusted actor must be forbidden")
	}
}
func TestDashboard(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "loki") {
			http.Error(w, "private", 500)
			return
		}
		fmt.Fprint(w, `{"status":"success","data":{"result":[{"values":[[1700000000,"32.8"]]}]}}`)
	}))
	defer s.Close()
	w := post(New(s.URL, s.URL), "/dashboard", "7", "{}")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "32.8") || !strings.Contains(w.Body.String(), `"state":"error"`) || strings.Contains(w.Body.String(), "private") {
		t.Fatal(w.Body)
	}
}
func TestValidation(t *testing.T) {
	for _, b := range []string{`{"kind":"bad"}`, `{"unit":"xx"}`, `{"kind":"service","status":"500"}`, `{"start":"2020-01-01T00:00:00Z"}`, `{"query":"{}"}`} {
		if post(New("", ""), "/logs/search", "7", b).Code != 400 {
			t.Fatalf("accepted %s", b)
		}
	}
}
func TestPagination(t *testing.T) {
	ts := strconv.FormatInt(time.Now().Add(-time.Minute).UnixNano(), 10)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Query().Get("query"), "同步") {
			t.Error("keyword leaked")
		}
		v := [][]string{{ts, "Cookie: secret"}}
		for range 101 {
			v = append(v, []string{ts, "同步.a+ /path?token=secret"})
		}
		json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]any{"result": []any{map[string]any{"stream": map[string]string{"kind": "task", "environment": "production"}, "values": v[:51]}, map[string]any{"stream": map[string]string{"kind": "service", "environment": "production"}, "values": v[51:]}}}})
	}))
	defer s.Close()
	h := New(s.URL, "")
	body := map[string]string{"keyword": " 同步.A+ "}
	for _, want := range []int{100, 1} {
		b, _ := json.Marshal(body)
		w := post(h, "/logs/search", "7", string(b))
		var result struct {
			Data struct {
				Items                  []any
				NextCursor, Start, End string
			}
		}
		json.Unmarshal(w.Body.Bytes(), &result)
		if w.Code != 200 || len(result.Data.Items) != want || strings.Contains(w.Body.String(), "secret") {
			t.Fatalf("expected %d, got %d status %d", want, len(result.Data.Items), w.Code)
		}
		body["start"] = result.Data.Start
		body["end"] = result.Data.End
		body["cursor"] = result.Data.NextCursor
		if want == 100 {
			b, _ = json.Marshal(body)
			if post(h, "/logs/search", "8", string(b)).Code != 400 {
				t.Error("cross-account cursor")
			}
		}
	}
}

func TestConcurrentLimitAndTimeout(t *testing.T) {
	hold := make(chan struct{})
	entered := make(chan struct{}, 2)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		entered <- struct{}{}
		<-hold
		fmt.Fprint(w, `{"status":"success","data":{"result":[]}}`)
	}))
	defer s.Close()
	h := New(s.URL, "")
	done := make(chan int, 2)
	for range 2 {
		go func() { done <- post(h, "/logs/search", "7", "{}").Code }()
		<-entered
	}
	busy := post(h, "/logs/search", "7", "{}")
	close(hold)
	if busy.Code != 429 || <-done != 200 || <-done != 200 {
		t.Fatal("limit or recovery")
	}
	if post(h, "/logs/search", "7", "{}").Code != 200 {
		t.Fatal("slot not released")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 0)
	defer cancel()
	_, f := h.(*server).search(ctx, "7", filters{})
	if f == nil || f.code != 504 {
		t.Fatal("expired query")
	}
}
func FuzzRedaction(f *testing.F) {
	for _, x := range []string{"Cookie: qlfixture", "/reset-password/qlfixture", "/path?key=qlfixture", "Bearer qlfixture"} {
		f.Add(x)
	}
	f.Fuzz(func(t *testing.T, line string) {
		if strings.Contains(clean(line+" Cookie: qlfixture"), "qlfixture") {
			t.Fatal("cookie exposed")
		}
	})
}
func TestRedaction(t *testing.T) {
	for _, v := range []string{"Cookie: qlfixture", "/reset-password/qlfixture", "/path?key=qlfixture", "Bearer qlfixture", "/password-reset/qlfixture"} {
		if strings.Contains(clean(v), "qlfixture") {
			t.Error("unsafe response")
		}
	}
}

func TestHistoryUsesActualSamples(t *testing.T) {
	p := &panel{Series: object{}, Values: map[string]float64{}}
	var st series
	json.Unmarshal([]byte(`{"metric":{"unit":"gateway"},"values":[[1700000000,"0"],[1700000300,"1"]]}`), &st)
	p.add(metric{"api", "history", "", false, true}, st)
	if _, ok := p.Series["service:gateway"]; !ok {
		t.Fatal("per-service series missing")
	}
}

func TestDatabase(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/database" || r.Method != "POST" {
			t.Error("unexpected request")
		}
		fmt.Fprint(w, `{"code":0,"data":{"thresholdMs":1000}}`)
	}))
	defer backend.Close()
	t.Setenv("QL_DB_MONITOR", backend.URL)
	h := New("", "")
	if w := post(h, "/database", "7", `{"window":"1h"}`); w.Code != 200 || !strings.Contains(w.Body.String(), "thresholdMs") {
		t.Fatal(w.Code, w.Body)
	}
	if post(h, "/database", "", "{}").Code != 403 {
		t.Fatal("anonymous")
	}
	if post(h, "/database", "7", `{"sql":"secret"}`).Code != 400 {
		t.Fatal("unknown key")
	}
}
