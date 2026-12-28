package console

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Measure the actual JSON envelope, including the confirmation, expiry and
// escaped multibyte data. An oversized preview must not create a new intent.
func TestResponseByteLimit(t *testing.T) {
	for _, path := range []string{"query", "preview"} {
		t.Run(path, func(t *testing.T) {
			l := setup(t)
			now := time.Now().UTC().Truncate(time.Second)
			l.s.now = func() time.Time { return now }
			sess := l.open()
			stmt := "SELECT note FROM demo_note WHERE id=42"
			if path == "preview" {
				stmt = "DELETE FROM demo_note WHERE id=42"
			}
			body, err := json.Marshal(SQL(stmt))
			if err != nil {
				t.Fatal(err)
			}
			run := func(note string) *httptest.ResponseRecorder {
				t.Helper()
				if _, e := l.db.Exec("UPDATE public.demo_note SET note=$1 WHERE id=42", note); e != nil {
					t.Fatal(e)
				}
				return call(l.s, "1", path, sess, string(body))
			}
			sample := "数&据"
			ref := run(sample)
			if ref.Code != 200 {
				t.Fatalf("reference HTTP %d", ref.Code)
			}
			// Allow timing digits to vary for SELECT. Preview has a frozen expiry.
			offsets := []int{-1, 0, 1}
			if path == "query" {
				offsets = []int{-16, 16}
			}
			for _, delta := range offsets {
				target := (2 << 20) + delta
				w := run(sample + strings.Repeat("a", target-ref.Body.Len()))
				if delta > 0 {
					if w.Code != 413 || w.Body.Len() > 512 || !strings.Contains(w.Body.String(), "TOO_LARGE") {
						t.Fatalf("overflow: HTTP %d, %d bytes", w.Code, w.Body.Len())
					}
					continue
				}
				if w.Code != 200 || w.Body.Len() > 2<<20 || (path == "preview" && w.Body.Len() != target) || (path == "query" && w.Body.Len() < target-4) {
					t.Errorf("target %d bytes: HTTP %d, delivered %d", target, w.Code, w.Body.Len())
				}
			}
			if path == "preview" {
				var intents int
				if err := l.s.ctl.QueryRow("SELECT count(*) FROM ql_console.intent").Scan(&intents); err != nil || intents != 3 {
					t.Errorf("expected only the three admitted previews: got %d, err=%v", intents, err)
				}
			}
		})
	}
}
