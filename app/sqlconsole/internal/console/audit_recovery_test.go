package console

import (
	"encoding/json"
	"testing"
)

func TestAuditRecoveryNeedsNewPreview(t *testing.T) {
	for _, restart := range []bool{false, true} {
		mode := "reconnect"
		if restart {
			mode = "restart"
		}
		t.Run(mode, func(t *testing.T) {
			l := setup(t)
			session := l.open()
			payload := l.confirmPayload(session, update)
			if err := l.s.ctl.Close(); err != nil {
				t.Fatal(err)
			}
			r := l.api("confirm", session, payload, 503)
			if r["reason"] != "AUDIT_UNAVAILABLE" || l.value() != "待核对" {
				t.Fatal("first confirm must fail closed")
			}
			if restart {
				l.s.Close()
				next, e := Open(t.Context(), l.s.cfg)
				if e != nil {
					t.Fatal(e)
				}
				t.Cleanup(next.Close)
				l.s = next
			} else {
				db, e := connect(l.s.cfg.ControlFile, nil)
				if e != nil {
					t.Fatal(e)
				}
				l.s.ctl = db
			}
			data, _ := json.Marshal(payload)
			w := call(l.s, "1", "confirm", session, string(data))
			var n int
			if e := l.db.QueryRow("SELECT count(*) FROM ql_console.receipt WHERE state='APPLIED'").Scan(&n); e != nil {
				t.Fatal(e)
			}
			if w.Code != 409 || n != 0 || l.value() != "待核对" {
				t.Fatalf("old preview after audit interruption: HTTP %d, APPLIED=%d, changed=%v", w.Code, n, l.value() != "待核对")
			}
			fresh := l.confirmPayload(session, update)
			if got := l.api("confirm", session, fresh, 200); got["state"] != "COMMITTED" || l.value() != "已核对" {
				t.Error("fresh preview cannot commit")
			}
		})
	}
}
