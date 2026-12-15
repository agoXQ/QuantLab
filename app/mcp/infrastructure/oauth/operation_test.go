//go:build integration

package oauth

import (
	"database/sql"
	"encoding/base64"
	"github.com/google/uuid"
	"net/url"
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

func TestFormGrantAndDeadline(t *testing.T) {
	ctx := t.Context()
	db, err := sql.Open("postgres", os.Getenv("MCP_TEST_DSN"))
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(err)
	defer db.Close()
	s := Store{db, []byte(strings.Repeat("e", 32)), "https://ql.example/mcp"}
	must(s.Migrate())
	const client = "dialog-migration"
	const cb = "https://host.example/dialog"
	must(s.Register(client, cb))
	// Each authorization is refreshed before use, including the old web-only grant.
	login := func(version int32) Principal {
		t.Helper()
		verifier := strings.Repeat("q", 48)
		id, e := s.Begin(Login{Client: client, Callback: cb, State: "state", Resource: s.Resource, Challenge: base64.RawURLEncoding.EncodeToString(digest(verifier)), Scopes: []string{"research:guide", "strategy:write"}})
		must(e)
		_, e = s.Bind(id, 901)
		must(e)
		result, e := s.Decide(id, 901, Decision{Approve: true, Minutes: 10, Scopes: []string{"research:guide", "strategy:write"}, ConfirmationVersion: version})
		must(e)
		u, e := url.Parse(result)
		must(e)
		pair, e := s.Exchange(client, cb, s.Resource, u.Query().Get("code"), verifier)
		must(e)
		pair, e = s.Refresh(client, s.Resource, pair.Refresh)
		must(e)
		p, e := s.principal(ctx, pair.Access)
		must(e)
		if p.ConfirmationVersion != version {
			t.Fatal("refresh changed approval mode")
		}
		return p
	}
	legacy, p := login(0), login(1)
	must(s.Migrate())
	create := func(pr Principal, id string) (Operation, error) {
		return s.CreateIntent(ctx, pr, id, "digest", []byte("hash"), []byte("data"), false, true)
	}
	if _, e := create(legacy, uuid.NewString()); e != sql.ErrNoRows {
		t.Fatal("legacy grant initiated a dialog", e)
	}
	id := uuid.NewString()
	o, e := create(p, id)
	must(e)
	again, e := create(p, id)
	must(e)
	if !o.Created || again.Created || o.Command != again.Command || !again.FormPending {
		t.Fatal("duplicate dialog")
	}
	yes := true
	if _, e = s.Intent(ctx, p.Owner, o.Command, &yes, o.Digest); e != sql.ErrNoRows {
		t.Fatal("website approved dialog", e)
	}
	if _, e = s.ResolveForm(ctx, legacy, o.Command, o.Digest, "APPROVE"); e != sql.ErrNoRows {
		t.Fatal("other grant approved dialog", e)
	}
	if _, e = s.ResolveForm(ctx, p, o.Command, "changed", "APPROVE"); e != Changed {
		t.Fatal("changed summary", e)
	}
	_, e = db.Exec("UPDATE mcp.operations SET expires_at=now() WHERE command_id=$1", o.Command)
	must(e)
	late, e := s.ResolveForm(ctx, p, o.Command, o.Digest, "APPROVE")
	must(e)
	if late.State != "rejected" || late.Reason != "EXPIRED" {
		t.Fatal("late approval")
	}
	pending, e := create(p, uuid.NewString())
	must(e)
	_, e = db.Exec("UPDATE mcp.grants SET revoked_at=now() WHERE id=$1", p.Grant)
	must(e)
	if _, e = s.ResolveForm(ctx, p, pending.Command, pending.Digest, "APPROVE"); e != sql.ErrNoRows {
		t.Fatal("revoked dialog approved", e)
	}
	var clean bool
	must(db.QueryRow("SELECT count(*)=2 AND bool_and(state='rejected' AND payload IS NULL AND due IS NULL) FROM mcp.operations WHERE grant_id=$1", p.Grant).Scan(&clean))
	if !clean {
		t.Fatal("unapproved payload retained or queued")
	}
}
