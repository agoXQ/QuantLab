//go:build integration

package oauth

import (
	"database/sql"
	"github.com/google/uuid"
	"os"
	"strings"
	"testing"
	"time"
)

func TestOperationStorage(t *testing.T) {
	if os.Getenv("MCP_TEST_DSN") == "" {
		t.Skip("run app/mcp/test-postgres.sh against an isolated database")
	}
	db, e := sql.Open("postgres", os.Getenv("MCP_TEST_DSN"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if e = (Store{DB: db}).Migrate(); e != nil {
		t.Fatal(e)
	}
	var ready bool
	if e = db.QueryRow("SELECT to_regclass('mcp.operations') IS NOT NULL").Scan(&ready); e != nil {
		t.Fatal(e)
	}
	if !ready {
		t.Fatal("no durable operation receipts")
	}
}
func TestCommandRecovery(t *testing.T) {
	if os.Getenv("MCP_TEST_DSN") == "" {
		t.Skip("run app/mcp/test-postgres.sh against an isolated database")
	}
	db, e := sql.Open("postgres", os.Getenv("MCP_TEST_DSN"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	s := Store{db, []byte(strings.Repeat("a", 32)), "https://ql.example/mcp"}
	if e = s.Migrate(); e != nil {
		t.Fatal(e)
	}
	ctx := t.Context()
	if e = s.Register("writer", "https://host.example/cb"); e != nil {
		t.Fatal(e)
	}
	p := Principal{Owner: 89, Client: "writer", Grant: uuid.NewString()}
	if _, e = db.Exec("INSERT INTO mcp.grants(id,owner_id,client_id,resource,scopes,expires_at) VALUES($1,89,'writer',$2,'{research:guide,strategy:write}',now()+interval '1 hour')", p.Grant, s.Resource); e != nil {
		t.Fatal(e)
	}
	id := uuid.NewString()
	f := func(id string) (Operation, error) {
		return s.RequestSave(ctx, p, id, "digest", []byte("hash"), []byte("private"), false)
	}
	results := make(chan Operation, 6)
	for range 6 {
		go func() {
			o, e := f(id)
			if e != nil {
				t.Error(e)
			}
			results <- o
		}()
	}
	first := <-results
	for range 5 {
		if o := <-results; o.Command != first.Command {
			t.Fatal("duplicate")
		}
	}
	if _, e = s.Lookup(ctx, p, id, []byte("different")); e != Conflict {
		t.Fatal(e)
	}
	foreign := p
	foreign.Owner++
	if _, e = s.Lookup(ctx, foreign, id, nil); e != sql.ErrNoRows {
		t.Fatal("foreign receipt", e)
	}
	if _, e = s.Claim(ctx); e != sql.ErrNoRows {
		t.Fatal("premature dispatch")
	}
	no, yes := false, true
	refused, e := f(uuid.NewString())
	if e != nil {
		t.Fatal(e)
	}
	for _, decision := range []*bool{&no, &yes} {
		if o, e := s.Intent(ctx, 89, refused.Command, decision, "digest"); e != nil || o.State != "rejected" || o.Reason != "DECLINED" {
			t.Fatal(o, e)
		}
	}
	if _, e = s.Claim(ctx); e != sql.ErrNoRows {
		t.Fatal("dispatched refused intent")
	}
	if first.Expires.Sub(time.Now()) > 10*time.Minute || time.Until(first.Expires) < 9*time.Minute {
		t.Fatal("expiry")
	}

	if _, e = s.Intent(ctx, 90, first.Command, &yes, "digest"); e != sql.ErrNoRows {
		t.Fatal("foreign confirmation")
	}
	if _, e = s.Intent(ctx, 89, first.Command, &yes, "other"); e != Changed {
		t.Fatal("digest")
	}
	for range 2 {
		if o, e := s.Intent(ctx, 89, first.Command, &yes, "digest"); e != nil || o.State != "accepted" {
			t.Fatal(o, e)
		}
	}
	a, e := s.Claim(ctx)
	if e != nil || string(a.Payload) != "private" {
		t.Fatal(e)
	}
	if _, e = db.Exec("UPDATE mcp.operations SET due=now() WHERE command_id=$1", a.Command); e != nil {
		t.Fatal(e)
	}
	b, e := s.Claim(ctx)
	if e != nil || b.Command != a.Command || b.Attempt != 2 {
		t.Fatal(b, e)
	}
	if e = s.Resolve(ctx, a, 1, 2, ""); e != nil {
		t.Fatal(e)
	}
	if e = s.Resolve(ctx, b, 3, 4, ""); e != nil {
		t.Fatal(e)
	}
	if o, e := f(id); e != nil || o.Version != 4 || o.State != "succeeded" {
		t.Fatal(o, e)
	}
	exp, e := f(uuid.NewString())
	if e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("UPDATE mcp.operations SET expires_at=now() WHERE command_id=$1", exp.Command); e != nil {
		t.Fatal(e)
	}
	if o, e := s.Intent(ctx, 89, exp.Command, nil, ""); e != nil || o.Reason != "EXPIRED" || len(o.Payload) != 0 {
		t.Fatal(o, e)
	}
	var state string
	if e = db.QueryRow("SELECT state FROM mcp.operations WHERE command_id=$1", exp.Command).Scan(&state); e != nil || state != "awaiting_confirmation" {
		t.Fatal("GET mutated intent")
	}
	if o, e := s.Intent(ctx, 89, exp.Command, &yes, "digest"); e != nil || o.Reason != "EXPIRED" {
		t.Fatal(o, e)
	}
	pending, e := f(uuid.NewString())
	if e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("UPDATE mcp.grants SET revoked_at=now() WHERE id=$1", p.Grant); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Intent(ctx, 89, pending.Command, &yes, "digest"); e != sql.ErrNoRows {
		t.Fatal("revoked")
	}

	byRequest, _, err := s.History(ctx, p.Owner, first.Command, "", 2)
	if err != nil || len(byRequest) != 1 || byRequest[0].Request != first.Command {
		t.Fatal("request id lookup", err)
	}
	byAction, _, err := s.History(ctx, p.Owner, "strategy_save", "", 2)
	if err != nil || len(byAction) != 2 || byAction[0].Action != "strategy_save" {
		t.Fatal("tool lookup", err)
	}
	events, cursor, e := s.History(ctx, p.Owner, id, "", 2)
	if e != nil || len(events) != 2 || cursor == "" || events[0].Outcome != "succeeded" {
		t.Fatalf("missing save audit page: %d events, %v", len(events), e)
	}
	rest, next, e := s.History(ctx, p.Owner, id, cursor, 10)
	if e != nil || len(rest) == 0 || next != "" || rest[len(rest)-1].Request != first.Command || rest[0].Seq >= events[1].Seq {
		t.Fatal("incorrect save audit continuation", e)
	}
	for _, event := range append(events, rest...) {
		if event.Client != p.Client || event.Action != "strategy_save" || event.Delta != 0 || event.Outcome == "rejected" {
			t.Fatal("unrelated save audit event")
		}
	}
	if _, _, e := s.History(ctx, p.Owner, pending.ID, cursor, 2); e == nil {
		t.Fatal("cursor crossed operation boundary")
	}
	for _, owner := range []int64{p.Owner, p.Owner + 1} {
		rows, _, err := s.History(ctx, owner, pending.ID, "", 10)
		if err != nil || owner == p.Owner && (len(rows) != 2 || rows[0].Outcome != "rejected") || owner != p.Owner && len(rows) != 0 {
			t.Fatal("incorrect revoked intent audit", err)
		}
	}

	t.Run("legacy initial event only", func(t *testing.T) {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if _, err = tx.Exec("UPDATE mcp.audit_events SET operation_id=NULL WHERE operation_id=$1", id); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if _, err = tx.Exec(schema); err != nil {
				t.Fatal(err)
			}
		}
		var recovered int
		if err = tx.QueryRow("SELECT count(*) FROM mcp.audit_events WHERE operation_id=$1", id).Scan(&recovered); err != nil || recovered != 1 {
			t.Fatal("ambiguous historical audit", recovered, err)
		}
		var initial string
		if err = tx.QueryRow("SELECT operation_id FROM mcp.audit_events WHERE request_id=$1", first.Command).Scan(&initial); err != nil || initial != id {
			t.Fatal("legacy receipt missing", err)
		}
	})
}
