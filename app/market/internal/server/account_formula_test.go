package server

import (
	"context"
	"database/sql"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/accountstore"
	"github.com/agoXQ/QuantLab/app/market/pb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

func TestPostgres_AccountFormulaManagement(t *testing.T) {
	dsn := os.Getenv("ACCOUNT_FORMULA_TEST_DSN")
	if dsn == "" {
		t.Skip("set ACCOUNT_FORMULA_TEST_DSN to a disposable database")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	if err := accountstore.EnsureSchema(ctx, db); err != nil {
		t.Fatal(err)
	}
	svc := NewAccountFormulaServer(db)
	empty := &emptypb.Empty{}
	if _, err := svc.Get(ctx, empty); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("GET without caller metadata: %v", err)
	}
	owner := time.Now().UnixNano()
	own := metadata.NewIncomingContext(ctx, metadata.Pairs("x-user-id", strconv.FormatInt(owner, 10)))
	other := metadata.NewIncomingContext(ctx, metadata.Pairs("x-user-id", strconv.FormatInt(owner+1, 10)))
	defer func() {
		for _, statement := range []string{
			"DELETE FROM market_account_formula_snapshot WHERE owner_id IN ($1,$2)",
			"DELETE FROM market_account_formula_access WHERE owner_id IN ($1,$2)",
		} {
			if _, err := db.Exec(statement, owner, owner+1); err != nil {
				t.Error(err)
			}
		}
	}()
	stock := "600001.SH"
	snapshot, err := svc.Replace(own, &pb.AccountFormulaData{
		Blocks:  []*pb.AccountFormulaGroup{{Name: "自定义", StockCodes: []string{stock}}},
		Markers: map[string]string{stock: "标识"},
	})
	if err != nil || snapshot.GetAccountSnapshotId() == "0" || snapshot.GetAccountSnapshotId() == "" {
		t.Fatalf("replace: %+v, %v", snapshot, err)
	}
	if _, err := svc.Replace(own, &pb.AccountFormulaData{Markers: map[string]string{"600001": "无市场"}}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("accepted a market-ambiguous marker: %v", err)
	}
	if got, err := svc.Get(own, empty); err != nil || got.GetAccountSnapshotId() != snapshot.GetAccountSnapshotId() ||
		got.GetData().GetMarkers()[stock] != "标识" || len(got.GetData().GetBlocks()) != 1 {
		t.Fatalf("read owning account: %+v, %v", got, err)
	}
	if got, err := svc.Get(other, empty); err != nil || got.GetAccountSnapshotId() != "0" || got.GetData() != nil {
		t.Fatalf("read another account: %+v, %v", got, err)
	}
	if _, err := svc.Revoke(own, empty); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Get(own, empty); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("read after revocation: %v", err)
	}
}
