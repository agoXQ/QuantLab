package dataport

import (
	"context"
	"errors"
	"time"
)

// ScreenTradingDate returns an empty date only for a confirmed closure.
// Missing calendar records must not be interpreted as trading days.
func (p *RepositoryDataPort) ScreenTradingDate(ctx context.Context, day string, latest bool) (string, error) {
	if p.dailyFieldsDB == nil {
		return "", errors.New("market calendar unavailable")
	}
	query := `SELECT trade_date,is_open FROM trading_calendar WHERE trade_date=$1`
	if latest {
		query = `SELECT trade_date,is_open FROM trading_calendar WHERE trade_date <= $1 AND is_open ORDER BY trade_date DESC LIMIT 1`
	}
	var date time.Time
	var open bool
	if err := p.dailyFieldsDB.QueryRowContext(ctx, query, day).Scan(&date, &open); err != nil {
		return "", err
	}
	if !open {
		return "", nil
	}
	return date.Format(time.DateOnly), nil
}
