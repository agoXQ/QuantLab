package engine

import (
	"context"
	"database/sql"
	"encoding/json"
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
	if p.Op != "INSERT" {
		return p.applyByKey(ctx, tx, changes)
	}
	// Generated keys may be unknown at preview time. Keep inserts one tuple
	// at a time so each generated value corresponds to a specific preview.
	if len(p.values) != len(changes) {
		return errStale
	}
	tab := p.Tables[0]
	query := p.mutation(tab, 1)
	for i, change := range changes {
		var args []any
		for _, val := range p.values[i] {
			args = append(args, val)
		}
		var raw []byte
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

// PostgreSQL returns no defined row order. Match each full key exactly once,
// using the same lossless text representation as the locked preview.
func (p *Plan) applyByKey(ctx context.Context, tx *sql.Tx, changes []Change) error {
	tab := p.Tables[0]
	if len(tab.PrimaryKey) == 0 {
		return errUnsafe
	}
	positions := make([]int, len(tab.PrimaryKey))
	for i, key := range tab.PrimaryKey {
		positions[i] = slices.IndexFunc(tab.Columns, func(col Column) bool { return col.Name == key })
		if positions[i] < 0 {
			return errStale
		}
	}
	args := make([]any, 0, len(p.fields)+len(changes)*len(tab.PrimaryKey))
	if p.Op == "UPDATE" {
		for _, v := range p.values[0] {
			args = append(args, v)
		}
	}
	pending := make(map[string]Change, len(changes))
	parts := make([]string, len(tab.PrimaryKey))
	for _, change := range changes {
		if len(change.Key) != len(tab.PrimaryKey) {
			return errStale
		}
		for i, name := range tab.PrimaryKey {
			v := change.Key[name]
			if v == nil {
				return errStale
			}
			parts[i] = *v
			args = append(args, *v)
		}
		key := tupleKey(parts)
		if _, duplicate := pending[key]; duplicate {
			return errStale
		}
		pending[key] = change
	}
	rows, err := tx.QueryContext(ctx, p.mutation(tab, len(changes)), args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		if err = rows.Scan(&raw); err != nil {
			return err
		}
		actual, _, err := decode(raw, len(tab.Columns))
		if err != nil {
			return err
		}
		for i, pos := range positions {
			if actual[pos] == nil {
				return errStale
			}
			parts[i] = *actual[pos]
		}
		key := tupleKey(parts)
		change, ok := pending[key]
		if !ok || !matches(tab, change, actual, p.Op) {
			return errStale
		}
		delete(pending, key)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if len(pending) != 0 {
		return errStale
	}
	return ctx.Err()
}

func tupleKey(parts []string) string {
	encoded, _ := json.Marshal(parts) // Strings only, with unambiguous tuple boundaries.
	return string(encoded)
}

func (p *Plan) mutation(tab Table, count int) string {
	var query string
	var fields, params, sets, returning []string
	for i, col := range p.fields {
		name := ident(col.Name)
		arg := "$" + strconv.Itoa(i+1) + "::" + paramType(col)
		fields = append(fields, name)
		params = append(params, arg)
		sets = append(sets, name+"="+arg)
	}
	switch p.Op {
	case "INSERT":
		query = "INSERT INTO " + qualified(tab) + " (" + strings.Join(fields, ",") + ") VALUES (" + strings.Join(params, ",") + ")"
	case "UPDATE":
		query = "UPDATE ONLY " + qualified(tab) + " SET " + strings.Join(sets, ",")
	case "DELETE":
		query = "DELETE FROM ONLY " + qualified(tab)
	}
	if p.Op != "INSERT" {
		// Bind whole tuples rather than independent IN lists for each column.
		keys := make([]string, len(tab.PrimaryKey))
		for i, key := range tab.PrimaryKey {
			keys[i] = ident(key)
		}
		tuples := make([]string, count)
		binds := make([]string, len(keys))
		for i := range tuples {
			for j := range binds {
				binds[j] = "$" + strconv.Itoa(len(params)+i*len(keys)+j+1)
			}
			tuples[i] = "(" + strings.Join(binds, ",") + ")"
		}
		query += " WHERE (" + strings.Join(keys, ",") + ") IN (" + strings.Join(tuples, ",") + ")"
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
