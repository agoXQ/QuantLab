#!/usr/bin/env python3
"""Emit PostgreSQL 16 SQL only. No database connection, role creation, mutation of PUBLIC or login.

Plan all 11 databases with --generation 1 before provisioning. Use psql -XAtq
-v ON_ERROR_STOP=1 and collect each database's ordered JSON lines as an array
in a single object keyed by database. The first row records DATABASE PUBLIC
privileges even in empty databases. Subsequent rows describe eligible tables.
For initial grant and subsequent read-only verify, pass that file with --expect.
Omit --generation on databases with no writable tables and on ql_console_control.
Keep HBA, dedicated role settings, migration owners and recovery points separate.
"""
import argparse
import hashlib
import json
from pathlib import Path

HERE = Path(__file__).resolve().parent
CONTROL = "ql_console_control"
DBS = tuple("quantlab_" + suffix for suffix in
            "backtest community formula market_data mcp notification platform portfolio strategy training user".split())
PINS = "cfb0af756d9c4906d74f9cd599bd15fa831d51bdd3d0f2d1c3a30a6f7abbc296"


def require(ok, reason):
    if not ok:
        raise ValueError(reason)


def policy():
    """The installed candidate's exact structure identifier, also used by the executor."""
    roots = json.loads((HERE / "market-candidates.json").read_text())
    root, = [Path(x["binding"]["path"]) for x in roots if x["binding"]["repo"] == "QuantLab"]
    pins = (root / "app/sqlconsole/migrations/pins.sql").read_bytes()
    require(hashlib.sha256(pins).hexdigest() == PINS, "pins.sql drift")
    return PLAN.replace("@PINS@", pins.decode()).replace("@PROTECTED@", PROTECTED)


# Denials in catalog.go and catalog-structure.sql are mandatory. Do not make
# the first grant wider than D9, even if a DB owner grants PUBLIC more access.
PROTECTED = ("^pg_|password|passwd|credential|token|secret|api_key|private_key|audit|permission|"
             "account|app_user|ql_console|information_schema|auth|session|user_role")
PLAN = r"""
WITH pins AS (
@PINS@
), candidates AS (
 SELECT c.oid, n.nspname AS ns, c.relname AS tbl, p.structure_version AS version,
   (SELECT conkey FROM pg_constraint WHERE conrelid=c.oid AND contype='p' AND NOT condeferrable) AS pk,
   NOT (c.relhastriggers OR EXISTS (SELECT FROM pg_constraint
          WHERE conrelid=c.oid AND contype NOT IN ('p','u','n'))
        OR EXISTS (SELECT FROM pg_index i JOIN pg_class ic ON ic.oid=i.indexrelid
            JOIN pg_am am ON am.oid=ic.relam WHERE i.indrelid=c.oid AND
            (i.indexprs IS NOT NULL OR i.indpred IS NOT NULL OR am.amname<>'btree'
             OR EXISTS (SELECT FROM pg_opclass oc WHERE oc.oid=ANY(i.indclass) AND oc.opcnamespace<>11)))
       ) AS stable
 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
 JOIN pins p ON p.schema_name=n.nspname AND p.table_name=c.relname
 WHERE c.relkind='r' AND c.relpersistence='p' AND NOT c.relispartition
   AND NOT c.relrowsecurity AND NOT c.relhasrules
   AND NOT EXISTS (SELECT FROM pg_inherits WHERE inhparent=c.oid OR inhrelid=c.oid)
   AND n.nspname NOT IN ('information_schema','ql_console','timescaledb','timescaledb_information','timescaledb_experimental')
   AND n.nspname !~ '^(pg_|_timescaledb_)'
   AND n.nspname COLLATE "C" ~ '^[a-z_][a-z0-9_]{0,62}$' AND n.nspname !~ '@PROTECTED@'
   AND c.relname COLLATE "C" ~ '^[a-z_][a-z0-9_]{0,62}$' AND c.relname !~ '@PROTECTED@'
   AND NOT (n.nspname='mcp' AND c.relname IN ('clients','codes','grants','compute_limits'))
   AND NOT (n.nspname='public' AND c.relname='backtest_evidence_access')
   AND NOT EXISTS (SELECT FROM pg_depend d WHERE d.classid='pg_class'::regclass
                   AND d.objid=c.oid AND d.deptype='e')
), fields AS (
 SELECT c.*,a.attnum,a.attname,a.attidentity,t.typname,
   a.attname COLLATE "C" ~ '^[a-z_][a-z0-9_]{0,62}$' AND a.attname !~ '@PROTECTED@'
   AND a.attgenerated='' AND t.typnamespace=11 AND t.typtype='b'
   AND (a.attcollation=0 OR EXISTS(SELECT FROM pg_collation col
      WHERE col.oid=a.attcollation AND col.collnamespace=11 AND col.collisdeterministic))
   AND t.typname IN ('int2','int4','int8','numeric','text','varchar','bool','date',
                     'timestamp','timestamptz','uuid','float4','float8') AS visible,
   (SELECT seq.oid FROM pg_attrdef d JOIN pg_depend dep
         ON dep.classid='pg_attrdef'::regclass AND dep.objid=d.oid
      JOIN pg_class seq ON seq.oid=dep.refobjid AND dep.refclassid='pg_class'::regclass
      JOIN pg_depend owned ON owned.classid='pg_class'::regclass AND owned.objid=seq.oid
      WHERE d.adrelid=c.oid AND d.adnum=a.attnum AND seq.relkind='S'
        AND owned.deptype='a' AND owned.refclassid='pg_class'::regclass
        AND owned.refobjid=c.oid AND owned.refobjsubid=a.attnum
        AND pg_get_expr(d.adbin,d.adrelid)=format('nextval(%L::regclass)',seq.oid::regclass::text)
   ) AS seq
 FROM candidates c JOIN pg_attribute a ON a.attrelid=c.oid JOIN pg_type t ON t.oid=a.atttypid
 WHERE a.attnum>0 AND NOT a.attisdropped
), summary AS (
 SELECT ns,tbl,oid,version,
  stable AND pk IS NOT NULL AND bool_and(visible AND typname NOT IN ('float4','float8')
    AND ((attidentity='' AND seq IS NULL) OR attnum=ANY(pk))) AS writable,
  array_agg(attname ORDER BY attnum) FILTER (WHERE visible) AS readable,
  array_agg(attname ORDER BY attnum) FILTER (WHERE attidentity<>'a') AS ins,
  array_agg(attname ORDER BY attnum) FILTER (WHERE NOT (attnum=ANY(pk)) AND attidentity='' AND seq IS NULL) AS upd,
  array_agg(seq::bigint ORDER BY attnum) FILTER (WHERE seq IS NOT NULL) AS sequences
 FROM fields GROUP BY ns,tbl,oid,version,stable,pk HAVING bool_or(visible)
)
SELECT jsonb_build_object('database',current_database(),'schema',ns,'table',tbl,'oid',oid::bigint,
 'select',readable,'insert',COALESCE(CASE WHEN writable THEN ins END,'{}'),
 'update',COALESCE(CASE WHEN writable THEN upd END,'{}'),'delete',writable,
 'sequence',COALESCE(CASE WHEN writable THEN sequences END,'{}'),'version',version) AS info
FROM summary ORDER BY ns COLLATE "C",tbl COLLATE "C"
"""

# A null datacl means PostgreSQL's initial default, not the absence of privileges.
# Keep the observed set in the same snapshot as each database's object list.
PUBLIC_DB = """
SELECT ARRAY(SELECT x.privilege_type FROM pg_database d
  CROSS JOIN LATERAL aclexplode(coalesce(d.datacl,acldefault('d',d.datdba))) x
  WHERE d.datname=current_database() AND x.grantee=0
  ORDER BY x.privilege_type COLLATE "C")
"""


def database_row(db, privileges):
    return dict(kind="database", database=db, publicDatabase=privileges,
                delete=False, insert=[], update=[])


def database_plan(control):
    catalog = "SELECT NULL::jsonb AS info WHERE false" if control else policy()
    return f"""
SELECT info FROM (
 SELECT jsonb_build_object('kind','database','database',current_database(),
        'publicDatabase',({PUBLIC_DB}),'delete',false,'insert','[]'::jsonb,'update','[]'::jsonb) AS info
 UNION ALL
 SELECT info FROM ({catalog}) AS objects
) AS combined ORDER BY (info->>'schema') COLLATE "C" NULLS FIRST,(info->>'table') COLLATE "C"
"""


# One row per granted privilege. A null column means table-level privilege.
# Exact comparison against both table and column ACLs detects broader grants
# (including grants on objects excluded from the current catalog).
EXPECTED = """
WITH objects AS (
 SELECT * FROM jsonb_to_recordset(planned) AS o("schema" text,"table" text,
   "select" text[],"insert" text[],"update" text[],"delete" bool,sequence bigint[])
 WHERE o."schema" IS NOT NULL
), tables AS (
 SELECT 'TABLE' AS kind,reader AS who,o."schema" AS ns,o."table" AS tbl,
        'SELECT' AS privilege,unnest(o."select") AS col FROM objects o
 UNION ALL
 SELECT 'TABLE',writer,o."schema",o."table",a.privilege,unnest(a.cols)
 FROM objects o CROSS JOIN LATERAL (VALUES
   ('SELECT',o."select" || ARRAY['xmin','ctid']),('INSERT',o."insert"),
   ('UPDATE',o."update"),('DELETE',ARRAY[NULL::text])) a(privilege,cols)
 WHERE o."delete" AND writer IS NOT NULL
 UNION ALL
 SELECT 'TABLE',reader,o."schema",o."table",'SELECT',unnest(ARRAY['xmin','ctid'])
 FROM objects o WHERE o."delete" AND writer IS NOT NULL
 UNION ALL
 SELECT 'SEQUENCE',writer,n.nspname::text,c.relname::text,'USAGE',NULL
 FROM objects o CROSS JOIN LATERAL unnest(o.sequence) s(id)
 JOIN pg_class c ON c.oid=s.id AND c.relkind='S' JOIN pg_namespace n ON n.oid=c.relnamespace
 WHERE o."delete" AND writer IS NOT NULL
 UNION ALL
 SELECT 'TABLE',writer,'ql_console',t,priv,NULL FROM (VALUES
   ('instance','SELECT'),('receipt','SELECT'),('receipt','INSERT')) q(t,priv)
 WHERE writer IS NOT NULL
 UNION ALL
 SELECT 'TABLE','sql_ctl','ql_console',t,priv,NULL
 FROM (VALUES ('policy_epoch'),('workspace'),('intent'),('event')) q(t)
 CROSS JOIN (VALUES ('SELECT'),('INSERT'),('UPDATE')) a(priv)
 WHERE control AND (priv <> 'UPDATE' OR t IN ('workspace','intent'))
 UNION ALL
 SELECT 'SEQUENCE','sql_ctl','ql_console','event_seq_seq','USAGE',NULL WHERE control
), required AS (
 SELECT * FROM tables
 UNION SELECT 'SCHEMA',who,ns,NULL,'USAGE',NULL FROM tables
 UNION SELECT 'DATABASE',unnest(roles),current_database()::text,NULL,'CONNECT',NULL
)
"""

ACTUAL = """
, acls AS (
 SELECT 'TABLE' AS kind,n.nspname::text AS ns,c.relname::text AS tbl,
        a.attname::text AS col,a.attacl AS acl
 FROM pg_attribute a JOIN pg_class c ON c.oid=a.attrelid JOIN pg_namespace n ON n.oid=c.relnamespace
 WHERE a.attacl IS NOT NULL
 UNION ALL
 SELECT CASE WHEN c.relkind='S' THEN 'SEQUENCE' ELSE 'TABLE' END,
        n.nspname::text,c.relname::text,NULL,c.relacl
 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE c.relacl IS NOT NULL
 UNION ALL SELECT 'SCHEMA',nspname::text,NULL,NULL,nspacl FROM pg_namespace
 UNION ALL SELECT 'DATABASE',datname::text,NULL,NULL,datacl FROM pg_database
), actual AS (
 SELECT kind,r.rolname::text AS who,ns,tbl,x.privilege_type AS privilege,col
 FROM acls CROSS JOIN LATERAL aclexplode(acl) x JOIN pg_roles r ON r.oid=x.grantee
 WHERE r.rolname=ANY(roles) AND NOT x.is_grantable
), mismatches AS (
 (SELECT * FROM required EXCEPT SELECT * FROM actual)
 UNION ALL (SELECT * FROM actual EXCEPT SELECT * FROM required)
)
SELECT EXISTS (SELECT FROM mismatches) OR EXISTS (
 SELECT FROM acls CROSS JOIN LATERAL aclexplode(acl) x JOIN pg_roles r ON r.oid=x.grantee
 WHERE r.rolname=ANY(roles) AND x.is_grantable
) INTO bad
"""

CHECK = """
IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname=ANY(roles) GROUP BY true::bool
               HAVING count(*)=cardinality(roles)) OR EXISTS (
 SELECT FROM pg_roles r WHERE rolname=ANY(roles) AND
 (rolsuper OR rolcreaterole OR rolcreatedb OR rolbypassrls OR rolreplication OR rolinherit
  OR (initial AND rolcanlogin) OR EXISTS(SELECT FROM pg_auth_members WHERE member=r.oid OR roleid=r.oid)
  OR EXISTS(SELECT FROM pg_shdepend WHERE refclassid='pg_authid'::regclass AND refobjid=r.oid
            AND (deptype<>'a' OR classid NOT IN ('pg_class'::regclass,'pg_namespace'::regclass,'pg_database'::regclass)
                 OR dbid NOT IN (0,(SELECT oid FROM pg_database WHERE datname=current_database()))))
 )) THEN RAISE EXCEPTION 'missing or unsafe dedicated role'; END IF;
IF initial AND EXISTS (
 SELECT FROM pg_shdepend d JOIN pg_roles r ON d.refclassid='pg_authid'::regclass AND d.refobjid=r.oid
 WHERE r.rolname=ANY(roles)
) THEN RAISE EXCEPTION 'existing dependencies or grants'; END IF;
IF EXISTS (SELECT FROM pg_database d CROSS JOIN LATERAL aclexplode(d.datacl) x
    JOIN pg_roles r ON r.oid=x.grantee WHERE r.rolname=ANY(roles)
    AND x.privilege_type IN ('CREATE','TEMPORARY'))
 THEN RAISE EXCEPTION 'unsafe dedicated database privilege'; END IF;
IF EXISTS (SELECT FROM pg_namespace n CROSS JOIN LATERAL aclexplode(n.nspacl) x
            WHERE x.grantee=0 AND x.privilege_type='CREATE' AND n.nspname !~ '^pg_')
 OR EXISTS (SELECT FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
            CROSS JOIN LATERAL aclexplode(c.relacl) x WHERE x.grantee=0 AND n.nspname !~ '^pg_'
            AND n.nspname<>'information_schema')
 OR EXISTS (SELECT FROM pg_attribute a JOIN pg_class c ON c.oid=a.attrelid
            JOIN pg_namespace n ON n.oid=c.relnamespace CROSS JOIN LATERAL aclexplode(a.attacl) x
            WHERE x.grantee=0 AND n.nspname !~ '^pg_' AND n.nspname<>'information_schema')
 OR EXISTS (SELECT FROM pg_roles r JOIN pg_proc p ON p.prosecdef
            JOIN pg_namespace n ON n.oid=p.pronamespace WHERE r.rolname=ANY(roles)
            AND n.nspname !~ '^pg_' AND n.nspname<>'information_schema'
            AND has_function_privilege(r.oid,p.oid,'EXECUTE')
            AND has_schema_privilege(r.oid,n.oid,'USAGE'))
 THEN RAISE EXCEPTION 'unsafe inherited PUBLIC rights'; END IF;
"""

GRANT = """
FOR item IN
@EXPECTED@
 SELECT kind,who,ns,tbl,privilege,string_agg(quote_ident(col),',' ORDER BY col) AS cols
 FROM required GROUP BY kind,who,ns,tbl,privilege ORDER BY kind,who,ns,tbl,privilege
LOOP
 EXECUTE format('GRANT %s%s ON %s %I%s TO %I', item.privilege,
   CASE WHEN item.cols IS NULL THEN '' ELSE '('||item.cols||')' END,
   item.kind,item.ns,CASE WHEN item.tbl IS NULL THEN '' ELSE '.'||quote_ident(item.tbl) END,item.who);
END LOOP;
"""


def generate(db, action="plan", generation=None, expected=None):
    require(db in DBS + (CONTROL,) and action in ("plan", "grant", "verify"), "invalid input")
    control = db == CONTROL
    require(generation is None or (not control and type(generation) is int and 0 < generation < 2**63),
            "invalid generation")
    reader = "sql_ctl" if control else "sql_ro_" + db[len("quantlab_"):]
    writer = "NULL" if not generation else "'sql_rw_" + db[len("quantlab_"):] + "'"
    plan = database_plan(control)
    fmt = "BEGIN" + ("" if action == "grant" else " READ ONLY") + """;
SET LOCAL search_path=pg_catalog;
SET LOCAL statement_timeout='15s';
SET LOCAL lock_timeout='500ms';
"""
    guard = f"""IF current_database()<>'{db}' OR pg_is_in_recovery() OR
 current_setting('server_version_num')::int/10000<>16 THEN RAISE EXCEPTION 'wrong database or server'; END IF;
IF ({PUBLIC_DB}) <> ARRAY[]::text[]
 AND ({str(control).lower()} OR ({PUBLIC_DB}) <> ARRAY['CONNECT','TEMPORARY']::text[])
 THEN RAISE EXCEPTION 'unexpected PUBLIC database privileges'; END IF;"""
    if action == "plan":
        return fmt + "DO $guard$ BEGIN " + guard + " END $guard$;\n" + plan + ";\nROLLBACK;\n"
    if control:
        selected = [database_row(db, [])]
    else:
        require(isinstance(expected, dict) and set(expected)==set(DBS)
                and all(isinstance(rows, list) for rows in expected.values()), "need reviewed 11-database plan")
        selected = expected[db]
        require(selected and selected[0] in (database_row(db, []), database_row(db, ["CONNECT", "TEMPORARY"])),
                "missing or invalid PUBLIC database snapshot")
        require(bool(generation) == any(row["delete"] for row in selected), "generation/write coverage mismatch")
    snapshot = json.dumps(selected, ensure_ascii=True, allow_nan=False).encode().hex()
    body = f"""
DO $acl$
DECLARE
 control constant boolean := {str(control).lower()};
 initial boolean := {str(action == "grant").lower()};
 reader constant text := '{reader}';
 writer constant text := {writer};
 roles constant text[] := array_remove(ARRAY[reader,writer],NULL);
 item record;
 planned jsonb;
 bad boolean;
BEGIN
{guard}
{CHECK}
SELECT coalesce(jsonb_agg(info),'[]'::jsonb) INTO planned FROM ({plan}) p;
IF planned IS DISTINCT FROM convert_from(decode('{snapshot}','hex'),'UTF8')::jsonb
 THEN RAISE EXCEPTION 'reviewed object, column or version mismatch'; END IF;
"""
    if generation:
        body += f"""
IF NOT (SELECT count(*)=1 AND bool_and(singleton AND target='{db}' AND generation={generation})
        FROM ql_console.instance) THEN RAISE EXCEPTION 'wrong primary witness'; END IF;
"""
    if action == "grant":
        body += GRANT.replace("@EXPECTED@", EXPECTED) + "\ninitial := false;\n" + CHECK
        body += f"""
IF (SELECT coalesce(jsonb_agg(info),'[]'::jsonb) FROM ({plan}) p) IS DISTINCT FROM planned
 THEN RAISE EXCEPTION 'catalog changed during grant'; END IF;
"""
    body += EXPECTED + ACTUAL + """;
IF bad THEN RAISE EXCEPTION 'ACL mismatch'; END IF;
END $acl$;
"""
    return fmt + body + ("COMMIT;\n" if action == "grant" else "ROLLBACK;\n")


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("database", choices=DBS + (CONTROL,))
    p.add_argument("--action", choices=("plan", "grant", "verify"), default="plan")
    p.add_argument("--generation", type=int)
    p.add_argument("--expect", type=Path)
    args = p.parse_args()
    expected = json.loads(args.expect.read_text()) if args.expect else None
    print(generate(args.database, args.action, args.generation, expected), end="")
