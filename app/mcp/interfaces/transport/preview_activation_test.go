//go:build integration

package transport

import (
	"context"
	"database/sql"
	"errors"
	"math/rand/v2"
	"os"
	"strings"
	"testing"
	"time"

	bt "github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/app/mcp/infrastructure/oauth"
	"github.com/agoXQ/QuantLab/pkg/privatecommand"
	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type previewAckClient struct {
	*mockPreviewClient
	ack      func(context.Context, *bt.PreviewAcknowledgement) (*bt.PreviewAcknowledged, error)
	released map[string]bool
}

func (c *previewAckClient) AcknowledgePreview(ctx context.Context, q *bt.PreviewAcknowledgement, _ ...grpc.CallOption) (*bt.PreviewAcknowledged, error) {
	md, _ := metadata.FromOutgoingContext(ctx)
	return c.ack(metadata.NewIncomingContext(ctx, md), q)
}
func (c *previewAckClient) ReleaseUnusedPreview(_ context.Context, q *bt.ExpiredPreview, _ ...grpc.CallOption) (*bt.PreviewRelease, error) {
	c.released[q.PreviewId] = true
	return &bt.PreviewRelease{Released: true}, nil
}

func TestPreviewActivation(t *testing.T) {
	dsn := os.Getenv("MCP_TEST_DSN")
	if dsn == "" {
		t.Skip("requires isolated MCP_TEST_DSN")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	store := oauth.Store{DB: db, Secret: []byte(strings.Repeat("x", 32)), Resource: "https://test.invalid/mcp"}
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	must(store.Migrate())
	c := &previewAckClient{mockPreviewClient: new(mockPreviewClient), released: map[string]bool{}}
	a := newPreviewAccess(t, c)
	a.Owner = rand.Int64N(1<<42) + 1
	a.Principal.Owner, a.Principal.Client = a.Owner, uuid.NewString()
	a.Store = &store
	p := a.Principal
	ctx := t.Context()
	must(store.Register(p.Client, "https://test.invalid/return"))
	exec := func(q string, args ...any) { t.Helper(); _, e := db.Exec(q, args...); must(e) }
	exec("INSERT INTO mcp.grants(id,owner_id,client_id,resource,scopes,expires_at) VALUES($1,$2,$3,$4,'{backtest:run,strategy:read}',now()+interval '1 hour')", p.Grant, p.Owner, p.Client, store.Resource)
	exec("INSERT INTO mcp.authorization_limits VALUES($1,20)", p.Grant)

	accept := func(id string) error {
		_, e := store.Accept(ctx, p, uuid.NewString(), []byte("hash"), oauth.Compute{Preview: id, Digest: "d"})
		return e
	}
	// The transport returns the ID only after a successful remote acknowledgement
	// and a guarded local update. Lose the acknowledgement, expire in flight, and
	// then exercise normal delivery in independent runs.
	for _, mode := range []string{"lost", "rejected", "late", "ok"} {
		id := uuid.NewString()
		called := false
		c.issue = func(context.Context, *bt.PreflightBatchRequest) (bt.BacktestService_PreflightBatchClient, error) {
			return &previewFrames{frames: []*bt.PreflightEvent{{Slot: 1, Event: &bt.PreflightEvent_Result{Result: &bt.PreflightResult{PreviewId: id, Digest: "d", ExpiresMs: time.Now().Add(time.Minute).UnixMilli()}}}}}, nil
		}
		c.ack = func(in context.Context, q *bt.PreviewAcknowledgement) (*bt.PreviewAcknowledged, error) {
			called = true
			if q.ClientId != p.Client || q.GrantId != p.Grant || q.PreviewId != id || q.Digest != "d" || !privatecommand.Valid(in, p.Owner, q) {
				t.Fatal("unbound confirmation")
			}
			var blocked bool
			must(db.QueryRow("SELECT release_due=expires_at FROM mcp.run_preview WHERE id=$1", id).Scan(&blocked))
			if !blocked || !errors.Is(accept(id), oauth.Stale) {
				t.Fatal("accepted before acknowledgement")
			}
			if mode == "lost" {
				return nil, status.Error(codes.Unavailable, "lost acknowledgement")
			}
			if mode == "late" {
				exec("UPDATE mcp.run_preview SET expires_at=now()-interval '1 second',release_due=now()-interval '1 second' WHERE id=$1", id)
			}
			return &bt.PreviewAcknowledged{Acknowledged: mode != "rejected"}, nil
		}
		r := a.preflight(ctx, previewArgs())
		if !called {
			t.Fatal("new credential returned without acknowledgement")
		}
		if mode == "ok" {
			if r.IsError || r.StructuredContent.(object)["preview_id"] != id {
				t.Fatal("not delivered", r)
			}
			must(accept(id))
			if e := accept(id); !errors.Is(e, oauth.Stale) {
				t.Fatal("accepted twice", e)
			}
		} else {
			if !r.IsError || r.StructuredContent.(object)["preview_id"] != nil || !errors.Is(accept(id), oauth.Stale) {
				t.Fatal("unfenced", mode, r)
			}
		}
		exec("UPDATE mcp.run_preview SET expires_at=now()-interval '1 second',release_due=now()-interval '1 second' WHERE id=$1", id)
		must(ReleaseUnused(ctx, store, c))
		if c.released[id] != (mode != "ok") {
			t.Fatal("wrong cleanup", mode)
		}
	}
	if n, e := store.Balance(ctx, p); e != nil || n != 19 {
		t.Fatal("quota", n, e)
	}
}
