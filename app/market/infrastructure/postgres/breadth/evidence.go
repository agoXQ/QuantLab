package breadth

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	domain "github.com/agoXQ/QuantLab/app/market/domain/breadth"
)

type Evidence struct {
	Source, Revision, From, Through string
	Stocks                          []domain.Listing
	Indices                         []domain.IndexHistory
}

// Evidence contains reviewed source references, never inferred membership.
// The expected digest must come from the independently reviewed manifest.
func SaveEvidence(ctx context.Context, db *sql.DB, p Plan, x Evidence, expected string) (string, error) {
	if e := isolated(ctx, db); e != nil {
		return "", e
	}
	fresh, e := AuditWindow(ctx, db, p.To, p.Points, p.Limit, p.Extra)
	if e != nil {
		return "", e
	}
	if fresh.Digest != p.Digest || digest(x) != expected {
		return "", ErrConflict
	}
	if x.Source == "" || x.Revision == "" || x.From != fresh.From || x.Through != fresh.To {
		return "", domain.ErrEvidence
	}
	used := make([]bool, len(x.Indices))
	for _, day := range fresh.Days {
		stocks, e := domain.Stocks(day.Date, x.Stocks)
		if e != nil {
			return "", fmt.Errorf("%s: %w", day.Date, e)
		}
		if len(x.Indices) == 0 || day.Date < fresh.DisplayFrom {
			continue
		}
		pools := map[string]bool{}
		for i, h := range x.Indices {
			through := h.Through
			if through == "" {
				through = h.From
			}
			if day.Date < h.From || day.Date > through {
				continue
			}
			members, e := domain.Members(day.Date, h)
			if e != nil || pools[h.Code] {
				return "", domain.ErrEvidence
			}
			for _, c := range members {
				if stocks[c].ID == "" {
					return "", fmt.Errorf("%s %s %s: %w", day.Date, h.Code, c, domain.ErrEvidence)
				}
			}
			pools[h.Code] = true
			used[i] = true
		}
		if len(pools) != 3 {
			return "", fmt.Errorf("%s: %w", day.Date, domain.ErrEvidence)
		}
	}
	for _, ok := range used {
		if !ok {
			return "", domain.ErrEvidence
		}
	}
	_, e = db.ExecContext(ctx, `create schema if not exists breadth;
 create table if not exists breadth.evidence(
 hash text primary key,source text not null,revision text not null,first_day date not null,last_day date not null,
 observed_at timestamptz not null default clock_timestamp(),body jsonb not null, unique(source,revision,first_day,last_day))`)
	if e != nil {
		return "", e
	}
	data, e := json.Marshal(x)
	if e != nil {
		return "", e
	}
	_, e = db.ExecContext(ctx, `insert into breadth.evidence(hash,source,revision,first_day,last_day,body) values($1,$2,$3,$4,$5,$6) on conflict(hash) do nothing`, expected, x.Source, x.Revision, x.From, x.Through, string(data))
	if e != nil {
		return "", e
	}
	return expected, nil
}
