package breadth

import (
	"context"
	"database/sql"
	"encoding/json"
)

type Reconciliation struct {
	Day                                         string
	Same, Carried, Missing, Benchmarks, Sectors int
	Basis                                       map[string]*string
}

func Reconcile(ctx context.Context, db *sql.DB, v string) ([]Reconciliation, error) {
	if e := isolated(ctx, db); e != nil {
		return nil, e
	}
	rows, e := db.QueryContext(ctx, `select day::text,count(*) filter(where source_day=day),count(*) filter(where source_day<day),count(*) filter(where source_day is null),
 (select count(*) from breadth.benchmark b where b.version=$1 and b.day=i.day),
 (select count(distinct pool) from breadth.member m where m.version=$1 and m.day=i.day and kind='industry'),
 json_object_agg(pool,source_day) from breadth.index_basis i where version=$1 group by day order by day desc limit 60`, v)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var result []Reconciliation
	for rows.Next() {
		var r Reconciliation
		var data []byte
		if e = rows.Scan(&r.Day, &r.Same, &r.Carried, &r.Missing, &r.Benchmarks, &r.Sectors, &data); e != nil {
			return nil, e
		}
		if e = json.Unmarshal(data, &r.Basis); e != nil {
			return nil, e
		}
		result = append(result, r)
	}
	return result, rows.Err()
}
