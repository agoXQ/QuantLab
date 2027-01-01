package console

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestInterrupted(t *testing.T) {
	l := setup(t)
	s := l.s
	sess := l.open()
	ctx := context.Background()
	for _, committed := range []bool{false, true} {
		b := l.confirmPayload(sess, update)
		q := request{Path: "confirm", Actor: "1", Session: s.digest(sess), Token: strings.Repeat("f", 64), RequestID: newID(), TargetID: "demo", ID: b["operationId"].(string), SQL: update, Confirmation: b["confirmation"].(string)}
		i, err := s.authorizeIntent(ctx, q)
		if err != nil || i == nil {
			t.Fatal(err)
		}
		want := "NOT_COMMITTED"
		if committed {
			done, err := s.applyTarget(ctx, q, s.targets["demo"], *i)
			if err != nil || !done {
				t.Fatal(err)
			}
			want = "COMMITTED"
		}
		// Crash between the control commit and the target transaction,
		// or after the target commit but before reporting the outcome.
		l.api("status", sess, object{"operationId": i.ID}, 202)
		exec(t, s.ctl, "UPDATE ql_console.intent SET next_check=clock_timestamp()-interval '1 second' WHERE state='EXECUTING'")
		if err = s.Reconcile(ctx); err != nil {
			t.Fatal(err)
		}
		if got := l.api("status", sess, object{"operationId": i.ID}, 200)["state"]; got != want {
			t.Fatalf("recovered %v want %s", got, want)
		}
		if !committed {
			if done, _ := s.applyTarget(ctx, q, s.targets["demo"], *i); done || l.value() != "待核对" {
				t.Fatal("late DML after closure")
			}
		}
	}
	b := l.confirmPayload(sess, update)
	r := l.api("status", sess, object{"operationId": b["operationId"], "resolvePending": true}, 200)
	if r["state"] != "CANCELLED" {
		t.Fatal("did not invalidate unaccepted confirmation")
	}
	l.api("confirm", sess, b, 409)
	s.now = func() time.Time { return time.Now().Add(time.Hour) }
	l.api("status", sess, object{"operationId": b["operationId"]}, 403)
}
