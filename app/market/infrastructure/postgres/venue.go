package postgres

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"github.com/lib/pq"
)

// Old frozen inputs must not acquire new exchange or listing evidence.
type venueVersionKey struct{}

// v1 added three-venue lookup. v2 recognizes the BSE first-day pair.
const firstDayVersion = 2

// v3 binds confirmed delistings and independently corroborated halts.
const sessionVersion = 3

// v4 rechecks unresolved halt chains against the last real trade.
const chainVersion = 4

// WithFrozenVenues preserves the market mapping of a signed input.
func WithFrozenVenues(ctx context.Context, s *replaydata.Sessions) context.Context {
	version := 0
	if s != nil {
		version = s.VenueVersion
	}
	return context.WithValue(ctx, venueVersionKey{}, version)
}
func venueVersion(ctx context.Context) int {
	if version, ok := ctx.Value(venueVersionKey{}).(int); ok {
		return version
	}
	return chainVersion
}
func currentVenues(ctx context.Context) bool { return venueVersion(ctx) != 0 }

// Only fixed SQL fragments are returned, never input from a request.
func venueSuffix(ctx context.Context, column string) string {
	suffix := "case " + column + " when 'SSE' then '.SH' when 'SZSE' then '.SZ'"
	if currentVenues(ctx) {
		suffix += " when 'BSE' then '.BJ'"
	}
	return suffix + " end"
}

var errVenueConflict = errors.New("conflicting listing identity")

// This catalogue is retrospective session evidence, not as-of strategy data.
// Read the latest publication first so withdrawals cannot revive stale data.
func addVenueListings(ctx context.Context, tx *sql.Tx, q *pb.CoverageRequest, out *CoverageDetails) error {
	s := out.SessionsProof
	var ready bool
	if err := tx.QueryRowContext(ctx, "select to_regclass('market_ingest.daily_revision') is not null and to_regclass('market_ingest.daily_revision_row') is not null").Scan(&ready); err != nil || !ready {
		return err
	}
	rows, err := tx.QueryContext(ctx, `
 WITH publication AS (
 SELECT id, withdrawn,coalesce(to_jsonb(r)->>'revision_scope','full') scope
 FROM market_ingest.daily_revision r WHERE source='daoshare' and dataset='stock_basic' and visible_at<=now()
 ORDER BY trade_date DESC,visible_at DESC,id DESC LIMIT 1)
 SELECT a.stock_code,p.id,coalesce(to_char(a.listing_date,'YYYY-MM-DD'),''),coalesce(to_char(a.delisting_date,'YYYY-MM-DD'),''),
 coalesce(x.payload->>'list_date',''),coalesce(x.payload->>'ts_code',x.object_code),
 coalesce(x.payload->>'exchange','BSE'),coalesce(x.payload->>'delist_date',''),
 a.exchange,x.object_code,x.payload->>'ts_code' IS NOT NULL,
 CASE WHEN a.exchange<>'BSE' THEN
 (SELECT count(*) FROM market_ingest.daily_revision_row y WHERE y.revision_id=p.id AND y.object_code=x.object_code)<>1
 OR EXISTS(SELECT FROM market_bar b WHERE b.stock_code=a.stock_code AND b.period='day'
 AND b.trade_date BETWEEN nullif(x.payload->>'delist_date','')::date AND $3)
 ELSE false END
 FROM publication p JOIN market_ingest.daily_revision_row x ON x.revision_id=p.id
 JOIN security a ON x.object_code=a.stock_code||`+venueSuffix(ctx, "a.exchange")+`
 WHERE NOT p.withdrawn AND p.scope='full' AND to_jsonb(a)->>'asset_type'='STOCK' AND a.stock_code=any($1)
 AND (a.exchange='BSE' OR ($2 AND x.payload->>'list_status'='D'))`, pq.Array(q.Codes), s.VenueVersion >= sessionVersion && timeline(ctx) == nil, q.End)
	if err != nil {
		return err
	}
	defer rows.Close()
	seen := map[string]bool{}
	for rows.Next() {
		var code, first, last, listed, symbol, exchange, retired, venue, object string
		var hasSymbol, conflict bool
		var rev int64
		if err := rows.Scan(&code, &rev, &first, &last, &listed, &symbol, &exchange, &retired, &venue, &object, &hasSymbol, &conflict); err != nil {
			return err
		}
		if conflict || seen[code] || symbol != object || exchange != venue {
			return errVenueConflict
		}
		seen[code] = true
		if venue != "BSE" && (!hasSymbol || listed == "" || retired == "" || rev <= 0) {
			continue
		}
		if listed == "" {
			continue
		}
		if !validVenueDate(listed) || first != "" && first != listed || last != "" && last <= listed {
			return errVenueConflict
		}
		if retired != "" && (!validVenueDate(retired) || retired <= listed || (venue == "BSE" || last != "") && last != retired) {
			return errVenueConflict
		}
		if s.Listing[code] != "" && s.Listing[code] != listed {
			return errVenueConflict
		}
		if venue != "BSE" {
			// The delisting date itself is outside the trading interval.
			if retired <= q.End {
				if s.Delisting == nil {
					s.Delisting = map[string]string{}
				}
				s.Delisting[code] = retired
				s.ListingRevision = rev
			}
			continue
		}
		// Only an independently matched BSE catalogue row can establish a
		// first day. Bind its revision even if security already has the date.
		firstDay := s.VenueVersion >= firstDayVersion && listed >= q.Start && listed <= q.End && rev > 0
		if firstDay {
			if out.bseFirstDays == nil {
				out.bseFirstDays = make(map[string]string)
			}
			out.bseFirstDays[code] = listed
		}
		if firstDay || first == "" && listed > out.WarmupStart {
			if s.Listing == nil {
				s.Listing = map[string]string{}
			}
			s.Listing[code] = listed
			s.ListingRevision = rev
		}
	}
	return rows.Err()
}

func validVenueDate(d string) bool {
	_, err := time.Parse(time.DateOnly, d)
	return err == nil
}
