package handler

import (
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
)

func TestIntradaySessionsHTTP(t *testing.T) {
	q := &quoteConn{result: map[string]any{"code": "600693.SH", "as_of": "2026-12-28", "server_time": "2026-12-28T13:45:00+08:00"}}
	get := quoteAPI(q)
	const path = "quotes/600693/intraday-sessions?to=2026-12-28"
	w := get(path)
	if w.Code != 200 || !strings.HasSuffix(q.method, "/IntradaySessions") || !strings.Contains(w.Body.String(), `"as_of":"2026-12-28"`) {
		t.Fatalf("sessions status=%d method=%s body=%s", w.Code, q.method, w.Body.String())
	}
	q.err = quoteStatus(codes.Unavailable, "market.quantlab", "CALENDAR_UNAVAILABLE")
	if w = get(path); w.Code != 503 || !strings.Contains(w.Body.String(), `"reason":"CALENDAR_UNAVAILABLE"`) {
		t.Fatal(w.Code, w.Body.String())
	}
	if w = get(path + "&to=2026-12-27"); w.Code != 400 {
		t.Fatal(w.Code, w.Body.String())
	}
}
