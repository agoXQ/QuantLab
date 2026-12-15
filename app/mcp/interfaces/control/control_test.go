//go:build integration

package control

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"github.com/agoXQ/QuantLab/app/mcp/infrastructure/oauth"
	"github.com/agoXQ/QuantLab/app/mcp/pb"
	"net/url"
	"os"
	"strings"
	"testing"
)

func TestWebsiteConsent(t *testing.T) {
	db, e := sql.Open("postgres", os.Getenv("MCP_TEST_DSN"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	s := oauth.Store{DB: db, Resource: "https://ql.example/mcp", Secret: []byte(strings.Repeat("a", 32))}
	if e = s.Migrate(); e != nil {
		t.Fatal(e)
	}
	srv := Service{Store: s}
	ctx := context.Background()
	const callback = "https://client.example/return"
	v := strings.Repeat("x", 48)
	h := sha256.Sum256([]byte(v))
	var tokens []string
	for _, client := range []string{"first", "second", "deny"} {
		if e = s.Register(client, callback); e != nil {
			t.Fatal(e)
		}
		id, e := s.Begin(oauth.Login{Client: client, State: "state", Callback: callback, Resource: s.Resource, Challenge: base64.RawURLEncoding.EncodeToString(h[:]), Scopes: []string{"research:guide", "strategy:read"}})
		if e != nil {
			t.Fatal(e)
		}
		a := &pb.Subject{Owner: 72, Id: id}
		if _, e = srv.GetConsent(ctx, a); e != nil {
			t.Fatal(e)
		}
		if _, e = srv.GetConsent(ctx, &pb.Subject{Owner: 73, Id: id}); e == nil {
			t.Fatal("switched owner")
		}
		d := &pb.Decision{Subject: a, Minutes: 10, Approve: true, Scopes: []string{"backtest:run"}}
		if _, e = srv.DecideConsent(ctx, d); e == nil {
			t.Fatal("escalation")
		}
		d.Scopes = []string{"research:guide"}
		if client == "deny" {
			paused := Service{Store: s, StopGrants: true}
			if _, err := paused.DecideConsent(ctx, d); err == nil {
				t.Fatal("consent approved after access stopped")
			}
		}
		srv.StopGrants = client == "deny"
		d.Approve = client != "deny"
		r, e := srv.DecideConsent(ctx, d)
		if e != nil {
			t.Fatal(e)
		}
		u, _ := url.Parse(r.RedirectUri)
		if !d.Approve {
			if u.Query().Get("error") != "access_denied" {
				t.Fatal("denial")
			}
			continue
		}
		p, e := s.Exchange(client, callback, s.Resource, u.Query().Get("code"), v)
		if e != nil {
			t.Fatal(e)
		}
		tokens = append(tokens, p.Access)
	}
	srv.StopGrants = true
	grants, e := srv.ListGrants(ctx, &pb.Subject{Owner: 72})
	if e != nil || len(grants.Items) != 2 {
		t.Fatal(e)
	}
	for _, g := range grants.Items {
		if len(g.Scopes) != 1 {
			t.Fatal("scope reduction")
		}
		if g.ClientId == "first" {
			if _, e = srv.RevokeGrant(ctx, &pb.Subject{Id: g.GrantId, Owner: 72}); e != nil {
				t.Fatal(e)
			}
		}
	}
	if _, e = s.Owner(tokens[0]); e == nil {
		t.Fatal("revoked token")
	}
	if _, e = s.Owner(tokens[1]); e != nil {
		t.Fatal(e)
	}
}

func TestPersonalQuota(t *testing.T) {
	db, e := sql.Open("postgres", os.Getenv("MCP_TEST_DSN"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	s := Service{Store: oauth.Store{DB: db}}
	if e = s.Store.Migrate(); e != nil {
		t.Fatal(e)
	}
	ctx := t.Context()
	if _, err := s.GetMyQuota(ctx, &pb.Subject{Owner: 758, Id: "759"}); err == nil {
		t.Fatal("target override")
	}
	if _, e = db.Exec("INSERT INTO mcp.compute_limits VALUES(759,0,'infinity')"); e != nil {
		t.Fatal(e)
	}
	for id, want := range map[int64]int64{758: 20, 759: 0} {
		v, err := s.GetMyQuota(ctx, &pb.Subject{Owner: id})
		if err != nil || v.Remaining != want || v.Used != 0 || v.Limit != want {
			t.Fatal(v, err)
		}
	}
}
