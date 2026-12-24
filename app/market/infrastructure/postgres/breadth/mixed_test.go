package breadth

import (
	"context"
	"database/sql"
	"os"
	"testing"
)

const recoveryDay = "2026-12-24"

func mixedDB(t *testing.T) *sql.DB {
	t.Helper()
	d := os.Getenv("D6_DSN")
	if d == "" {
		t.Skip("requires disposable breadth_rehearsal after running feed writer")
	}
	db, e := sql.Open("postgres", d)
	check(t, e)
	t.Cleanup(func() { db.Close() })
	var name string
	check(t, db.QueryRow("select current_database()").Scan(&name))
	if name != "breadth_rehearsal" {
		t.Fatal("wrong rehearsal database")
	}
	return db
}

// Run the ordinary reader against a commit made by the separate feed binary.
func TestMixedReader(t *testing.T) {
	db := mixedDB(t)
	ctx := context.Background()
	for _, day := range []string{"14", "15", "16", "17", "18", "21", "22", "23", "24"} {
		q := Query{Date: "2026-12-" + day, Scope: "all"}
		x, e := Read(ctx, db, q)
		check(t, e)
		if x["status"] != "ready" || x["as_of"] != recoveryDay || len(x["summary"].([]Result)) != 4 {
			t.Fatalf("date=%s status=%v reason=%v", q.Date, x["status"], x["reason"])
		}
		q.Snapshot = x["snapshot"].(string)
		q.Metric = "above"
		q.Page = 1
		q.Period = 20
		y, e := Read(ctx, db, q)
		check(t, e)
		if y["total"] != x["summary"].([]Result)[1]["above"] {
			t.Fatalf("detail mismatch %v vs %v", y["total"], x["summary"].([]Result)[1]["above"])
		}
	}
}
