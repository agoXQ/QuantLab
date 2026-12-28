// Package engine compiles a restricted subset of PostgreSQL into parameterized
// statements. Callers own authorization, transaction lifetime and table locks.
package engine

import "errors"

type Table struct {
	Schema           string   `json:"schema"`
	Table            string   `json:"table"`
	Columns          []Column `json:"columns"`
	PrimaryKey       []string `json:"primaryKey"`
	Actions          []string `json:"actions"`
	OID              int64    `json:"-"`
	Partial          bool     `json:"-"`
	StructureVersion string   `json:"-"`
}
type Column struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	Insertable bool   `json:"insertable"`
	Updatable  bool   `json:"updatable"`
	Generated  bool   `json:"-"`
	NotNull    bool   `json:"-"`
	HasDefault bool   `json:"-"`
	TypeMod    int32  `json:"-"`
}

// RequiresInsertValue prevents an omitted column from evaluating a default
// outside the preview. An explicit NULL still follows the column's nullability.
func (c Column) RequiresInsertValue() bool {
	return !c.Generated && (c.NotNull || c.HasDefault)
}

type Change struct {
	Key       map[string]*string `json:"key"`
	Before    map[string]*string `json:"before"`
	After     map[string]*string `json:"after"`
	Generated []string           `json:"generated"`
}
type Query struct {
	Columns   []Column    `json:"columns"`
	Rows      [][]*string `json:"rows"`
	Truncated bool        `json:"truncated"`
}
type Plan struct {
	Op      string
	Tables  []Table
	sql     string
	args    []any
	columns []Column
	fields  []Column
	values  [][]*string
}

var (
	errInvalid     = errors.New("INVALID_SQL")
	errUnsupported = errors.New("UNSUPPORTED")
	errDenied      = errors.New("DENIED")
	errUnsafe      = errors.New("UNSAFE_WRITE")
	errLimit       = errors.New("WRITE_LIMIT")
	errSize        = errors.New("TOO_LARGE")
	errStale       = errors.New("PREVIEW_STALE")
	errConstraint  = errors.New("CONSTRAINT")
)
