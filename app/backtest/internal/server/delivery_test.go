package server

import (
	"database/sql"
	store "github.com/agoXQ/QuantLab/app/backtest/infrastructure/frozen"
	"github.com/agoXQ/QuantLab/app/backtest/internal/svc"
	"github.com/agoXQ/QuantLab/app/backtest/migrations"
	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/pkg/privatecommand"
	"github.com/google/uuid"
	"os"
	"strings"
	"testing"
	"time"
)

func previewDatabase(t *testing.T) (*sql.DB, func(string, ...any)) {
	t.Helper()
	dsn := os.Getenv("QL_TEST_PG")
	if dsn == "" {
		t.Skip("set QL_TEST_PG to isolated Postgres")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	run := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	schema := "delivery_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	run("CREATE SCHEMA " + schema)
	t.Cleanup(func() { defer db.Close(); run("DROP SCHEMA " + schema + " CASCADE") })
	run("SET search_path TO " + schema)
	run(migrations.Schema())
	return db, run
}
func TestPreviewDeliveryUpgrade(t *testing.T) {
	db, run := previewDatabase(t)
	run("ALTER TABLE backtest_preflight DROP COLUMN IF EXISTS delivery")
	q := &pb.ResearchCommand{PreviewId: uuid.NewString(), GrantId: uuid.NewString(), CommandId: uuid.NewString(), ClientId: "test", Digest: "h"}
	run("INSERT INTO backtest_preflight(id,owner_id,client_id,grant_id,digest,body,expires_at) VALUES($1,7,'test',$2,'h','body',now()+interval '10 minutes')", q.PreviewId, q.GrantId)
	run(migrations.Schema())
	run(migrations.Schema())
	var defaultValue string
	if err := db.QueryRow("select coalesce(to_jsonb(p)->>'delivery','missing') from backtest_preflight p").Scan(&defaultValue); err != nil {
		t.Fatal(err)
	}
	if defaultValue != "0" {
		t.Fatalf("no legacy delivery state: %s", defaultValue)
	}
	run("UPDATE backtest_preflight SET delivery=1")
	q.AcceptedMs = time.Now().UnixMilli()
	s := NewBacktestServiceServer(&svc.ServiceContext{DB: db})
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	r, err := s.create(t.Context(), tx, 7, q)
	if err != nil || r.Reason != "PREVIEW_EXPIRED_OR_USED" {
		t.Fatalf("pending preview was consumed: %v %v", r, err)
	}
}

func TestPreviewAcknowledgementAndLoss(t *testing.T) {
	s, db, _, q := newBatchFixture(t)
	results, _ := collectBatch(t, s, q.Items[:3])
	client := batchClient(t, s)
	// No poll or disconnected RPC: there is no MCP row to drive expiry.
	if _, e := db.Exec("UPDATE backtest_preflight SET expires_at=now()-interval '1 minute' WHERE id=$1", results[1].PreviewId); e != nil {
		t.Fatal(e)
	}
	gc := store.Store{DB: db}
	collect := func() {
		t.Helper()
		if err := gc.Collect(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	available := func(i uint32, want bool) {
		t.Helper()
		var ok bool
		if e := db.QueryRow("SELECT p.body IS NOT NULL AND r.subject_id IS NOT NULL FROM backtest_preflight p LEFT JOIN replay_ref r ON r.kind='preview' AND r.subject_id=p.id::text WHERE p.id=$1", results[i].PreviewId).Scan(&ok); e != nil || ok != want {
			t.Errorf("slot %d raw input available=%t expected=%t err=%v", i, ok, want, e)
		}
	}
	collect()
	available(1, false)
	ack := func(i uint32, owner int64, want bool) {
		t.Helper()
		a := &pb.PreviewAcknowledgement{PreviewId: results[i].PreviewId, Digest: results[i].Digest, GrantId: q.Items[0].Preview.GrantId, ClientId: "c"}
		r, err := client.AcknowledgePreview(privatecommand.Sign(t.Context(), owner, a), a)
		if err != nil || r.GetAcknowledged() != want {
			t.Fatalf("ack=%v want %t err=%v", r, want, err)
		}
	}
	ack(1, 7, false)
	ack(2, 8, false)
	ack(2, 7, true)
	ack(2, 7, true)
	ack(3, 7, true)
	if _, err := db.Exec("UPDATE backtest_preflight SET expires_at=now()-interval '1 minute'"); err != nil {
		t.Fatal(err)
	}
	collect()
	available(2, true)
	available(3, true)
	// Once acknowledged, only the MCP expiry fence can revoke an unused preview.
	req := &pb.ExpiredPreview{PreviewId: results[2].PreviewId, GrantId: q.Items[0].Preview.GrantId, Digest: results[2].Digest}
	for range 2 {
		if res, e := client.ReleaseUnusedPreview(privatecommand.Sign(t.Context(), 7, req), req); e != nil || !res.GetReleased() {
			t.Fatal(res, e)
		}
	}
	collect()
	available(2, false)
	available(3, true)
}
