package logic

import (
	"context"
	"database/sql"
	"github.com/agoXQ/QuantLab/app/portfolio/pb"
	"github.com/agoXQ/QuantLab/app/user/interfaces/middleware"
	_ "github.com/lib/pq"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"os"
	"strings"
	"testing"
)

func newPlan() *pb.VersionPlan {
	return &pb.VersionPlan{Name: "测试组合", RequestId: "one", Rebalance: "monthly", DrawdownUnits: 120000, Members: []*pb.PortfolioItem{{StrategyId: 1, VersionId: 11, WeightUnits: 400000}, {StrategyId: 2, VersionId: 22, WeightUnits: 600000}}}
}

func TestPlanRules(t *testing.T) {
	for _, f := range []func(*pb.VersionPlan){
		func(x *pb.VersionPlan) { x.Members[0].WeightUnits++ }, func(x *pb.VersionPlan) { x.Members[0].VersionId = 0 }, func(x *pb.VersionPlan) { x.Members[0].StrategyId = 2 }, func(x *pb.VersionPlan) { x.Members = x.Members[:1] }, func(x *pb.VersionPlan) { x.DrawdownUnits = 0 },
	} {
		x := newPlan()
		f(x)
		if normalizePlan(x) == nil {
			t.Fatal("invalid plan accepted")
		}
	}
}

func TestPlanStorage(t *testing.T) {
	dsn := os.Getenv("QL_RESEARCH_TEST_DSN")
	if dsn == "" {
		t.Skip("isolated database required")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	schema, e := os.ReadFile("../svc/schema.sql")
	if e != nil {
		t.Fatal(e)
	}
	// Build a pre-upgrade row and published snapshot without member version IDs.
	legacy, _, _ := strings.Cut(string(schema), "-- current_version")
	if _, e = db.Exec(legacy); e != nil {
		t.Fatal(e)
	}
	var legacyID int64
	if e = db.QueryRow("INSERT INTO portfolio(owner_id,name,status,visibility,current_version) VALUES(5,'legacy',1,1,1) RETURNING id").Scan(&legacyID); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec(`INSERT INTO portfolio_version(portfolio_id,version,items) VALUES($1,1,'[{"strategy_id":11,"weight":100}]')`, legacyID); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 2; i++ {
		if _, e = db.Exec(string(schema)); e != nil {
			t.Fatal(e)
		}
	}
	ctx := context.WithValue(context.Background(), middleware.ContextKey("user_id"), int64(5))
	other := context.WithValue(context.Background(), middleware.ContextKey("user_id"), int64(6))
	snapshot, e := ReadVersion(ctx, db, &pb.VersionKey{PortfolioId: legacyID, Version: 1})
	if e != nil || len(snapshot.Members) != 1 || snapshot.Members[0].VersionId != 0 || snapshot.Members[0].Weight != 100 {
		t.Fatal(snapshot, e)
	}
	x := newPlan()
	v, e := SaveVersion(ctx, db, allowMember, x)
	if e != nil {
		t.Fatal(e)
	}
	retry, e := SaveVersion(ctx, db, allowMember, newPlan())
	if e != nil || retry.VersionId != v.VersionId {
		t.Fatal(retry, e)
	}
	s := portfolioStore{db}
	if _, err := s.addItem(ctx, allowMember, &pb.AddItemRequest{PortfolioId: v.PortfolioId, StrategyId: 99, Weight: 25}); err == nil {
		t.Fatal("old writer allowed")
	}
	if e = s.publish(ctx, allowMember, v.PortfolioId); e == nil {
		t.Fatal("legacy publish")
	}
	if e = s.publishVersion(ctx, allowMember, v.PortfolioId, 1); e != nil {
		t.Fatal(e)
	}
	x.Name = "新名称"
	x.RequestId = "two"
	x.PortfolioId = v.PortfolioId
	x.ExpectedVersion = 1
	if _, e = SaveVersion(other, db, allowMember, x); e == nil {
		t.Fatal("ownership")
	}
	if _, e = SaveVersion(ctx, db, allowMember, x); e != nil {
		t.Fatal(e)
	}
	x.RequestId = "three"
	if _, e = SaveVersion(ctx, db, allowMember, x); status.Code(e) != codes.AlreadyExists {
		t.Fatal(e)
	}
	old, e := ReadVersion(ctx, db, &pb.VersionKey{PortfolioId: v.PortfolioId, Version: 1})
	if e != nil || old.Name != "测试组合" || old.Members[0].VersionId != 11 {
		t.Fatal(old, e)
	}
	if _, e = ReadVersion(other, db, &pb.VersionKey{PortfolioId: v.PortfolioId, Version: 2}); e == nil {
		t.Fatal("draft leak")
	}
	p, e := s.get(ctx, v.PortfolioId)
	if e != nil || p.CurrentVersion != 1 || p.DraftVersion != 2 || p.Name != x.Name {
		t.Fatal(p, e)
	}

	results := make(chan error, 2)
	for _, request := range []string{"parallel1", "parallel2"} {
		y := newPlan()
		y.RequestId = request
		y.PortfolioId = v.PortfolioId
		y.ExpectedVersion = 2
		go func() { _, e := SaveVersion(ctx, db, allowMember, y); results <- e }()
	}
	first, second := <-results, <-results
	if first != nil {
		first, second = second, first
	}
	if first != nil || status.Code(second) != codes.AlreadyExists {
		t.Fatal(first, second)
	}
}
