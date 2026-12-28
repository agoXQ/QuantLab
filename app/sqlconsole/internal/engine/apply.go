package engine

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"strings"
)

// Apply takes the server's fresh, verified preview, never client-supplied rows.
// The caller holds the table lock, verifies versions and must roll back the
// whole transaction on any error, including an unexpected RETURNING value.
func (p *Plan) Apply(ctx context.Context, tx *sql.Tx, changes []Change) error {
	if p.Op == "SELECT" || len(changes) == 0 || len(changes) > 100 {
		return errUnsafe
	}
	if p.Op == "INSERT" && len(p.values) != len(changes) {
		return errStale
	}
	tab := p.Tables[0]
	query := p.mutation(tab)
	for i, change := range changes {
		var args []any
		if p.Op == "INSERT" {
			for _, val := range p.values[i] {
				args = append(args, val)
			}
		} else {
			if p.Op == "UPDATE" {
				for _, val := range p.values[0] {
					args = append(args, val)
				}
			}
			for _, key := range tab.PrimaryKey {
				if change.Key[key] == nil {
					return errStale
				}
				args = append(args, change.Key[key])
			}
		}
		var raw []byte
		// A single VALUES tuple or a unique full-key equality can affect at most
		// one row on an admitted table (no write rules, triggers or inheritance).
		err := tx.QueryRowContext(ctx, query, args...).Scan(&raw)
		if errors.Is(err, sql.ErrNoRows) {
			return errStale
		}
		if err != nil {
			return err
		}
		actual, _, err := decode(raw, len(tab.Columns))
		if err != nil {
			return err
		}
		if !matches(tab, change, actual, p.Op) {
			return errStale
		}
	}
	return nil
}

func (p *Plan) mutation(tab Table) string {
	var query string
	var fields, params, sets, keys, returning []string
	for i, col := range p.fields {
		name := ident(col.Name)
		arg := "$" + strconv.Itoa(i+1) + "::" + paramType(col)
		fields = append(fields, name)
		params = append(params, arg)
		sets = append(sets, name+"="+arg)
	}
	for i, key := range tab.PrimaryKey {
		keys = append(keys, ident(key)+"=$"+strconv.Itoa(len(params)+1+i))
	}
	switch p.Op {
	case "INSERT":
		query = "INSERT INTO " + qualified(tab) + " (" + strings.Join(fields, ",") + ") VALUES (" + strings.Join(params, ",") + ")"
	case "UPDATE":
		query = "UPDATE ONLY " + qualified(tab) + " SET " + strings.Join(sets, ",") + " WHERE " + strings.Join(keys, " AND ")
	case "DELETE":
		query = "DELETE FROM ONLY " + qualified(tab) + " WHERE " + strings.Join(keys, " AND ")
	}
	for _, col := range tab.Columns {
		returning = append(returning, ident(col.Name))
	}
	return query + " RETURNING " + packed(returning)
}

func matches(tab Table, d Change, row []*string, op string) bool {
	expected := d.After
	if op == "DELETE" {
		expected = d.Before
	}
	for i, col := range tab.Columns {
		got := row[i]
		if op == "INSERT" && col.Generated && slices.Contains(d.Generated, col.Name) {
			if got == nil {
				return false
			}
			continue
		}
		want, present := expected[col.Name]
		if slices.Contains(tab.PrimaryKey, col.Name) {
			want, present = d.Key[col.Name]
		}
		if !present || (want == nil) != (got == nil) || want != nil && *want != *got {
			return false
		}
	}
	return true
}
