package svc

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"time"

	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"github.com/lib/pq"
)

// Source rows are immutable versions. Never merge competing prefixes or
// apply an unadjusted prefix to adjusted prices. The overlap is not replayed.
func attachPrefix(ctx context.Context, db snapshotReader, data *replaydata.Snapshot, ids map[string]listing, start string) (string, int, bool, error) {
	var available bool
	if err := db.QueryRowContext(ctx, "select to_regclass('market_ingest.equity_prefix') is not null").Scan(&available); err != nil || !available {
		return "", 0, false, err
	}
	var codes, symbols, dates []string
	for code, day := range data.HistoryStart {
		codes = append(codes, code)
		symbols = append(symbols, ids[code].symbol)
		dates = append(dates, day)
	}
	rows, err := db.QueryContext(ctx, `select t.code,b.trade_date::text,b.open_price,b.high_price,b.low_price,b.close_price,b.volume,b.amount,coalesce(p.source,''),coalesce(p.stamp,''),p.body
 from unnest($1::text[],$2::text[],$3::date[])t(code,symbol,listed)
 join lateral (select * from market_bar where stock_code=t.code and data_version=$4 and period='day' order by trade_date limit 1)b on true
 join trading_calendar c on c.trade_date=b.trade_date and c.is_open
 left join market_ingest.equity_prefix p on p.symbol=t.symbol and p.first_day=t.listed and p.join_day=b.trade_date and p.data_version=$4`, pq.Array(codes), pq.Array(symbols), pq.Array(dates), data.Version)
	if err != nil {
		return "", 0, false, err
	}
	defer rows.Close()
	seen := map[string]bool{}
	data.Prefix = map[string]replaydata.VerifiedPrefix{}
	earliest := start
	size := 0
	for rows.Next() {
		var code string
		var x replaydata.CrossBar
		var p replaydata.VerifiedPrefix
		var raw []byte
		if err := rows.Scan(&code, &x.Day, &x.Open, &x.High, &x.Low, &x.Close, &x.Volume, &x.Amount, &p.Source, &p.Stamp, &raw); err != nil {
			return "", 0, false, err
		}
		if seen[code] || x.Volume <= 0 {
			return "", 0, false, nil
		}
		seen[code] = true
		earliest = min(earliest, x.Day)
		if x.Day == ids[code].first {
			continue
		}
		if x.Day > start || json.Unmarshal(raw, &p.Bars) != nil || len(p.Bars) < 2 || p.Bars[0].Day != ids[code].first || p.Bars[len(p.Bars)-1] != x {
			return "", 0, false, nil
		}
		b, e := json.Marshal(p.Bars)
		if e != nil || fmt.Sprintf("%x", sha256.Sum256(b)) != p.Stamp {
			return "", 0, false, nil
		}
		for i, bar := range p.Bars {
			if _, e := time.Parse(time.DateOnly, bar.Day); e != nil || i > 0 && bar.Day <= p.Bars[i-1].Day || bar.Volume <= 0 || bar.Amount <= 0 || bar.Low <= 0 || bar.Low > min(bar.Open, bar.Close) || bar.High < max(bar.Open, bar.Close) {
				return "", 0, false, nil
			}
		}
		p.Bars = p.Bars[:len(p.Bars)-1]
		size = max(size, len(p.Bars))
		data.Prefix[code] = p
	}
	if err := rows.Err(); err != nil {
		return "", 0, false, err
	}
	return earliest, size, len(seen) == len(codes) && size > 0, nil
}
