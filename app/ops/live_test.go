//go:build integration

package ops

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestLive(t *testing.T) {
	loki, prom := os.Getenv("TEST_LOKI"), os.Getenv("TEST_PROM")
	if !strings.HasPrefix(loki, "http://127.0.0.1:") || !strings.HasPrefix(prom, "http://127.0.0.1:") {
		t.Fatal("use isolated.sh")
	}
	s := New(loki, prom).(*server)
	now := time.Now().UTC().Truncate(time.Second)
	for block := 0; block < 100; block++ {
		v := make([][2]string, 1000)
		for i := range v {
			n := 1000*block + i
			ts := now.Add(-24*time.Hour + time.Duration(n+1)*860*time.Millisecond)
			if n >= 99899 {
				ts = now.Add(-time.Second)
			}
			v[i] = [2]string{strconv.FormatInt(ts.UnixNano(), 10), fmt.Sprintf("method=GET path=/api/v1/market/x status=502 bytes=%d", n)}
		}
		b, _ := json.Marshal(object{"streams": []object{{"stream": object{"kind": "access", "environment": "production", "status": "502"}, "values": v}}})
		res, e := http.Post(loki+"/loki/api/v1/push", "application/json", bytes.NewReader(b))
		if e != nil {
			t.Fatal(e)
		}
		if res.StatusCode != 204 {
			body, _ := io.ReadAll(res.Body)
			t.Fatal(res.Status, string(body))
		}
		res.Body.Close()
	}
	res, err := http.Post(loki+"/flush", "text/plain", nil)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode >= 300 {
		t.Fatal(res.Status)
	}
	time.Sleep(3 * time.Second)
	q := filters{Start: now.Add(-24 * time.Hour), End: now, Kind: "access", Keyword: "MARKET", Status: "5xx"}
	read := func(q filters) object {
		page, f := s.search(context.Background(), "7", q)
		if f != nil {
			t.Errorf("search %v", f)
			return nil
		}
		return page
	}
	seen := map[string]bool{}
	next := q
	for range 3 {
		page := read(next)
		if page == nil {
			return
		}
		items := page["items"].([]object)
		if len(items) != 100 {
			t.Fatalf("short page: %d", len(items))
		}
		for _, row := range items {
			key := row["text"].(string)
			if seen[key] {
				t.Fatalf("repeat %s", key)
			}
			seen[key] = true
		}
		next.Cursor = page["nextCursor"].(string)
	}
	for _, m := range panelQueries("24h") {
		_, err := s.readMetric(context.Background(), m, q.Start, now)
		if err != nil {
			t.Errorf("metric %s: %v", m.key, err)
		}
	}
	dashboard := func() {
		data, f := s.dashboard(context.Background(), "24h", now)
		if f != nil {
			t.Errorf("dashboard %v", f)
			return
		}
		p := data["sections"].(map[string]*panel)["traffic"]
		if p.Values["requests"] != 100000 || p.Values["http5xx"] != 100000 {
			t.Errorf("traffic %+v", p)
		}
	}
	dashboard()
	if t.Failed() {
		return
	}
	sparse := q
	sparse.Keyword = "QL_TEST_PRIVATE_5bc9"
	start := time.Now()
	for i := 1; i <= 8; i++ {
		page := read(sparse)
		if page == nil {
			return
		}
		if len(page["items"].([]object)) != 0 {
			t.Fatal("unexpected match")
		}
		if !page["hasMore"].(bool) {
			t.Log("no match", i, time.Since(start))
			break
		}
		if i == 8 {
			t.Fatal("no progress")
		}
		sparse.Cursor = page["nextCursor"].(string)
	}
	for _, scenario := range []struct {
		name   string
		run    func()
		budget time.Duration
	}{{"first", func() { read(q) }, 2 * time.Second}, {"next", func() { read(next) }, 2 * time.Second}, {"dashboard", dashboard, 4 * time.Second}} {
		d := make(chan time.Duration, 100)
		for range 2 {
			go func() {
				for range 50 {
					start := time.Now()
					scenario.run()
					d <- time.Since(start)
				}
			}()
		}
		var durations []time.Duration
		for range 100 {
			durations = append(durations, <-d)
		}
		slices.Sort(durations)
		t.Log(scenario.name, "p50", durations[49], "p95", durations[94])
		if durations[94] > scenario.budget {
			t.Error("over budget")
		}
	}
}
