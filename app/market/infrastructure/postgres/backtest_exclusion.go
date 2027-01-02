package postgres

import (
	"context"
	"database/sql"

	"github.com/lib/pq"
)

// BacktestExclusions only returns positive matches. Unknown codes still face
// the usual history and coverage checks, including supplemental listings.
func BacktestExclusions(ctx context.Context, view *sql.Tx, codes []string) (map[string]bool, error) {
	rows, err := view.QueryContext(ctx, "SELECT stock_code FROM security WHERE stock_code=ANY($1) AND backtest_excluded", pq.Array(codes))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := make(map[string]bool)
	for rows.Next() {
		var code string
		if err = rows.Scan(&code); err != nil {
			return nil, err
		}
		found[code] = true
	}
	return found, rows.Err()
}
