package server

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"os"
	"os/exec"
	"reflect"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"github.com/agoXQ/QuantLab/app/market/pb"
	_ "github.com/lib/pq"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

const rankingDate = "2026-12-28"

func TestFundRankingsBrowserRPC(t *testing.T) {
	if os.Getenv("FUND_RANKINGS_FE") == "" {
		t.Skip("set FUND_RANKINGS_FE for browser integration")
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	rankingFixture(t, l)
	cmd := exec.CommandContext(t.Context(), "go", "test", "-count=1", "-v", "-run", "^TestFundRankingsBrowser$", "./app/gateway/interfaces/handler")
	cmd.Dir = "../../../.."
	cmd.Env = append(os.Environ(), "FUND_RANKINGS_RPC="+l.Addr().String(), "GIN_MODE=release")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
}

func TestFundRankingsValidation(t *testing.T) {
	s := NewDashboardServer(nil)
	for _, tc := range []struct {
		date, category, direction string
		page                      int32
	}{
		{"0000-01-01", "stock", "outflow", 1}, {"", "concept", "inflow", 1}, {"2026-02-29", "concept", "inflow", 1},
		{rankingDate, "unknown", "inflow", 1}, {rankingDate, "stock", "other", 1},
		{rankingDate, "region", "inflow", 0}, {rankingDate, "industry", "outflow", -1},
	} {
		_, err := s.FundRankings(t.Context(), &pb.DashboardFundRankingsRequest{
			Date: tc.date, Category: tc.category, Direction: tc.direction, Page: tc.page,
		})
		if status.Code(err) != codes.InvalidArgument {
			t.Errorf("%+v: got %v, want InvalidArgument", tc, err)
		}
	}
}

// The fixture replaces entire source days. Require a dedicated disposable database.
func rankingFixture(t *testing.T, l net.Listener) *marketingest.Store {
	t.Helper()
	dsn := os.Getenv("MARKET_INGEST_TEST_DSN")
	if dsn == "" {
		t.Skip("set MARKET_INGEST_TEST_DSN to a disposable ql_funds_test database")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ctx := t.Context()
	var dbname string
	if err := db.QueryRowContext(ctx, "SELECT current_database()").Scan(&dbname); err != nil {
		t.Fatal(err)
	}
	if dbname != "ql_funds_test" {
		t.Skip("fund rankings require a dedicated ql_funds_test database")
	}
	store, err := marketingest.Open(ctx, db, "daoshare")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	day, _ := time.Parse(time.DateOnly, rankingDate)
	// Fill the complete trend window so unrelated sessions from older tests
	// cannot change the expected length or range.
	var sessions []time.Time
	for date := day; len(sessions) < 20; date = date.AddDate(0, 0, -1) {
		if date.Weekday() != time.Saturday && date.Weekday() != time.Sunday {
			sessions = append(sessions, date)
		}
	}
	if err := store.SaveCalendar(ctx, sessions[19], day, sessions); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, "moneyflow_mkt_dc", day, []map[string]any{{"net_amount": 123}}); err != nil {
		t.Fatal(err)
	}
	boards := rankingRows("概念", "BK2", 23, 13)
	boards = append(boards, rankingRows("行业", "BK1", 9, 10)...)
	boards = append(boards, rankingRows("地域", "BK3", 11, 12)...)
	if err := store.Save(ctx, "moneyflow_dc", day, rankingRows("", "600", 13, 23)); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, "moneyflow_ind_dc", day, boards); err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer()
	pb.RegisterMarketDashboardServiceServer(server, NewDashboardServer(db))
	go server.Serve(l)
	t.Cleanup(server.Stop)
	return store
}

func rankingRows(category, prefix string, inflow, outflow int) []map[string]any {
	rows := []map[string]any{
		{"content_type": category, "ts_code": prefix + "zero", "net_amount": 0},
		{"content_type": category, "ts_code": prefix + "null", "net_amount": nil},
	}
	for side, n := range []int{inflow, outflow} {
		label, sign := "流入", 1
		if side == 1 {
			label, sign = "流出", -1
		}
		for i := n; i >= 1; i-- {
			amount := 100 - i
			// Equal amounts straddle the first page boundary.
			if i == 11 {
				amount = 90
			}
			rows = append(rows, map[string]any{
				"content_type": category, "ts_code": fmt.Sprintf("%s%d%02d", prefix, side, i),
				"name": fmt.Sprintf("%s%s%d", category, label, i), "net_amount": sign * amount,
			})
		}
	}
	return rows
}

func TestFundRankingsRPC(t *testing.T) {
	l := bufconn.Listen(1 << 20)
	store := rankingFixture(t, l)
	conn, err := grpc.NewClient("passthrough:///rankings", grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return l.DialContext(ctx) }))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	client := pb.NewMarketDashboardServiceClient(conn)
	fetch := func(t *testing.T, date, category, direction string, n int32, total int, expectedStatus string) []any {
		t.Helper()
		req := &pb.DashboardFundRankingsRequest{Date: date, Category: category, Direction: direction, Page: n}
		result, err := client.FundRankings(t.Context(), req)
		if err != nil {
			t.Fatal(req, err)
		}
		page := result.AsMap()
		rows, ok := page["items"].([]any)
		wantLen := min(10, max(0, int64(total)-(int64(n)-1)*10))
		if !ok || int64(len(rows)) != wantLen || page["total"] != float64(total) || page["status"] != expectedStatus ||
			page["date"] != date || page["category"] != category || page["direction"] != direction ||
			page["page"] != float64(n) || page["page_size"] != float64(10) {
			t.Fatalf("%v: want %d rows of %d (%s), got %v", req, wantLen, total, expectedStatus, page)
		}
		if updated, present := page["updated_at"]; !present || (updated == nil) != (expectedStatus == "missing") {
			t.Fatalf("%v: invalid batch timestamp %v", req, updated)
		}
		return rows
	}
	rows := fetch(t, rankingDate, "concept", "inflow", 2, 23, "complete")
	if rows[0].(map[string]any)["name"] != "概念流入11" || rows[9].(map[string]any)["name"] != "概念流入20" {
		t.Fatalf("want 11..20 of 23, got %v", rows)
	}
	summary, err := client.Funds(t.Context(), &pb.DashboardDateRequest{})
	if err != nil {
		t.Fatal(err)
	}
	original := summary.AsMap()
	trend := original["trend"].([]any)
	if original["date"] != rankingDate || original["market"].(map[string]any)["net_amount"] != float64(123) ||
		len(trend) != 20 || trend[19].(map[string]any)["trade_date"] != rankingDate ||
		trend[19].(map[string]any)["net_amount"] != float64(123) {
		t.Fatalf("unexpected dashboard: %v %v %v", original["date"], original["market"], trend)
	}
	groups := map[string]map[string]any{}
	for _, item := range original["groups"].([]any) {
		group := item.(map[string]any)
		groups[group["category"].(string)] = group
	}
	for _, tc := range []struct {
		category, label string
		inflow, outflow int
	}{
		{"industry", "行业", 9, 10}, {"concept", "概念", 23, 13}, {"region", "地域", 11, 12}, {"stock", "", 13, 23},
	} {
		for _, dir := range []struct {
			key, label  string
			total, sign int
		}{
			{"inflow", "流入", tc.inflow, 1}, {"outflow", "流出", tc.outflow, -1},
		} {
			t.Run(tc.category+"/"+dir.key, func(t *testing.T) {
				var all []any
				for n := 1; n <= (dir.total+9)/10; n++ {
					all = append(all, fetch(t, rankingDate, tc.category, dir.key, int32(n), dir.total, "complete")...)
				}
				if !reflect.DeepEqual(groups[tc.label][dir.key], all[:min(12, dir.total)]) {
					t.Fatalf("different order or fields from Funds: %v", all)
				}
				for i, value := range all {
					row := value.(map[string]any)
					name := fmt.Sprintf("%s%s%d", tc.label, dir.label, i+1)
					amount := 99 - i
					if i == 10 {
						amount = 90
					}
					if tc.category == "stock" {
						amount *= 10000
					}
					if row["name"] != name || row["net_amount"] != float64(dir.sign*amount) {
						t.Fatalf("rank %d: want %s, net=%d, got %v", i+1, name, dir.sign*amount, row)
					}
				}
			})
		}
	}
	fetch(t, rankingDate, "concept", "inflow", 1<<31-1, 23, "complete")
	fetch(t, "2026-12-25", "industry", "outflow", 1, 0, "missing")
	day, _ := time.Parse(time.DateOnly, rankingDate)
	for _, tc := range []struct{ inflow, outflow int }{{11, 0}, {0, 11}} {
		if err := store.Save(t.Context(), "moneyflow_ind_dc", day, rankingRows("概念", "BK2", tc.inflow, tc.outflow)); err != nil {
			t.Fatal(err)
		}
		fetch(t, rankingDate, "concept", "inflow", 1, tc.inflow, "complete")
		fetch(t, rankingDate, "concept", "outflow", 1, tc.outflow, "complete")
	}
	if err := store.RecordPending(t.Context(), "moneyflow_ind_dc", day, "failed", "fixture"); err != nil {
		t.Fatal(err)
	}
	fetch(t, rankingDate, "concept", "outflow", 2, 11, "failed")
	fetch(t, rankingDate, "stock", "outflow", 2, 23, "complete")
}
