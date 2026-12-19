//go:build integration

package oauth

import (
	"database/sql"
	"encoding/json"
	"github.com/google/uuid"
	"math/rand/v2"
	"os"
	subprocess "os/exec"
	"strings"
	"testing"
	"time"
)

func TestTerminalSettlement(t *testing.T) {
	dsn := os.Getenv("MCP_TEST_DSN")
	if dsn == "" {
		t.Skip("requires isolated test database")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	s := Store{db, []byte(strings.Repeat("q", 32)), "https://test.invalid/mcp"}
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	ctx := t.Context()
	if raw := os.Getenv("QL_SETTLE_CHILD"); raw != "" {
		var ev Terminal
		must(json.Unmarshal([]byte(raw), &ev))
		got, err := s.Settle(ctx, ev)
		must(err)
		if got != "refunded" {
			t.Fatal(got)
		}
		// Exit without running defers or acknowledging the delivery.
		os.Exit(73)
	}
	must(s.Migrate())
	p := Principal{Owner: rand.Int64N(1<<50) + 1, Client: uuid.NewString(), Grant: uuid.NewString()}
	exec := func(q string, a ...any) { t.Helper(); _, e := db.Exec(q, a...); must(e) }
	exec("INSERT INTO mcp.clients VALUES($1,'https://test.invalid')", p.Client)
	exec("INSERT INTO mcp.grants(id,owner_id,client_id,resource,scopes,expires_at) VALUES($1,$2,$3,$4,'{backtest:run,strategy:read}',now()+interval '1 hour')", p.Grant, p.Owner, p.Client, s.Resource)
	exec("INSERT INTO mcp.authorization_limits VALUES($1,20)", p.Grant)
	run := func(i int) Operation {
		v := uuid.NewString()
		must(s.Remember(ctx, p, v, "ok", time.Now().Add(time.Minute).UnixMilli()))
		opID := uuid.NewString()
		o, e := s.Accept(ctx, p, opID, []byte("a"), Compute{Preview: v, Digest: "ok"})
		must(e)
		dup, e := s.Accept(ctx, p, opID, []byte("a"), Compute{Preview: v, Digest: "ok"})
		must(e)
		if dup.Command != o.Command {
			t.Fatal("duplicate reservation")
		}
		exec("UPDATE mcp.operations SET state='dispatching',attempt=1 WHERE command_id=$1", o.Command)
		o.Attempt = 1
		o.Job = p.Owner + int64(i)
		o.JobStatus = "queued"
		must(s.Resolve(ctx, o, 0, 0, ""))
		var state string
		must(db.QueryRow("select state from mcp.usage_ledger where command_id=$1", o.Command).Scan(&state))
		if state != "held" {
			t.Fatalf("submission already charged: %s", state)
		}
		return o
	}
	first := run(1)
	balance := func(want int) {
		t.Helper()
		v, e := s.Balance(ctx, p)
		must(e)
		if v != want {
			t.Fatalf("balance=%d want=%d", v, want)
		}
	}
	settle := func(o Operation, status, cause string, started bool, want string) {
		t.Helper()
		event := Terminal{o.Command, p.Owner, o.Job, 1, status, cause, started}
		for range 2 {
			got, e := s.Settle(ctx, event)
			must(e)
			if got != want {
				t.Errorf("%s %s => %s want %s", status, cause, got, want)
			}
		}
	}
	batch := []Operation{first}
	for i := 2; i <= 10; i++ {
		batch = append(batch, run(i))
	}
	balance(10)
	for i, o := range batch {
		if i < 6 {
			settle(o, "COMPLETED", "", true, "consumed")
		} else {
			settle(o, "FAILED", []string{"INPUT_SNAPSHOT_CHANGED", "MARKET_DATA_READ_FAILED", "WORKER_LEASE_EXPIRED", "RESULT_PERSIST_FAILED"}[i-6], true, "released")
		}
	}
	balance(14)
	for i := 11; i <= 15; i++ {
		settle(run(i), "CANCELLED", "", false, "released")
	}
	balance(14)
	for i := 16; i <= 19; i++ {
		settle(run(i), "COMPLETED", "", true, "consumed")
	}
	balance(10)
	var total int
	must(db.QueryRow("select coalesce(sum(usage_delta),0) from mcp.audit_events where owner_id=$1", p.Owner).Scan(&total))
	if total != 10 {
		t.Errorf("audit delta=%d", total)
	}
	settle(run(20), "CANCELLED", "", true, "consumed")
	balance(9)
	o := run(21)
	revision := func(command string, want int) {
		t.Helper()
		var number int
		must(db.QueryRow("select coalesce((to_jsonb(l)->>'settlement_revision')::bigint,0) from mcp.usage_ledger l where command_id=$1", command).Scan(&number))
		if number != want {
			t.Errorf("revision=%d want=%d", number, want)
		}
	}
	settle(o, "FAILED", "EXECUTION_FAILED", true, "pending")
	revision(o.Command, 1)
	balance(8)
	settle(o, "FAILED", "DATABASE_UNAVAILABLE", true, "released")
	revision(o.Command, 2)
	for i, cause := range []string{"INPUT_SNAPSHOT_UNAVAILABLE", "WORKER_LEASE_EXPIRED", "DATABASE_UNAVAILABLE", "MARKET_DATA_READ_FAILED", "RESULT_PERSIST_FAILED"} {
		for _, prior := range []bool{false, true} {
			z := run(100 + i*2 + map[bool]int{true: 1}[prior])
			want := "released"
			if prior {
				exec("UPDATE mcp.usage_ledger SET state='consumed' WHERE command_id=$1", z.Command)
				want = "refunded"
			}
			settle(z, "FAILED", cause, true, want)
			revision(z.Command, 1)
			balance(9)
		}
	}
	balance(9)
	unclaimed := run(24)
	if _, err := s.Settle(ctx, Terminal{unclaimed.Command, p.Owner, unclaimed.Job, 0, "FAILED", "DATABASE_UNAVAILABLE", true}); err == nil {
		t.Fatal("accepted impossible generation")
	}
	settle(unclaimed, "FAILED", "DATABASE_UNAVAILABLE", true, "released")
	old := run(22)
	exec("UPDATE mcp.usage_ledger SET created_at=((period-1)+time '23:59:59') AT TIME ZONE 'Asia/Shanghai',period=period-1,state='consumed' WHERE command_id=$1", old.Command)
	before, e := s.MyQuota(ctx, p.Owner)
	must(e)
	payload, e := json.Marshal(Terminal{old.Command, p.Owner, old.Job, 1, "FAILED", "INPUT_SNAPSHOT_UNAVAILABLE", true})
	must(e)
	child := subprocess.CommandContext(ctx, os.Args[0], "-test.run=^TestTerminalSettlement$")
	child.Env = append(os.Environ(), "QL_SETTLE_CHILD="+string(payload))
	if out, err := child.CombinedOutput(); err == nil || child.ProcessState == nil || child.ProcessState.ExitCode() != 73 {
		t.Fatalf("crash probe: %v %s", err, out)
	}
	revision(old.Command, 1)
	settle(old, "FAILED", "INPUT_SNAPSHOT_UNAVAILABLE", true, "refunded")
	after, e := s.MyQuota(ctx, p.Owner)
	must(e)
	if before != after {
		t.Fatal("wrong daily reversal", before, after)
	}
	balance(9)
	if _, e := s.Settle(ctx, Terminal{old.Command, p.Owner, old.Job, 0, "COMPLETED", "", true}); e == nil {
		t.Fatal("late generation accepted")
	}
	balance(9)

	// Reduce the grant to one available slot. Different commands race on the same account.
	exec("UPDATE mcp.authorization_limits SET task_limit=12 WHERE grant_id=$1", p.Grant)
	balance(1)
	errors := make(chan error, 8)
	start := make(chan struct{})
	for range 8 {
		v := uuid.NewString()
		must(s.Remember(ctx, p, v, "ok", time.Now().Add(time.Minute).UnixMilli()))
		go func() {
			<-start
			_, err := s.Accept(ctx, p, uuid.NewString(), []byte("race"), Compute{Preview: v, Digest: "ok"})
			errors <- err
		}()
	}
	close(start)
	won := 0
	for range 8 {
		if err := <-errors; err == nil {
			won++
		} else if err != Budget {
			t.Fatal(err)
		}
	}
	if won != 1 {
		t.Fatal("winners", won)
	}
	balance(0)
	exec("UPDATE mcp.grants SET expires_at=now()-interval '1 second' WHERE id=$1", p.Grant)
	settle(old, "FAILED", "INPUT_SNAPSHOT_UNAVAILABLE", true, "refunded")
	if _, e := s.Balance(ctx, p); e != sql.ErrNoRows {
		t.Fatal("expired grant revived", e)
	}
}
