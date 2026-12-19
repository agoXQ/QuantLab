package dataport

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/lib/pq"
)

func TestScreenTradingDateDB(t *testing.T) {
	dsn := os.Getenv("FORMULA_PUBLICATION_TEST_DSN")
	if dsn == "" {
		t.Skip("requires temporary postgres")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`CREATE TEMP TABLE trading_calendar(trade_date date primary key,is_open boolean);
 INSERT INTO trading_calendar VALUES ('2025-01-03',true),('2025-01-04',false),('2025-01-05',false),('2025-01-06',false),('2025-01-07',true)`)
	if err != nil {
		t.Fatal(err)
	}
	port := &RepositoryDataPort{dailyFieldsDB: db}
	for _, tc := range []struct {
		day     string
		latest  bool
		want    string
		missing bool
	}{
		{"2025-01-06", true, "2025-01-03", false},
		{"2025-01-07", true, "2025-01-07", false},
		{"2025-01-04", false, "", false},
		{"2025-01-03", false, "2025-01-03", false},
		{"2025-01-02", false, "", true},
		{"2025-01-02", true, "", true},
	} {
		got, err := port.ScreenTradingDate(context.Background(), tc.day, tc.latest)
		if got != tc.want || (err != nil) != tc.missing {
			t.Errorf("%+v: %s %v", tc, got, err)
		}
	}
}
