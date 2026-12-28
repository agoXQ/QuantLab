package engine

import (
	"slices"
	"strconv"
	"strings"

	pg "github.com/pganalyze/pg_query_go/v5"
)

func literal(n *pg.Node) *string {
	x := n.GetAConst()
	allow(x != nil)
	var s string
	switch {
	case x.Isnull:
		return nil
	case x.GetIval() != nil:
		s = strconv.FormatInt(int64(x.GetIval().Ival), 10)
	case x.GetFval() != nil:
		s = x.GetFval().Fval
	case x.GetSval() != nil:
		s = x.GetSval().Sval
	case x.GetBoolval() != nil:
		s = strconv.FormatBool(x.GetBoolval().Boolval)
	default:
		allow(false)
	}
	return &s
}
func (c *compiler) parameter(n *pg.Node, col Column) string {
	v := literal(n)
	require(v != nil, errUnsafe)
	if c.Op != "SELECT" {
		validateValue(col, v)
	}
	c.args = append(c.args, *v)
	return "$" + strconv.Itoa(len(c.args)) + "::pg_catalog." + ident(col.Type)
}

func (c *compiler) predicate(n *pg.Node) string {
	write := c.Op != "SELECT"
	if b := n.GetBoolExpr(); b != nil {
		allow(b.Xpr == nil && len(b.Args) > 1)
		op := " AND "
		if b.Boolop == pg.BoolExprType_OR_EXPR {
			require(!write, errUnsafe)
			op = " OR "
		} else {
			allow(b.Boolop == pg.BoolExprType_AND_EXPR)
		}
		var parts []string
		for _, a := range b.Args {
			parts = append(parts, c.predicate(a))
		}
		return "(" + strings.Join(parts, op) + ")"
	}
	if t := n.GetNullTest(); t != nil {
		require(!write, errUnsafe)
		allow(t.Xpr == nil && !t.Argisrow)
		col := c.column(t.Arg)
		if t.Nulltesttype == pg.NullTestType_IS_NULL {
			return col.expr() + " IS NULL"
		}
		allow(t.Nulltesttype == pg.NullTestType_IS_NOT_NULL)
		return col.expr() + " IS NOT NULL"
	}
	x := n.GetAExpr()
	if write {
		require(x != nil && x.Lexpr.GetColumnRef() != nil, errUnsafe)
	}
	allow(x != nil && len(x.Name) == 1)
	f := c.column(x.Lexpr)
	op := x.Name[0].GetString_().GetSval()
	switch x.Kind {
	case pg.A_Expr_Kind_AEXPR_IN:
		allow(op == "=")
		terms := x.Rexpr.GetList().GetItems()
		allow(len(terms) > 0)
		var args []string
		for _, item := range terms {
			args = append(args, c.parameter(item, f.Column))
		}
		if write {
			require(f.Type != "bool", errUnsafe)
			c.bounds[f.Name] = 3
		}
		return f.expr() + " IN (" + strings.Join(args, ",") + ")"
	case pg.A_Expr_Kind_AEXPR_LIKE:
		require(!write, errUnsafe)
		allow(op == "~~")
		op = "LIKE"
	case pg.A_Expr_Kind_AEXPR_OP:
		allow(slices.Contains([]string{"=", "<>", ">", ">=", "<", "<="}, op))
		if write {
			require(x.Rexpr.GetAConst() != nil, errUnsafe)
			switch op {
			case "=":
				c.bounds[f.Name] = 3
			case ">=", ">", "<=", "<":
				// Only accept two-sided ranges on the same integer column. A
				// comparison at the type minimum/maximum cannot serve as a bound.
				bits := intBits[f.Type]
				require(bits > 0, errUnsafe)
				v := literal(x.Rexpr)
				require(v != nil, errUnsafe)
				value, err := strconv.ParseInt(*v, 10, bits)
				require(err == nil, errUnsafe)
				maxInt := int64(1)<<(bits-1) - 1
				if op == ">" || op == ">=" {
					require(op == ">" || value > -maxInt-1, errUnsafe)
					c.bounds[f.Name] |= 1
				} else {
					require(op == "<" || value < maxInt, errUnsafe)
					c.bounds[f.Name] |= 2
				}
			default:
				require(false, errUnsafe)
			}
		}
	default:
		allow(false)
	}
	return f.expr() + " " + op + " " + c.parameter(x.Rexpr, f.Column)
}

func (c *compiler) target(r *pg.RangeVar, targets []*pg.Node, src *pg.SelectStmt, where *pg.Node) {
	relation := c.relation(r)
	t := c.refs[0]
	for _, key := range t.PrimaryKey {
		c.resolve(key, "")
	}
	var assigned []*string
	provided := map[string]bool{}
	for _, n := range targets {
		x := n.GetResTarget()
		allow(x != nil && len(x.Indirection) == 0 && !provided[x.Name])
		provided[x.Name] = true
		f := c.resolve(x.Name, "").Column
		if c.Op == "UPDATE" {
			require(f.Updatable && !slices.Contains(t.PrimaryKey, x.Name) && !f.Generated, errUnsafe)
			v := literal(x.Val)
			validateValue(f, v)
			assigned = append(assigned, v)
		} else {
			allow(x.Val == nil)
			require(f.Insertable, errDenied)
		}
		c.fields = append(c.fields, f)
	}
	if c.Op == "INSERT" {
		validateSelect(src)
		allow(len(c.fields) > 0 && len(src.ValuesLists) > 0 && len(src.TargetList)+len(src.FromClause)+len(src.SortClause)+len(src.GroupClause) == 0 && src.LimitCount == nil && src.WhereClause == nil)
		require(len(src.ValuesLists) <= 100, errLimit)
		for _, col := range t.Columns {
			if !provided[col.Name] && !col.Generated {
				require(!col.RequiresInsertValue() && !slices.Contains(t.PrimaryKey, col.Name), errConstraint)
			}
		}
		for _, line := range src.ValuesLists {
			row := line.GetList().GetItems()
			allow(len(row) == len(c.fields))
			var vals []*string
			for i, item := range row {
				col := c.fields[i]
				val := literal(item)
				validateValue(col, val)
				require(val != nil || !slices.Contains(t.PrimaryKey, col.Name), errConstraint)
				vals = append(vals, val)
			}
			c.values = append(c.values, vals)
		}
		return
	}
	if c.Op == "UPDATE" {
		allow(len(c.fields) > 0)
		c.values = [][]*string{assigned}
	}
	require(where != nil, errUnsafe)
	pred := c.predicate(where)
	for _, flags := range c.bounds {
		require(flags == 3, errUnsafe)
	}
	require(len(c.bounds) > 0, errUnsafe)
	names := make([]string, 0, len(t.Columns))
	for i, col := range t.Columns {
		names = append(names, "r0."+ident(col.Name)+" AS c"+strconv.Itoa(i))
	}
	names = append(names, "r0.xmin::pg_catalog.text AS v1", "r0.ctid::pg_catalog.text AS v2")
	var keys []string
	for _, key := range t.PrimaryKey {
		keys = append(keys, "r0."+ident(key))
	}
	c.sql = "SELECT " + strings.Join(names, ",") + " FROM " + relation + " WHERE " + pred + " ORDER BY " + strings.Join(keys, ",") + " LIMIT 101"
}
