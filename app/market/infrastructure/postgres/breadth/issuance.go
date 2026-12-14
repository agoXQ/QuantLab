package breadth

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	domain "github.com/agoXQ/QuantLab/app/market/domain/breadth"
)

type masterReader interface {
	reader
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// Only reviewed, day-specific evidence may explain an otherwise unknown
// security. Missing trading data by itself proves nothing.
func issuanceEvidence(ctx context.Context, db masterReader, from, to string) (map[string]map[string]string, error) {
	var installed bool
	if e := db.QueryRowContext(ctx, "select to_regclass('breadth.issuance_evidence') is not null").Scan(&installed); e != nil || !installed {
		return nil, e
	}
	rows, e := db.QueryContext(ctx, `select i.day::text,i.code,i.source_ref,
 (select count(*)=2 from `+sourceSchema+`.batch b where b.source='daoshare' and b.trade_date=i.day and b.dataset in ('daily','suspend_d') and b.status='complete')
 and not exists(select 1 from `+sourceSchema+`.daily_price p where p.source='daoshare' and p.dataset='daily' and p.trade_date=i.day and p.ts_code=i.code)
 and not exists(select 1 from `+sourceSchema+`.stock_suspension s where s.source='daoshare' and s.trade_date=i.day and s.ts_code=i.code)
 from breadth.issuance_evidence i where i.day between $1 and $2 order by i.day,i.code`, from, to)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var out map[string]map[string]string
	for rows.Next() {
		var day, code, source string
		var ok bool
		if e = rows.Scan(&day, &code, &source, &ok); e != nil {
			return nil, e
		}
		if !ok || !domain.EquityCode(code) || strings.TrimSpace(source) == "" {
			return nil, fmt.Errorf("%s %s inconsistent issuance evidence: %w", day, code, domain.ErrEvidence)
		}
		if out == nil {
			out = make(map[string]map[string]string)
		}
		if out[day] == nil {
			out[day] = map[string]string{}
		}
		out[day][code] = source
	}
	return out, rows.Err()
}
func issuanceHash(proof map[string]string) string {
	if len(proof) == 0 {
		return ""
	}
	return digest(proof)
}
