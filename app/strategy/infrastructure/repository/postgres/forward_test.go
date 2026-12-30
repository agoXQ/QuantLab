package postgres

import (
	"database/sql"
	"fmt"
	strategy "github.com/agoXQ/QuantLab/app/strategy/domain/strategy"
	_ "github.com/lib/pq"
	"net/url"
	"os"
	"testing"
	"time"
)

func TestForwardPage(t *testing.T) {
	d := os.Getenv("FORWARD_TEST_DSN")
	if d == "" {
		t.Skip("requires loopback postgres")
	}
	u, err := url.Parse(d)
	if err != nil || u.Hostname() != "127.0.0.1" {
		t.Fatal("requires loopback")
	}
	db, err := sql.Open("postgres", d)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	schema := fmt.Sprintf("picker_%d", time.Now().UnixNano())
	if _, err = db.Exec("create schema " + schema + ";set search_path to " + schema); err != nil {
		t.Fatal(err)
	}
	defer db.Exec("drop schema " + schema + " cascade")
	if err = EnsureSchema(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`insert into strategy(author_id,title,description,category,status,deletion_token) values (7,'valid','','','DRAFT',null),(7,'pending','','','DRAFT',gen_random_uuid()),(7,'deleted','','','ARCHIVED',null),(8,'other','','','DRAFT',null)`); err != nil {
		t.Fatal(err)
	}
	repo := NewStrategyRepository(db)
	for offset := 0; offset < 2; offset++ {
		rows, err := repo.List(t.Context(), strategy.ListQuery{AuthorID: 7, ForwardOnly: true, Sort: "id_desc", Limit: 1, Offset: offset})
		if err != nil || len(rows) != 1-offset || offset == 0 && rows[0].Title != "valid" {
			t.Fatal(rows, err)
		}
	}
}
