package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
)

func (p *Plan) Preview(ctx context.Context, tx *sql.Tx) ([]Change, []string, error) {
	if p.Op == "SELECT" {
		return nil, nil, errUnsupported
	}
	// Normalize constants with built-in casts only. This statement does not
	// reference a default expression or execute DML, even for generated IDs.
	var values []map[string]*string
	if p.Op != "DELETE" {
		var err error
		values, err = p.constants(ctx, tx)
		if err != nil {
			return nil, nil, err
		}
	}
	tab := p.Tables[0]
	changes := []Change{}
	versions := []string{}
	if p.Op == "INSERT" {
		for _, vals := range values {
			d := Change{Key: map[string]*string{}, After: map[string]*string{}, Generated: []string{}}
			for _, col := range tab.Columns {
				v, present := vals[col.Name]
				if !present && col.Generated {
					d.Generated = append(d.Generated, col.Name)
					continue
				}
				if slices.Contains(tab.PrimaryKey, col.Name) {
					d.Key[col.Name] = v
				} else {
					d.After[col.Name] = v
				}
			}
			changes = append(changes, d)
		}
		if size, _ := json.Marshal(changes); len(size) > resultLimit {
			return nil, nil, errSize
		}
		return changes, versions, nil
	}
	rows, err := tx.QueryContext(ctx, packedSQL(p.sql, len(tab.Columns), true), p.args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	size := 1
	for rows.Next() {
		if len(changes) == 100 {
			return nil, nil, errLimit
		}
		var raw []byte
		var xmin, ctid string
		if err = rows.Scan(&raw, &xmin, &ctid); err != nil {
			return nil, nil, err
		}
		vals, _, e := decode(raw, len(tab.Columns))
		if e != nil {
			return nil, nil, e
		}
		d := Change{Key: map[string]*string{}, Before: map[string]*string{}, Generated: []string{}}
		if p.Op == "UPDATE" {
			d.After = map[string]*string{}
		}
		for i, col := range tab.Columns {
			if slices.Contains(tab.PrimaryKey, col.Name) {
				d.Key[col.Name] = vals[i]
				continue
			}
			d.Before[col.Name] = vals[i]
			if d.After != nil {
				v, ok := values[0][col.Name]
				if !ok {
					v = vals[i]
				}
				d.After[col.Name] = v
			}
		}
		data, e := json.Marshal(d)
		if e != nil {
			return nil, nil, errInvalid
		}
		size += len(data) + 1
		if size > resultLimit {
			return nil, nil, errSize
		}
		versions = append(versions, xmin+":"+ctid)
		changes = append(changes, d)
	}
	if err = rows.Err(); err != nil {
		return nil, nil, err
	}
	return changes, versions, nil
}

func paramType(col Column) string {
	typ := "pg_catalog." + ident(col.Type)
	if col.Type == "numeric" && col.TypeMod >= 4 {
		m := int(col.TypeMod) - 4
		typ += "(" + strconv.Itoa(m>>16) + "," + strconv.Itoa(m&2047) + ")"
	}
	return typ
}

// When a generated key is omitted there is no complete key to compare.
// Otherwise check both existing keys and duplicates using PostgreSQL equality.
func (p *Plan) constants(ctx context.Context, tx *sql.Tx) ([]map[string]*string, error) {
	tab := p.Tables[0]
	names := []string{"ord"}
	var cols, comparisons, keyCols []string
	for i, col := range p.fields {
		name := "c" + strconv.Itoa(i)
		names = append(names, name)
		cols = append(cols, "q."+name)
		if slices.Contains(tab.PrimaryKey, col.Name) {
			comparisons = append(comparisons, "t."+ident(col.Name)+" = q."+name)
			keyCols = append(keyCols, "q."+name)
		}
	}
	check := "false"
	if p.Op == "INSERT" && len(keyCols) == len(tab.PrimaryKey) {
		check = "EXISTS (SELECT 1 FROM ONLY " + qualified(tab) + " AS t WHERE " + strings.Join(comparisons, " AND ") + ") OR pg_catalog.count(*) OVER (PARTITION BY " + strings.Join(keyCols, ",") + ")>1"
	}
	var args []any
	var lines []string
	for i, row := range p.values {
		parts := []string{strconv.Itoa(i)}
		for j, v := range row {
			args = append(args, v)
			parts = append(parts, "$"+strconv.Itoa(len(args))+"::"+paramType(p.fields[j]))
		}
		lines = append(lines, "("+strings.Join(parts, ",")+")")
	}
	q := "SELECT " + packed(cols) + "," + check + " FROM (VALUES " + strings.Join(lines, ",") + ") AS q(" + strings.Join(names, ",") + ") ORDER BY q.ord"
	rows, err := tx.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []map[string]*string
	for rows.Next() {
		var raw []byte
		var exists bool
		if err = rows.Scan(&raw, &exists); err != nil {
			return nil, err
		}
		if exists {
			return nil, errConstraint
		}
		vals, _, err := decode(raw, len(p.fields))
		if err != nil {
			return nil, err
		}
		item := make(map[string]*string, len(vals))
		for i, v := range vals {
			item[p.fields[i].Name] = v
		}
		out = append(out, item)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if len(out) != len(p.values) {
		return nil, errStale
	}
	return out, nil
}
