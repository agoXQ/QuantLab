package marketdata

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	dom "github.com/agoXQ/QuantLab/app/training/domain/training"
	"io"
	"strings"
	"testing"
	"time"
)

// Reject universe-wide window scans, while answering the stock-bounded SQL
// needed to produce a real opportunity. No database dependency is required.
type samplingDriver struct{}
type samplingConn struct{}
type samplingRows struct {
	columns []string
	values  []driver.Value
	done    bool
}

func (samplingDriver) Open(string) (driver.Conn, error) { return samplingConn{}, nil }
func (samplingConn) Prepare(string) (driver.Stmt, error) {
	return nil, fmt.Errorf("unexpected prepare")
}
func (samplingConn) Close() error              { return nil }
func (samplingConn) Begin() (driver.Tx, error) { return nil, fmt.Errorf("unexpected transaction") }
func (samplingConn) QueryContext(_ context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	if strings.Contains(q, "FROM security") {
		return &samplingRows{columns: []string{"stock_code", "stock_name", "exchange"}, values: []driver.Value{"600000", "浦发银行", "SSE"}}, nil
	}
	if strings.Contains(q, "FROM market_bar") && strings.Contains(q, "stock_code = $1") && len(args) > 0 && args[0].Value == "600000" {
		return &samplingRows{columns: []string{"trade_date"}, values: []driver.Value{time.Date(2020, 1, 2, 0, 0, 0, 0, time.UTC)}}, nil
	}
	return nil, fmt.Errorf("unexpected global scan or query: %s", q)
}
func (r *samplingRows) Columns() []string { return r.columns }
func (r *samplingRows) Close() error      { return nil }
func (r *samplingRows) Next(dest []driver.Value) error {
	if r.done {
		return io.EOF
	}
	copy(dest, r.values)
	r.done = true
	return nil
}

type unusedScreener struct{ t *testing.T }

func (s unusedScreener) Screen(context.Context, ScreenRequest) ([]ScreenItem, error) {
	s.t.Fatal("empty formula must not call screener")
	return nil, nil
}
func init() { sql.Register("training-stock-sampling-test", samplingDriver{}) }
func TestBlindRandomWithConfiguredScreenerAvoidsGlobalScan(t *testing.T) {
	db, err := sql.Open("training-stock-sampling-test", "")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	p := NewProvider(db, nil, unusedScreener{t}, nil, time.Now)
	batch, items, err := p.Generate(context.Background(), dom.CreateTrainingInput{UserID: 1, Mode: dom.ModeBlindRandom, Market: "CN_A", BarCount: 30})
	if err != nil {
		t.Fatal(err)
	}
	if batch == nil || len(items) != 1 || items[0].Symbol != "600000" {
		t.Fatal(batch, items)
	}
}
