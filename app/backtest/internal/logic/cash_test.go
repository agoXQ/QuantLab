package logic

import (
	"context"
	"testing"
	"time"

	appBacktest "github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	"github.com/agoXQ/QuantLab/app/backtest/domain/order"
	"github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	infraMemory "github.com/agoXQ/QuantLab/app/backtest/infrastructure/repository/memory"
	"github.com/agoXQ/QuantLab/app/backtest/internal/svc"
	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func TestOrderAuditPages(t *testing.T) {
	repo := infraMemory.NewOrderRepository()
	service := appBacktest.NewService(appBacktest.Dependencies{
		Orders: repo, Jobs: infraMemory.NewJobRepository(),
		Clock: func() time.Time { return time.Unix(1700000000, 0).UTC() },
	})

	created, err := service.Create(context.Background(), appBacktest.CreateBacktestRequest{
		UserID:         7,
		Formula:        "ROE > 0",
		Universe:       []string{"000001"},
		InitialCapital: 100_000,
		Range: valueobject.DateRange{
			Start: time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC),
			End:   time.Date(2024, 1, 5, 0, 0, 0, 0, time.UTC),
		},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	id := created.Job.ID
	owner := metadata.NewIncomingContext(t.Context(), metadata.Pairs("x-user-id", "7"))
	sc := &svc.ServiceContext{BacktestSvc: service}
	get := NewGetOrdersLogic(owner, sc)
	req := &pb.GetOrdersRequest{JobId: id, Limit: 1}
	page, e := get.GetOrders(req)
	if e != nil || len(page.Orders) != 0 {
		t.Fatal("empty page", e)
	}
	a := &order.Order{JobID: id, Quantity: 1000, FilledQty: 900, Reason: "reduced_cash", Settlement: &order.Settlement{Version: "cash_v1", AvailableAfter: "995", CashAfter: "995", Commission: "5", SlotsAfter: 1}}
	b := &order.Order{JobID: id, Quantity: 100}
	if e = repo.BulkInsert(owner, []*order.Order{a, b}); e != nil {
		t.Fatal(e)
	}
	foreign := metadata.NewIncomingContext(t.Context(), metadata.Pairs("x-user-id", "8"))
	if data, err := NewGetOrdersLogic(foreign, sc).GetOrders(req); status.Code(err) != codes.PermissionDenied || data != nil {
		t.Fatal("leaked private settlement")
	}
	page, e = get.GetOrders(req)
	if e != nil || len(page.Orders) != 1 || !page.Cursor.GetHasMore() {
		t.Fatal("missing pagination", e, page)
	}
	x := page.Orders[0]
	if x.Quantity != 1000 || x.FilledQty != 900 || x.Settlement.GetCashAfter() != "995" || x.Settlement.GetAvailableAfter() != "995" || x.Settlement.GetCommission() != "5" || x.Settlement.GetSlotsAfter() != 1 {
		t.Fatal(x)
	}
	req.Cursor = page.Cursor
	last, e := get.GetOrders(req)
	if e != nil || len(last.Orders) != 1 || last.Orders[0].Id != b.ID || last.Orders[0].Settlement != nil || last.Cursor.GetHasMore() {
		t.Fatal("legacy order", e, last)
	}
	req.Cursor.NextCursor = "-1"
	if _, e = get.GetOrders(req); status.Code(e) != codes.InvalidArgument {
		t.Fatal("invalid cursor")
	}
}
