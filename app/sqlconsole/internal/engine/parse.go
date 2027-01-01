package engine

import (
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/lib/pq"
	pg "github.com/pganalyze/pg_query_go/v5"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// The parser never forwards input SQL. Only resolved identifiers, fixed
// operators, internal aliases and bind positions reach the generated statement.
type compiler struct {
	*Plan
	lookup  TableLookup
	names   []string
	refs    []Table
	outputs map[string][]string
	bounds  map[string]int
}

// Stop recursion on the first rejected subtree. Never expose parser diagnostics.
type rejected struct{ error }

func require(ok bool, err error) {
	if !ok {
		panic(rejected{err})
	}
}
func allow(ok bool) { require(ok, errUnsupported) }

// TableLookup supplies candidates for a single parsed relation. An unqualified
// name can match multiple schemas. The compiler must still reject ambiguity.
type TableLookup func(schema, name string) ([]Table, error)

func Parse(input string, catalog []Table) (*Plan, error) {
	return ParseWithLookup(input, func(string, string) ([]Table, error) { return catalog, nil })
}

func ParseWithLookup(input string, lookup TableLookup) (plan *Plan, err error) {
	defer func() {
		if r := recover(); r != nil {
			if bad, ok := r.(rejected); ok {
				plan = nil
				err = bad.error
				return
			}
			panic(r)
		}
	}()
	require(len(input) <= 16<<10, errSize)
	require(utf8.ValidString(input) && !strings.ContainsRune(input, 0), errInvalid)
	scan, e := pg.Scan(input)
	require(e == nil, errInvalid)
	depth := 0
	for _, tok := range scan.Tokens {
		switch tok.Token {
		case pg.Token_ASCII_40:
			depth++
			require(depth <= 32, errSize)
		case pg.Token_ASCII_41:
			depth--
		case pg.Token_UIDENT:
			allow(false)
		case pg.Token_IDENT:
			raw := input[tok.Start:tok.End]
			if strings.HasPrefix(raw, "\"") {
				raw = strings.ReplaceAll(raw[1:len(raw)-1], "\"\"", "\"")
			}
			allow(len(raw) <= 63)
		}
	}
	tree, e := pg.Parse(input)
	require(e == nil && len(tree.Stmts) > 0, errInvalid)
	allow(len(tree.Stmts) == 1)
	budget := 2000
	checkTree(tree.ProtoReflect(), 0, &budget)
	p := &Plan{}
	c := compiler{Plan: p, lookup: lookup, outputs: map[string][]string{}, bounds: map[string]int{}}
	root := tree.Stmts[0].Stmt
	switch {
	case root.GetSelectStmt() != nil:
		p.Op = "SELECT"
		c.read(root.GetSelectStmt())
	case root.GetInsertStmt() != nil:
		p.Op = "INSERT"
		x := root.GetInsertStmt()
		allow(x.OnConflictClause == nil && x.WithClause == nil && len(x.ReturningList) == 0 && x.Override == pg.OverridingKind_OVERRIDING_NOT_SET)
		c.target(x.Relation, x.Cols, x.SelectStmt.GetSelectStmt(), nil)
	case root.GetUpdateStmt() != nil:
		p.Op = "UPDATE"
		x := root.GetUpdateStmt()
		allow(x.WithClause == nil && len(x.FromClause)+len(x.ReturningList) == 0)
		c.target(x.Relation, x.TargetList, nil, x.WhereClause)
	case root.GetDeleteStmt() != nil:
		p.Op = "DELETE"
		x := root.GetDeleteStmt()
		allow(x.WithClause == nil && len(x.UsingClause)+len(x.ReturningList) == 0)
		c.target(x.Relation, nil, nil, x.WhereClause)
	default:
		allow(false)
	}
	return p, nil
}

// The protobuf Node is a oneof wrapper, not a SQL grammar level.
func checkTree(m protoreflect.Message, depth int, left *int) {
	if m.Descriptor().Name() != "Node" {
		*left--
		depth++
		require(*left >= 0 && depth <= 32, errSize)
	}
	allow(len(m.GetUnknown()) == 0)
	m.Range(func(f protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		if f.Kind() == protoreflect.MessageKind {
			if f.IsList() {
				l := v.List()
				for i := 0; i < l.Len(); i++ {
					checkTree(l.Get(i).Message(), depth, left)
				}
			} else {
				checkTree(v.Message(), depth, left)
			}
		}
		return true
	})
}

// Bindings is for the short-lived request digest, never for logging.
func (p *Plan) Bindings() []any { return []any{p.args, p.fields, p.values} }

func ident(s string) string    { return pq.QuoteIdentifier(s) }
func qualified(t Table) string { return ident(t.Schema) + "." + ident(t.Table) }
func alias(i int) string       { return "r" + strconv.Itoa(i) }
func (c *compiler) relation(r *pg.RangeVar) string {
	allow(r != nil && r.Catalogname == "" && r.Inh && r.Relpersistence == "p")
	var t Table
	candidates, err := c.lookup(r.Schemaname, r.Relname)
	require(err == nil, err)
	for _, candidate := range candidates {
		if candidate.Table == r.Relname && (r.Schemaname == "" || r.Schemaname == candidate.Schema) {
			require(t.Table == "", errDenied)
			t = candidate
		}
	}
	require(t.Table != "" && len(t.Columns) > 0 && slices.Contains(t.Actions, c.Op), errDenied)
	if c.Op != "SELECT" {
		require(!t.Partial && len(t.PrimaryKey) > 0, errDenied)
	}
	name := t.Table
	if r.Alias != nil {
		allow(len(r.Alias.Colnames) == 0)
		name = r.Alias.Aliasname
	}
	allow(!slices.Contains(c.names, name))
	i := len(c.names)
	c.names = append(c.names, name)
	c.refs = append(c.refs, t)
	if !slices.ContainsFunc(c.Tables, func(x Table) bool { return x.Schema == t.Schema && x.Table == t.Table }) {
		c.Tables = append(c.Tables, t)
	}
	return "ONLY " + qualified(t) + " AS " + alias(i)
}

type field struct {
	Column
	index int
}

func (f field) expr() string { return alias(f.index) + "." + ident(f.Name) }
func (c *compiler) resolve(name, source string) field {
	var out field
	for i, t := range c.refs {
		if source != "" && c.names[i] != source {
			continue
		}
		for _, col := range t.Columns {
			if col.Name == name {
				require(out.Name == "", errDenied)
				out = field{col, i}
			}
		}
	}
	require(out.Name != "", errDenied)
	return out
}
func refParts(n *pg.Node) (string, string, bool) {
	parts := n.GetColumnRef().GetFields()
	allow(len(parts) == 1 || len(parts) == 2)
	src := ""
	if len(parts) == 2 {
		src = parts[0].GetString_().GetSval()
		allow(src != "")
	}
	last := parts[len(parts)-1]
	if last.GetAStar() != nil {
		return src, "", true
	}
	name := last.GetString_().GetSval()
	allow(name != "")
	return src, name, false
}
func (c *compiler) column(n *pg.Node) field {
	src, name, star := refParts(n)
	allow(!star)
	return c.resolve(name, src)
}

func (c *compiler) from(n *pg.Node) string {
	if r := n.GetRangeVar(); r != nil {
		return c.relation(r)
	}
	j := n.GetJoinExpr()
	allow(j != nil && !j.IsNatural && len(j.UsingClause) == 0 && j.JoinUsingAlias == nil && j.Alias == nil && j.Rtindex == 0)
	op := " INNER JOIN "
	if j.Jointype == pg.JoinType_JOIN_LEFT {
		op = " LEFT JOIN "
	} else {
		allow(j.Jointype == pg.JoinType_JOIN_INNER)
	}
	left := c.from(j.Larg)
	right := c.relation(j.Rarg.GetRangeVar())
	return left + op + right + " ON " + c.join(j.Quals, len(c.refs)-1)
}

func (c *compiler) join(n *pg.Node, right int) string {
	if b := n.GetBoolExpr(); b != nil {
		allow(b.Boolop == pg.BoolExprType_AND_EXPR && b.Xpr == nil && len(b.Args) >= 2)
		var out []string
		for _, a := range b.Args {
			out = append(out, c.join(a, right))
		}
		return strings.Join(out, " AND ")
	}
	x := n.GetAExpr()
	allow(x != nil && x.Kind == pg.A_Expr_Kind_AEXPR_OP && len(x.Name) == 1 && x.Name[0].GetString_().GetSval() == "=")
	a, b := c.column(x.Lexpr), c.column(x.Rexpr)
	allow((a.index == right) != (b.index == right))
	return a.expr() + " = " + b.expr()
}

func validateSelect(s *pg.SelectStmt) {
	allow(s != nil && len(s.DistinctClause) == 0 && s.IntoClause == nil && s.WithClause == nil && !s.GroupDistinct && s.HavingClause == nil && len(s.WindowClause) == 0 && s.LimitOffset == nil && len(s.LockingClause) == 0 && !s.All && s.Op == pg.SetOperation_SETOP_NONE && s.Larg == nil && s.Rarg == nil)
	allow(s.LimitOption == pg.LimitOption_LIMIT_OPTION_DEFAULT || s.LimitOption == pg.LimitOption_LIMIT_OPTION_COUNT)
}

func (c *compiler) read(s *pg.SelectStmt) {
	validateSelect(s)
	allow(len(s.FromClause) == 1 && len(s.TargetList) > 0 && len(s.ValuesLists) == 0)
	from := c.from(s.FromClause[0])
	var projections []string
	add := func(expr, name, typ string) {
		require(len(projections) < 1600, errSize)
		projections = append(projections, expr+" AS c"+strconv.Itoa(len(projections)))
		c.columns = append(c.columns, Column{Name: name, Type: typ})
		c.outputs[name] = append(c.outputs[name], expr)
	}
	for _, n := range s.TargetList {
		x := n.GetResTarget()
		allow(x != nil && len(x.Indirection) == 0)
		if x.Val.GetColumnRef() != nil {
			src, _, star := refParts(x.Val)
			if star {
				allow(x.Name == "")
				num := len(projections)
				for i, t := range c.refs {
					if src != "" && src != c.names[i] {
						continue
					}
					require(!t.Partial, errDenied)
					for _, col := range t.Columns {
						add(field{col, i}.expr(), col.Name, col.Type)
					}
				}
				require(len(projections) > num, errDenied)
				continue
			}
		}
		expr, name, typ := c.expression(x.Val)
		if x.Name != "" {
			name = x.Name
		}
		add(expr, name, typ)
	}
	q := "SELECT " + strings.Join(projections, ",") + " FROM " + from
	if s.WhereClause != nil {
		q += " WHERE " + c.predicate(s.WhereClause)
	}
	if len(s.GroupClause) > 0 {
		var list []string
		for _, n := range s.GroupClause {
			list = append(list, c.column(n).expr())
		}
		q += " GROUP BY " + strings.Join(list, ",")
	}
	if len(s.SortClause) > 0 {
		var list []string
		for _, n := range s.SortClause {
			list = append(list, c.order(n.GetSortBy()))
		}
		q += " ORDER BY " + strings.Join(list, ",")
	}
	lim := 501
	if s.LimitCount != nil {
		x := s.LimitCount.GetAConst().GetIval()
		allow(x != nil && x.Ival >= 0)
		lim = min(lim, int(x.Ival))
	}
	c.args = append(c.args, lim)
	c.sql = q + " LIMIT $" + strconv.Itoa(len(c.args))
}
func (c *compiler) order(x *pg.SortBy) string {
	allow(x != nil && len(x.UseOp) == 0 && x.SortbyNulls == pg.SortByNulls_SORTBY_NULLS_DEFAULT)
	dir := " ASC"
	if x.SortbyDir == pg.SortByDir_SORTBY_DESC {
		dir = " DESC"
	} else {
		allow(x.SortbyDir == pg.SortByDir_SORTBY_ASC || x.SortbyDir == pg.SortByDir_SORTBY_DEFAULT)
	}
	if x.Node.GetColumnRef() != nil {
		src, name, star := refParts(x.Node)
		if src == "" && !star && len(c.outputs[name]) > 0 {
			allow(len(c.outputs[name]) == 1)
			return c.outputs[name][0] + dir
		}
	}
	expr, _, _ := c.expression(x.Node)
	return expr + dir
}
func (c *compiler) expression(n *pg.Node) (string, string, string) {
	if n.GetColumnRef() != nil {
		f := c.column(n)
		return f.expr(), f.Name, f.Type
	}
	x := n.GetFuncCall()
	allow(x != nil && len(x.Funcname) == 1 && len(x.AggOrder) == 0 && x.AggFilter == nil && x.Over == nil && !x.AggWithinGroup && !x.AggDistinct && !x.FuncVariadic && x.Funcformat == pg.CoercionForm_COERCE_EXPLICIT_CALL)
	name := x.Funcname[0].GetString_().GetSval()
	if x.AggStar {
		allow(name == "count" && len(x.Args) == 0)
		return "pg_catalog.count(*)", name, "int8"
	}
	allow(len(x.Args) == 1)
	f := c.column(x.Args[0])
	typ := f.Type
	switch name {
	case "count":
		typ = "int8"
	case "min", "max":
		if typ == "varchar" {
			typ = "text"
		}
	case "sum", "avg":
		switch f.Type {
		case "int2", "int4":
			typ = "int8"
			if name == "avg" {
				typ = "numeric"
			}
		case "int8", "numeric":
			typ = "numeric"
		case "float4", "float8":
			if name == "avg" {
				typ = "float8"
			}
		default:
			allow(false)
		}
	default:
		allow(false)
	}
	return "pg_catalog." + name + "(" + f.expr() + ")", name, typ
}
