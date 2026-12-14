package breadth

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math/big"
	"sort"

	domain "github.com/agoXQ/QuantLab/app/market/domain/breadth"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/provider/tushare"
)

// Recheck every page, including the last response, in the candidate transaction.
func staged(ctx context.Context, tx *sql.Tx, plan string, g Gap) ([]Record, error) {
	rows, e := tx.QueryContext(ctx, `select start_row,hash,body from breadth.source_page where plan=$1 and day=$2 and dataset=$3 and code=$4 order by start_row`, plan, g.Day, g.Dataset, g.Code)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var out []Record
	seen := map[string]bool{}
	complete, promised := false, false
	for rows.Next() {
		var offset int
		var h string
		var body []byte
		var d tushare.ResponseData
		if e = rows.Scan(&offset, &h, &body); e != nil {
			return nil, e
		}
		if complete || offset != len(out) || json.Unmarshal(body, &d) != nil || digest(d) != h || promised && len(d.Items) == 0 {
			return nil, ErrConflict
		}
		part, e := normalize(g, d, seen, offset)
		if e != nil {
			return nil, e
		}
		out = append(out, part...)
		promised = d.HasMore
		complete = !promised && len(part) < pageSize
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	if !complete {
		return nil, fmt.Errorf("unfinished %s %s %s", g.Dataset, g.Code, g.Day)
	}
	return out, nil
}

func rosters(ctx context.Context, tx *sql.Tx, p Plan) (domain.Timeline, error) {
	all, e := publishedRosters(ctx, tx, p.To)
	if e != nil {
		return nil, e
	}
	for _, g := range p.Gaps {
		if g.Dataset != "index_weight" {
			continue
		}
		records, e := staged(ctx, tx, p.Digest, g)
		if e != nil {
			return nil, e
		}
		groups := map[string][]string{}
		for _, r := range records {
			groups[r.Day] = append(groups[r.Day], r.Code)
		}
		for day, codes := range groups {
			sort.Strings(codes)
			// Never splice an isolated response into a shared same-day revision.
			for _, s := range all {
				if s.Day == day && s.Pool == g.Code {
					sort.Strings(s.Codes)
					if digest(s.Codes) != digest(codes) {
						return nil, ErrConflict
					}
				}
			}
			all = append(all, domain.Snapshot{Pool: g.Code, Day: day, Revision: 1, Codes: codes})
		}
	}
	return domain.Resolve(all)
}

type bars struct {
	price, factor, benchmark map[string]string
	halt                     map[string]bool
}

func mergeValue(values map[string]string, c, v string) error {
	n, ok := new(big.Rat).SetString(v)
	if !ok || n.Sign() <= 0 {
		return ErrInvalid
	}
	if old, exists := values[c]; exists {
		other, _ := new(big.Rat).SetString(old)
		if n.Cmp(other) != 0 {
			return ErrConflict
		}
	}
	values[c] = v
	return nil
}

func inputsForDay(ctx context.Context, tx *sql.Tx, p Plan, day string, stocks map[string]domain.Listing) (bars, error) {
	b := bars{map[string]string{}, map[string]string{}, map[string]string{}, map[string]bool{}}
	put := func(kind, c, v string) error {
		switch kind {
		case "daily":
			if stocks[c].ID == "" {
				return fmt.Errorf("%s outside stock evidence", c)
			}
			return mergeValue(b.price, c, v)
		case "adj_factor":
			return mergeValue(b.factor, c, v)
		case "suspend_d":
			b.halt[c] = true
		case "index_daily":
			return mergeValue(b.benchmark, c, v)
		}
		return nil
	}
	rows, e := tx.QueryContext(ctx, `with latest as (select id,withdrawn from `+sourceSchema+`.daily_revision
 where source='daoshare' and dataset='adj_factor' and trade_date=$1 order by id desc limit 1)
 select dataset,ts_code,close::text from `+sourceSchema+`.daily_price where source='daoshare' and trade_date=$1 and dataset in ('daily','index_daily') and
 (dataset='daily' or dataset='index_daily' and ts_code in ('000001.SH','000300.SH','000905.SH','000852.SH'))
 union all select 'adj_factor',object_code,payload->>'adj_factor' from latest join `+sourceSchema+`.daily_revision_row on revision_id=id where not withdrawn
 union all select 'suspend_d',ts_code,'' from `+sourceSchema+`.stock_suspension h where source='daoshare' and trade_date=$1 and suspend_type='S' and suspend_timing=''
 and exists(select 1 from `+sourceSchema+`.batch where source=h.source and dataset='suspend_d' and trade_date=$1 and status='complete')`, day)
	if e != nil {
		return b, e
	}
	defer rows.Close()
	for rows.Next() {
		var kind, c, v string
		if e = rows.Scan(&kind, &c, &v); e != nil {
			return b, e
		}
		if e = put(kind, c, v); e != nil {
			return b, e
		}
	}
	if e = rows.Err(); e != nil {
		return b, e
	}
	for _, g := range p.Gaps {
		if g.Day != day || g.Dataset == "index_weight" || g.Dataset == "bak_basic" {
			continue
		}
		if g.Dataset == "dc_member" {
			return b, fmt.Errorf("industry directory incomplete")
		}
		records, e := staged(ctx, tx, p.Digest, g)
		if e != nil {
			return b, e
		}
		for _, r := range records {
			if g.Dataset == "suspend_d" && (r.Kind != "S" || r.Timing != "") {
				continue
			}
			if e = put(g.Dataset, r.Code, r.Value); e != nil {
				return b, e
			}
		}
	}
	return b, nil
}
