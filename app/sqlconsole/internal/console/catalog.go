package console

import (
	"context"
	"database/sql"
	"errors"
	"github.com/agoXQ/QuantLab/app/sqlconsole/internal/engine"
	"github.com/agoXQ/QuantLab/app/sqlconsole/migrations"
	"github.com/lib/pq"
	"slices"
	"strings"
)

var deny = errors.New("DENIED")
var unsafeWrite = errors.New("UNSAFE_WRITE")
var targetDown = errors.New("TARGET_UNAVAILABLE")
var auditDown = errors.New("AUDIT_UNAVAILABLE")
var stale = errors.New("PREVIEW_STALE")
var busyErr = errors.New("BUSY")

func safeObject(n string) bool {
	if !ident.MatchString(n) || strings.HasPrefix(n, "pg_") {
		return false
	}
	for _, s := range []string{"password", "passwd", "credential", "token", "secret", "api_key", "private_key", "audit", "permission", "account", "app_user", "ql_console", "information_schema", "auth", "session", "user_role"} {
		if strings.Contains(n, s) {
			return false
		}
	}
	return true
}
func qualified(a, b string) string { return pq.QuoteIdentifier(a) + "." + pq.QuoteIdentifier(b) }
func checkRole(ctx context.Context, tx *sql.Tx, name string) error {
	_, err := checkDatabaseRole(ctx, tx, name, "")
	return err
}

// A pooled session outlives the login exchange. Verify current capabilities
// on every transaction, including the reader used to authorize a preview.
func checkDatabaseRole(ctx context.Context, tx *sql.Tx, name, role string) (int, error) {
	var pid int
	var allowed bool
	err := tx.QueryRowContext(ctx, `SELECT pg_backend_pid(), current_database()=$1 AND NOT pg_is_in_recovery()
 AND rolcanlogin AND (rolvaliduntil IS NULL OR rolvaliduntil>clock_timestamp())
 AND has_database_privilege(r.oid,current_database(),'CONNECT') AND NOT
  (rolsuper OR rolcreaterole OR rolcreatedb OR rolbypassrls OR rolreplication OR
  EXISTS (SELECT 1 FROM pg_auth_members WHERE member=r.oid) OR
  EXISTS (SELECT 1 FROM pg_database WHERE datname=current_database() AND datdba=r.oid))
  FROM pg_roles r WHERE rolname=COALESCE(NULLIF($2::name,''),current_user)`, name, role).Scan(&pid, &allowed)
	if err != nil {
		return 0, err
	}
	if !allowed {
		return 0, deny
	}
	return pid, nil
}

var pinSQL = "SELECT structure_version FROM (" + migrations.Pins + ") AS pins WHERE schema_name=$1 AND table_name=$2"

const tableSQL = `SELECT c.oid::bigint,c.relkind::text,
  NOT (c.relhasrules OR c.relispartition OR c.relhastriggers OR c.relrowsecurity
  OR EXISTS(SELECT 1 FROM pg_inherits WHERE inhparent=c.oid OR inhrelid=c.oid)
  OR EXISTS(SELECT 1 FROM pg_constraint WHERE conrelid=c.oid AND contype NOT IN ('p','u','n'))
  OR EXISTS(SELECT 1 FROM pg_index i JOIN pg_class ic ON ic.oid=i.indexrelid
    JOIN pg_am am ON am.oid=ic.relam WHERE i.indrelid=c.oid AND
    (i.indexprs IS NOT NULL OR i.indpred IS NOT NULL OR am.amname!='btree'
     OR EXISTS (SELECT 1 FROM pg_opclass oc WHERE oc.oid=ANY(i.indclass) AND oc.opcnamespace<>11)))),
  COALESCE((SELECT array_agg(a.attname::text ORDER BY k.ord)
    FROM pg_constraint p CROSS JOIN LATERAL unnest(p.conkey) WITH ORDINALITY k(attnum,ord)
    JOIN pg_attribute a ON a.attrelid=p.conrelid AND a.attnum=k.attnum
    WHERE p.contype='p' AND p.conrelid=c.oid AND NOT p.condeferrable),'{}')
 FROM pg_class c JOIN pg_namespace ns ON ns.oid=c.relnamespace
 WHERE ns.nspname=$1 AND c.relname=$2 AND c.relkind='r' AND NOT c.relrowsecurity AND NOT c.relispartition
 AND NOT c.relhasrules AND c.relpersistence='p' AND c.relowner<>current_user::regrole
 AND has_schema_privilege(ns.oid,'USAGE') AND has_schema_privilege($3::name, ns.oid,'USAGE') AND current_user=$4::name`
const columnSQL = `SELECT a.attname,t.typname,a.atttypmod,a.attnotnull,
 a.attidentity<>'' OR CASE WHEN a.atthasdef AND $2::text<>'' THEN EXISTS (
 SELECT 1 FROM pg_attrdef d JOIN pg_depend dep ON dep.objid=d.oid AND dep.classid='pg_attrdef'::regclass
 JOIN pg_class seq ON seq.oid=dep.refobjid AND dep.refclassid='pg_class'::regclass
 JOIN pg_depend owned ON owned.classid='pg_class'::regclass AND owned.objid=seq.oid
 WHERE d.adrelid=a.attrelid AND d.adnum=a.attnum AND seq.relkind='S' AND owned.deptype='a'
 AND owned.refclassid='pg_class'::regclass AND owned.refobjid=a.attrelid AND owned.refobjsubid=a.attnum
 AND pg_get_expr(d.adbin,d.adrelid)=format('nextval(%L::regclass)',seq.oid::regclass::text)
 AND CASE WHEN seq.relkind='S' THEN has_sequence_privilege($2::name,seq.oid,'USAGE') ELSE false END
 ) ELSE false END,a.atthasdef,a.attgenerated<>'',
 has_column_privilege(a.attrelid,a.attnum,'SELECT') AND has_column_privilege($3::name,a.attrelid,a.attnum,'SELECT'),
 CASE WHEN $2::text='' THEN false ELSE has_column_privilege($2::name,a.attrelid,a.attnum,'SELECT')
 AND has_schema_privilege($2::name,$4,'USAGE') END,
 CASE WHEN $2::text='' THEN false ELSE a.attidentity<>'a' AND has_column_privilege($2::name,a.attrelid,a.attnum,'INSERT') AND has_column_privilege($2::name,a.attrelid,a.attnum,'SELECT') END,
 CASE WHEN $2::text='' THEN false ELSE has_column_privilege($2::name,a.attrelid,a.attnum,'UPDATE') AND has_column_privilege($2::name,a.attrelid,a.attnum,'SELECT') END,
 t.typnamespace=11 AND t.typtype='b' AND
   (a.attcollation=0 OR EXISTS (SELECT 1 FROM pg_collation c WHERE c.oid=a.attcollation AND c.collnamespace=11 AND c.collisdeterministic))
 FROM pg_attribute a JOIN pg_type t ON t.oid=a.atttypid
 WHERE a.attrelid=$1 AND a.attnum>0 AND NOT a.attisdropped ORDER BY a.attnum`

// Direct targets resolve names in the current transaction. Only the database
// role grants access; the name checks below can only narrow that access.
const discoverSQL = `SELECT n.nspname, c.relname
 FROM pg_catalog.pg_class c JOIN pg_catalog.pg_namespace n ON n.oid=c.relnamespace
 WHERE c.relkind='r' AND c.relpersistence='p' AND NOT c.relispartition
 AND NOT c.relrowsecurity AND NOT c.relhasrules AND n.nspname !~ '^(pg_|_timescaledb_)'
 AND n.nspname NOT IN ('information_schema','ql_console')
 AND ($1::text='' OR n.nspname=$1) AND ($2::text='' OR c.relname=$2)
 AND has_schema_privilege(n.oid,'USAGE') AND has_any_column_privilege(c.oid,'SELECT')
 AND NOT EXISTS (SELECT 1 FROM pg_catalog.pg_depend d WHERE d.classid='pg_class'::regclass
   AND d.objid=c.oid AND d.deptype='e')
 ORDER BY 1,2`

func directObject(schema, name string) bool {
	if !safeObject(schema) || !safeObject(name) {
		return false
	}
	// Credential and entitlement tables whose names pass the generic filter.
	switch schema + "." + name {
	case "mcp.clients", "mcp.codes", "mcp.grants", "mcp.compute_limits", "public.backtest_evidence_access":
		return false
	}
	return true
}

func (t *target) discover(ctx context.Context, tx *sql.Tx, schema, name string) ([]Rule, error) {
	rows, err := tx.QueryContext(ctx, discoverSQL, schema, name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var names []Rule
	for rows.Next() {
		var r Rule
		if err := rows.Scan(&r.Schema, &r.Table); err != nil {
			return nil, err
		}
		if directObject(r.Schema, r.Table) {
			names = append(names, r)
		}
	}
	return names, rows.Err()
}

func (t *target) metadata(ctx context.Context, tx *sql.Tx, rule Rule, write, asWriter bool) (engine.Table, error) {
	item := engine.Table{Schema: rule.Schema, Table: rule.Table, Actions: []string{"SELECT"}, PrimaryKey: []string{}}
	var safe bool
	var kind string
	if !safeObject(rule.Schema) || !safeObject(rule.Table) {
		return item, deny
	}
	role := t.reader
	if asWriter {
		role = t.writer
	}
	if err := tx.QueryRowContext(ctx, tableSQL, rule.Schema, rule.Table, t.reader, role).Scan(&item.OID, &kind, &safe, pq.Array(&item.PrimaryKey)); err != nil {
		return item, err
	}
	var version string
	if err := tx.QueryRowContext(ctx, pinSQL, rule.Schema, rule.Table).Scan(&version); err != nil {
		return item, err
	}
	if t.DirectSQL {
		item.StructureVersion = version
	} else if version != rule.StructureVersion || !slices.Equal(item.PrimaryKey, rule.PrimaryKey) {
		return item, sql.ErrNoRows
	}
	rows, err := tx.QueryContext(ctx, columnSQL, item.OID, t.writer, t.reader, rule.Schema)
	if err != nil {
		return item, err
	}
	defer rows.Close()
	canWrite := write && safe && len(item.PrimaryKey) > 0
	ins, upd := false, false
	allRequired := true
	for rows.Next() {
		var c engine.Column
		var def, generated, read, writerRead, insert, update, builtin bool
		if err := rows.Scan(&c.Name, &c.Type, &c.TypeMod, &c.NotNull, &c.Generated, &def, &generated, &read, &writerRead, &insert, &update, &builtin); err != nil {
			return item, err
		}
		if !builtin || !slices.Contains([]string{"int2", "int4", "int8", "numeric", "text", "varchar", "bool", "date", "timestamp", "timestamptz", "uuid", "float4", "float8"}, c.Type) || !safeObject(c.Name) || !read || (!t.DirectSQL && !slices.Contains(rule.Read, c.Name)) || generated {
			item.Partial = true
			canWrite = false
			continue
		}
		// Direct INSERT requires all ordinary defaults explicitly. UPDATE and
		// DELETE do not evaluate unrelated defaults. Preserve legacy restrictions.
		c.HasDefault = t.DirectSQL && def
		if !writerRead || (!t.DirectSQL && def && !c.Generated) || (c.Generated && !slices.Contains(item.PrimaryKey, c.Name)) || strings.HasPrefix(c.Type, "float") {
			canWrite = false
		}
		c.Insertable = (t.DirectSQL || slices.Contains(rule.Insert, c.Name)) && insert
		if t.DirectSQL && c.RequiresInsertValue() && !c.Insertable {
			allRequired = false
		}
		c.Updatable = (t.DirectSQL || slices.Contains(rule.Update, c.Name)) && update && !slices.Contains(item.PrimaryKey, c.Name) && !c.Generated
		ins = ins || c.Insertable
		upd = upd || c.Updatable
		item.Columns = append(item.Columns, c)
	}
	if err := rows.Err(); err != nil {
		return item, err
	}
	for _, pk := range item.PrimaryKey {
		if !slices.ContainsFunc(item.Columns, func(c engine.Column) bool { return c.Name == pk }) {
			item.PrimaryKey = []string{}
			canWrite = false
			break
		}
	}
	if canWrite {
		if !allRequired {
			for i := range item.Columns {
				item.Columns[i].Insertable = false
			}
		} else if ins {
			item.Actions = append(item.Actions, "INSERT")
		}
		if upd {
			item.Actions = append(item.Actions, "UPDATE")
		}
		if t.DirectSQL || rule.Delete {
			del := true
			if t.writer != "" {
				if err := tx.QueryRowContext(ctx, "SELECT has_table_privilege($2::name,$1::oid,'DELETE')", item.OID, t.writer).Scan(&del); err != nil {
					return item, err
				}
			}
			if del {
				item.Actions = append(item.Actions, "DELETE")
			}
		}
	} else {
		for i := range item.Columns {
			item.Columns[i].Insertable = false
			item.Columns[i].Updatable = false
		}
	}
	return item, nil
}
func catalogFor(ctx context.Context, tx *sql.Tx, t *target, admin bool) ([]engine.Table, error) {
	if err := checkRole(ctx, tx, t.Database); err != nil {
		return nil, err
	}
	return t.lookup(ctx, tx, admin)("", "")
}

// Resolve only matching candidates. Share results between aliases in this
// parse, never across requests or with the fresh inspection under table lock.
func (t *target) lookup(ctx context.Context, tx *sql.Tx, admin bool) engine.TableLookup {
	seen := make(map[string]engine.Table)
	return func(schema, name string) ([]engine.Table, error) {
		out := []engine.Table{}
		candidates := t.Tables
		if t.DirectSQL {
			var err error
			candidates, err = t.discover(ctx, tx, schema, name)
			if err != nil {
				return nil, err
			}
		}
		for _, rule := range candidates {
			k := rule.Schema + "." + rule.Table
			if (name != "" && name != rule.Table) || (schema != "" && schema != rule.Schema) {
				continue
			}
			table, ok := seen[k]
			if !ok {
				var err error
				table, err = t.metadata(ctx, tx, rule, admin, false)
				if err == sql.ErrNoRows {
					table = engine.Table{}
				} else if err != nil {
					return nil, err
				}
				seen[k] = table
			}
			if len(table.Columns) > 0 {
				out = append(out, table)
			}
		}
		return out, nil
	}
}
func configure(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `SET LOCAL search_path=pg_catalog; SET LOCAL statement_timeout='3s';
 SET LOCAL lock_timeout='100ms'; SET LOCAL client_connection_check_interval='100ms'; SET LOCAL idle_in_transaction_session_timeout='2s';
 SET LOCAL DateStyle='ISO, YMD'; SET LOCAL TIME ZONE 'UTC'; SET LOCAL max_parallel_workers_per_gather=0`)
	return err
}
