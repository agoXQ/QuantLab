package logic

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	app "github.com/agoXQ/QuantLab/app/strategy/application/strategy"
	stratErr "github.com/agoXQ/QuantLab/app/strategy/domain/errors"
	pg "github.com/agoXQ/QuantLab/app/strategy/infrastructure/repository/postgres"
	"github.com/agoXQ/QuantLab/app/user/interfaces/middleware"
)

func TestDeletionReferenceLock(t *testing.T) {
	dsn := os.Getenv("QL_RESEARCH_TEST_DSN")
	if dsn == "" {
		t.Skip("isolated postgres required")
	}
	db, err := sql.Open("postgres", scopedDSN(t, dsn))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	schema, err := os.ReadFile("../svc/schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(string(schema)); err != nil {
		t.Fatal(err)
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err = tx.Exec("SELECT pg_advisory_xact_lock(-1::bigint)"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.WithValue(context.Background(), middleware.ContextKey("user_id"), int64(555)), 300*time.Millisecond)
	defer cancel()
	plan := newPlan()
	plan.RequestId = time.Now().String()
	_, err = SaveVersion(ctx, db, allowMember, plan)
	if err == nil || !errors.Is(ctx.Err(), context.DeadlineExceeded) {
		t.Fatalf("save must wait for reference lock: %v", err)
	}
}

func allowMember(context.Context, int64) (bool, error) { return true, nil }

// Use an isolated schema in each database so legacy member fixtures cannot
// refer to IDs allocated by the strategy test.
func scopedDSN(t *testing.T, dsn string) string {
	t.Helper()
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("deletion_%d", time.Now().UnixNano())
	if _, err = db.Exec("CREATE SCHEMA " + name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec("DROP SCHEMA " + name + " CASCADE"); err != nil {
			t.Error(err)
		}
		db.Close()
	})
	if strings.HasPrefix(dsn, "postgres") {
		sep := "?"
		if strings.Contains(dsn, "?") {
			sep = "&"
		}
		return dsn + sep + "search_path=" + name
	}
	return dsn + " search_path=" + name
}

func TestDeletionAcrossStores(t *testing.T) {
	dsn := os.Getenv("QL_RESEARCH_TEST_DSN")
	strategyDSN := os.Getenv("QL_STRATEGY_TEST_DSN")
	if dsn == "" || strategyDSN == "" {
		t.Skip("isolated postgres required")
	}
	db, err := sql.Open("postgres", scopedDSN(t, dsn))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	schema, err := os.ReadFile("../svc/schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(string(schema)); err != nil {
		t.Fatal(err)
	}
	strategies, err := sql.Open("postgres", scopedDSN(t, strategyDSN))
	if err != nil {
		t.Fatal(err)
	}
	defer strategies.Close()
	owner := time.Now().UnixNano()
	ctx := context.WithValue(t.Context(), middleware.ContextKey("user_id"), owner)
	if err = pg.EnsureSchema(ctx, strategies); err != nil {
		t.Fatal(err)
	}
	repo := pg.NewStrategyRepository(strategies)
	offline := false
	service := app.NewService(app.Dependencies{Strategies: repo, Referenced: func(ctx context.Context, id int64) (bool, error) {
		if offline {
			return false, errors.New("offline")
		}
		return Referenced(ctx, db, id)
	}})
	create := func() int64 {
		v, e := service.Create(ctx, app.CreateRequest{AuthorID: owner, Title: "test"})
		if e != nil {
			t.Fatal(e)
		}
		return v.Strategy.ID
	}
	id, second, third := create(), create(), create()
	plan := newPlan()
	plan.RequestId = time.Now().String()
	plan.Members[0].StrategyId = id
	plan.Members[1].StrategyId = second
	v, err := SaveVersion(ctx, db, repo.Available, plan)
	if err != nil {
		t.Fatal(err)
	}
	store := portfolioStore{db}
	if err = store.publishVersion(ctx, repo.Available, v.PortfolioId, v.Version); err != nil {
		t.Fatal(err)
	}
	plan.PortfolioId = v.PortfolioId
	plan.ExpectedVersion = v.Version
	plan.RequestId += "2"
	plan.Members[0].StrategyId = third
	next, err := SaveVersion(ctx, db, repo.Available, plan)
	if err != nil {
		t.Fatal(err)
	}
	for _, sid := range []int64{id, third} {
		if e := service.Delete(ctx, sid, owner); e != stratErr.ErrInUse {
			t.Fatal("published or draft reference lost", e)
		}
	}
	if e := store.publishVersion(ctx, repo.Available, next.PortfolioId, next.Version); e != nil {
		t.Fatal(e)
	}
	offline = true
	if e := service.Delete(ctx, id, owner); e != stratErr.ErrReferenceUnavailable {
		t.Fatal(e)
	}
	offline = false
	if e := service.Delete(ctx, id, owner); e != nil {
		t.Fatal(e)
	}
	if ok, e := repo.Available(ctx, id); ok || e != nil {
		t.Fatal("archived still available", e)
	}
	if e := store.remove(context.WithValue(ctx, middleware.ContextKey("user_id"), owner+1), next.PortfolioId); e == nil {
		t.Fatal("foreign portfolio deleted")
	}
	if e := store.remove(ctx, next.PortfolioId); e != nil {
		t.Fatal(e)
	}
	if ok, e := repo.Available(ctx, second); !ok || e != nil {
		t.Fatal("child removed", e)
	}
	if e := service.Delete(ctx, third, owner); e != nil {
		t.Fatal(e)
	}
	plan.PortfolioId = 0
	plan.ExpectedVersion = 0
	plan.RequestId += "3"
	if _, e := SaveVersion(ctx, db, repo.Available, plan); e == nil {
		t.Fatal("archived strategy accepted")
	}
	items, e := service.List(ctx, app.ListQuery{AuthorID: owner, ExcludeArchived: true})
	if e != nil || len(items) != 1 || items[0].ID != second {
		t.Fatal(items, e)
	}
	if _, e := store.get(ctx, next.PortfolioId); e == nil {
		t.Fatal("deleted portfolio still visible")
	}

}
