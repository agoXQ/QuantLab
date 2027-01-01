package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBoardHTTP(t *testing.T) {
	r, tokens := reactionFixture(t)
	call := func(t *testing.T, u int, method, path, body string, want int) map[string]any {
		t.Helper()
		q := httptest.NewRequest(method, "/api/v1/community/"+path, strings.NewReader(body))
		q.Header.Set("Content-Type", "application/json")
		if u > 0 {
			q.Header.Set("Authorization", "Bearer "+tokens[u])
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, q)
		if w.Code != want || bytes.Contains(w.Body.Bytes(), []byte("extra_json")) {
			t.Fatalf("%s got %d want %d: %.190s", path, w.Code, want, w.Body)
		}
		var result map[string]any
		if want == 200 || want == 201 {
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
		}
		return result
	}
	t.Run("feed", func(t *testing.T) {
		for _, path := range []string{"board=o", "board=all&board=all", "user_id=1", "author_id=2", "cursor=1", "limit=101", "limit=0"} {
			call(t, 1, "GET", "boards/feed?"+path, "", 400)
		}
		call(t, 0, "GET", "boards/feed?scope=mine", "", 401)
		for _, board := range []string{"stock", "formula", "training", "research", "all&scope=mine"} {
			v := call(t, 1, "GET", "boards/feed?board="+board, "", 200)
			if fmt.Sprint(v["data"]) != "map[items:[]]" || v["meta"].(map[string]any)["has_more"] != false {
				t.Fatal(v)
			}
		}
		first := call(t, 0, "GET", "boards/feed?board=general", "", 200)
		cursor := first["meta"].(map[string]any)["next_cursor"].(string)
		call(t, 1, "GET", "boards/feed?cursor="+cursor, "", 400)
		next := call(t, 0, "GET", "boards/feed?board=general&cursor="+cursor, "", 200)
		for i, v := range []map[string]any{first, next} {
			items := v["data"].(map[string]any)["items"].([]any)
			if len(items) != 20 {
				t.Fatal(len(items))
			}
			for j, row := range items {
				if i+j == 0 {
					continue
				}
				if row.(map[string]any)["content"].(map[string]any)["id"] != float64(99-20*i-j) {
					t.Fatal(row)
				}
			}
		}
	})
	t.Run("author", func(t *testing.T) {
		if !strings.Contains(fmt.Sprint(call(t, 0, "GET", "contents/1", "", 200)), "name:社区用户") {
			t.Fatal("missing fallback")
		}
	})
	t.Run("tags", func(t *testing.T) {
		call(t, 1, "POST", "contents", `{"content_type":"formula","tags":["均线","均线"],"title":"x"}`, 400)
	})
	t.Run("tag roundtrip", func(t *testing.T) {
		body := `{"content_type":"formula","tags":["趋势"," 突破 ","均线"],"title":"讨论","summary":"x"}`
		out := call(t, 1, "POST", "contents", body, 201)
		id := out["data"].(map[string]any)["content_id"]
		detail := fmt.Sprint(call(t, 1, "GET", fmt.Sprintf("contents/%.0f", id), "", 200))
		if !strings.Contains(detail, "tags:[趋势 突破 均线]") || !strings.Contains(detail, "unverified") {
			t.Fatal(detail)
		}
		for _, bad := range []string{strings.Replace(body, "均线", `均线","回调`, 1), strings.Replace(body, "均线", "其它", 1), strings.Replace(body, "formula", "post", 1), strings.Replace(body, "formula", "stock_prediction", 1)} {
			call(t, 1, "POST", "contents", bad, 400)
		}
	})
	t.Run("delete", func(t *testing.T) {
		call(t, 0, "DELETE", "contents/1", "", 401)
		call(t, 1, "DELETE", "contents/1", "", 403)
	})
	t.Run("poll", func(t *testing.T) {
		call(t, 0, "GET", "prediction-polls?ids=1", "", 200)
		call(t, 0, "POST", "contents/1/vote", "{}", 401)
	})
	t.Run("source", func(t *testing.T) { call(t, 0, "GET", "contents/1/formula-source", "", 401) })
}
