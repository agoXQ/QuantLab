package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"
	"strings"
)

const resultLimit = 2 << 20

// Assemble an ordered array on the server rather than scanning driver-native
// numbers or dates. NULL at the top level is the overflow sentinel. A NULL
// cell is preserved as a JSON null inside the array.
func packed(exprs []string) string {
	text := make([]string, len(exprs))
	sizes := make([]string, len(exprs))
	for i, e := range exprs {
		text[i] = "(" + e + ")::pg_catalog.text"
		sizes[i] = "COALESCE(pg_catalog.octet_length(" + text[i] + "),0)::pg_catalog.int8"
	}
	encoded := "pg_catalog.array_to_json(ARRAY[" + strings.Join(text, ",") + "])::pg_catalog.text"
	limit := strconv.Itoa(resultLimit)
	// Check raw text first (before allocating the array) and then escaped JSON.
	return "CASE WHEN " + strings.Join(sizes, "+") + " <= " + limit + " THEN CASE WHEN pg_catalog.octet_length(" + encoded + ") <= " + limit + " THEN " + encoded + " END END"
}

func packedSQL(query string, count int, version bool) string {
	names := make([]string, count)
	for i := range names {
		names[i] = "q.c" + strconv.Itoa(i)
	}
	suffix := ""
	if version {
		suffix = ",q.v1,q.v2"
	}
	return "SELECT " + packed(names) + suffix + " FROM (" + query + ") AS q"
}
func decode(raw []byte, n int) ([]*string, int, error) {
	if raw == nil || len(raw) > resultLimit {
		return nil, 0, errSize
	}
	var row []*string
	if err := json.Unmarshal(raw, &row); err != nil || len(row) != n {
		return nil, 0, errInvalid
	}
	encoded, err := json.Marshal(row)
	if err != nil {
		return nil, 0, errInvalid
	}
	return row, len(encoded), nil
}
func (p *Plan) Query(ctx context.Context, tx *sql.Tx) (Query, error) {
	if p.Op != "SELECT" {
		return Query{}, errUnsupported
	}
	out := Query{Columns: p.columns, Rows: [][]*string{}}
	empty, err := json.Marshal(out)
	if err != nil {
		return Query{}, errInvalid
	}
	size := len(empty)
	rows, err := tx.QueryContext(ctx, packedSQL(p.sql, len(p.columns), false), p.args...)
	if err != nil {
		return Query{}, err
	}
	defer rows.Close()
	for rows.Next() {
		if len(out.Rows) == 500 {
			out.Truncated = true
			break
		}
		var raw []byte
		if err = rows.Scan(&raw); err != nil {
			return Query{}, err
		}
		row, cost, err := decode(raw, len(p.columns))
		if err != nil {
			return Query{}, err
		}
		if len(out.Rows) > 0 {
			size++
		}
		size += cost
		if size > resultLimit {
			return Query{}, errSize
		}
		out.Rows = append(out.Rows, row)
	}
	if err = rows.Close(); err != nil {
		return Query{}, err
	}
	if err = rows.Err(); err != nil {
		return Query{}, err
	}
	if err = ctx.Err(); err != nil {
		return Query{}, err
	}
	return out, nil
}
