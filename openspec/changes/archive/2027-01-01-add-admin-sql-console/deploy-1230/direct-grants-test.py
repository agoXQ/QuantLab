#!/usr/bin/env python3
"""Exercise only a new native-suite PG cluster. Usage: python3 -IB direct-grants-test.py QA"""
import argparse
import ctypes as c
import json
import os
from pathlib import Path
import runpy
import subprocess
import tempfile
from urllib.parse import urlsplit

HERE = Path(__file__).resolve().parent


def require(ok, why):
    if not ok:
        raise RuntimeError(why)


class Local:
    """The native package contains libpq 16.16, without a standalone psql."""
    def __init__(self, qa, dsn):
        u = urlsplit(dsn)
        require(u.hostname == "127.0.0.1" and u.username == "ql_test" and u.path == "/ql_test"
                and 1024 < u.port < 65536, "expected private native-suite fixture")
        self.master = dsn
        p = c.CDLL(str(qa / "native-db/package/native/lib/libpq.5.dylib"))
        self.pq = p
        for function, result, args in (
            ("PQconnectdb", c.c_void_p, [c.c_char_p]), ("PQstatus", c.c_int, [c.c_void_p]),
            ("PQfinish", None, [c.c_void_p]), ("PQexec", c.c_void_p, [c.c_void_p, c.c_char_p]),
            ("PQresultStatus", c.c_int, [c.c_void_p]), ("PQresultErrorMessage", c.c_char_p, [c.c_void_p]),
            ("PQclear", None, [c.c_void_p]), ("PQntuples", c.c_int, [c.c_void_p]),
            ("PQgetvalue", c.c_char_p, [c.c_void_p, c.c_int, c.c_int]),
        ):
            getattr(p, function).restype = result
            getattr(p, function).argtypes = args
        require(p.PQlibVersion() == 160016, "expected bundled libpq")

    def sql(self, db, query, reject=""):
        require(db in ("ql_test", "quantlab_user", "quantlab_mcp", "ql_console_control"), "bad fixture")
        p = self.pq
        conn = p.PQconnectdb(self.master.replace("/ql_test?", "/" + db + "?").encode())
        require(conn, "fixture allocation")
        try:
            require(p.PQstatus(conn) == 0, "private connection failed")
            result = p.PQexec(conn, query.encode())
            require(result, "missing libpq result")
            try:
                err = p.PQresultErrorMessage(result).decode()
                if reject:
                    require(p.PQresultStatus(result) == 7 and reject in err, "expected " + reject + ": " + err)
                    return
                require(p.PQresultStatus(result) in (1, 2), err)
                return [p.PQgetvalue(result, i, 0).decode() for i in range(p.PQntuples(result))]
            finally:
                p.PQclear(result)
        finally:
            p.PQfinish(conn)


def exercise(qa, dsn):
    sql = Local(qa, dsn).sql
    main, ctl, empty = "quantlab_user", "ql_console_control", "quantlab_mcp"
    for db in (main, ctl, empty):
        sql("ql_test", "CREATE DATABASE " + db)
    sql(main, """
        CREATE ROLE sql_ro_user NOLOGIN NOINHERIT;
        CREATE ROLE sql_rw_user NOLOGIN NOINHERIT;
        CREATE ROLE sql_ro_mcp NOLOGIN NOINHERIT;
        CREATE ROLE sql_ctl NOLOGIN NOINHERIT;
        CREATE TABLE demo(id bigserial PRIMARY KEY, note text NOT NULL, flag boolean DEFAULT false);
        CREATE TABLE visible_only(id int PRIMARY KEY, note text, secret_key text);
        CREATE TABLE awkward(id int PRIMARY KEY, info jsonb);
        CREATE TABLE metric(id int PRIMARY KEY, value float8);
        CREATE TABLE constrained(id int PRIMARY KEY CHECK(id > 0));
        CREATE TABLE no_key(note text);
        CREATE TABLE partial_index(id int PRIMARY KEY, note text);
        CREATE UNIQUE INDEX conditional ON partial_index(note) WHERE note IS NOT NULL;
        CREATE TABLE strictid(id int GENERATED ALWAYS AS IDENTITY PRIMARY KEY, note text);
        CREATE TABLE with_default(id int PRIMARY KEY, ord serial);
        CREATE TABLE private_key_store(id int PRIMARY KEY);
        CREATE TABLE app_user(id int PRIMARY KEY);
        CREATE TABLE backtest_evidence_access(id int PRIMARY KEY);
        CREATE TABLE rls_test(id int PRIMARY KEY);
        ALTER TABLE rls_test ENABLE ROW LEVEL SECURITY;
        CREATE SCHEMA mcp;
        CREATE TABLE mcp.clients(id int PRIMARY KEY);
        CREATE TABLE mcp.codes(id int PRIMARY KEY);
        CREATE TABLE mcp.grants(id int PRIMARY KEY);
        CREATE TABLE mcp.compute_limits(id int PRIMARY KEY);
        CREATE VIEW misleading AS SELECT id FROM app_user;
    """)
    current = json.loads((qa / "logs/exports.json").read_text())["QuantLab"]
    migrations = Path(current["test"]) / "app/sqlconsole/migrations"
    sql(main, (migrations / "target.sql").read_text())
    sql(ctl, (migrations / "control.sql").read_text())
    sql(main, "INSERT INTO ql_console.instance(target,generation) VALUES ('quantlab_user', 1)")
    print("PASS fresh native cluster, schema and isolated roles", flush=True)
    mod = runpy.run_path(str(HERE / "direct-grants.py"))
    review = {name: [mod["database_row"](name, [])] for name in mod["DBS"]}
    def gen(db, action, generation):
        return mod["generate"](db, action, generation, review)
    def script(action="verify", generation=1):
        return gen(main, action, generation)
    review[main] = [json.loads(s) for s in sql(main, script("plan").removesuffix("ROLLBACK;\n"))]
    require({r['table'] for r in review[main] if r['delete']} == {'demo', 'strictid'}, "unexpected write plan")
    # Default business privileges must reach the actual role ACL check.
    sql(main, script(), "ACL mismatch")
    require(review[main][0].get("publicDatabase") == ["CONNECT", "TEMPORARY"], "missing PUBLIC snapshot")
    sql(main, "REVOKE TEMP ON DATABASE quantlab_user FROM PUBLIC")
    sql(main, script("grant"), "PUBLIC")
    sql(main, "REVOKE CONNECT ON DATABASE quantlab_user FROM PUBLIC")
    sql(main, script("grant"), "mismatch")
    sql(main, "GRANT TEMP ON DATABASE quantlab_user TO PUBLIC")
    sql(main, script("grant"), "PUBLIC")
    sql(main, "GRANT CONNECT,CREATE ON DATABASE quantlab_user TO PUBLIC")
    sql(main, script("grant"), "PUBLIC")
    sql(main, "REVOKE CREATE ON DATABASE quantlab_user FROM PUBLIC")
    sql(main, "GRANT TEMP ON DATABASE quantlab_user TO sql_ro_user")
    sql(main, script("grant"), "existing")
    sql(main, "REVOKE TEMP ON DATABASE quantlab_user FROM sql_ro_user")
    sql(main, script("grant", 2), "witness")
    sql(empty, script("grant"), "wrong database")
    sql(main, "GRANT SELECT ON app_user TO sql_ro_user")
    sql(main, script("grant"), "existing")
    sql(main, "REVOKE SELECT ON app_user FROM sql_ro_user")
    sql(main, "ALTER ROLE sql_rw_user CREATEROLE")
    sql(main, script("grant"), "role")
    sql(main, "ALTER ROLE sql_rw_user NOCREATEROLE")
    sql(main, "GRANT SELECT ON app_user TO PUBLIC")
    sql(main, script("grant"), "PUBLIC")
    sql(main, "REVOKE SELECT ON app_user FROM PUBLIC")
    print("PASS public privileges, wrong database, wrong generation, old ACL and elevated role rejected", flush=True)
    sql(main, script("grant"))
    sql(main, script())
    sql(main, "GRANT TEMP ON DATABASE quantlab_user TO sql_rw_user")
    sql(main, script(), "dedicated database privilege")
    sql(main, "REVOKE TEMP ON DATABASE quantlab_user FROM sql_rw_user")
    sql(main, "GRANT CREATE ON DATABASE quantlab_user TO sql_ro_user")
    sql(main, script(), "dedicated database privilege")
    sql(main, "REVOKE CREATE ON DATABASE quantlab_user FROM sql_ro_user")
    sql(main, "REVOKE ALL ON DATABASE quantlab_user FROM PUBLIC")
    sql(main, script(), "mismatch")
    sql(main, "GRANT CONNECT,TEMP ON DATABASE quantlab_user TO PUBLIC")
    sql(main, script())
    print("PASS default PUBLIC preserved, partial sets, CREATE, dedicated TEMP and ACL drift rejected", flush=True)
    sql(main, script("grant"), "existing")
    sql(main, "SET ROLE sql_ro_user; SELECT id, note FROM visible_only")
    sql(main, "SET ROLE sql_ro_user; SELECT secret_key FROM visible_only", "permission denied")
    sql(main, "SET ROLE sql_ro_user; SELECT * FROM ql_console.receipt", "permission denied")
    sql(main, "SET ROLE sql_ro_user; DELETE FROM demo", "permission denied")
    for table in ("private_key_store", "app_user", "backtest_evidence_access", "rls_test",
                  "mcp.clients", "mcp.codes", "mcp.grants", "mcp.compute_limits", "misleading"):
        sql(main, f"SET ROLE sql_ro_user; SELECT * FROM {table}", "permission denied")
    for table in ("visible_only", "metric", "awkward", "constrained", "no_key", "partial_index", "with_default"):
        sql(main, f"SET ROLE sql_ro_user; SELECT * FROM {table} LIMIT 0" if table not in ("visible_only", "awkward")
            else f"SET ROLE sql_ro_user; SELECT id FROM {table}")
        sql(main, f"SET ROLE sql_rw_user; DELETE FROM {table}", "permission denied")
    print("PASS protected tables and columns, incomplete and unsafe writes rejected", flush=True)
    sql(main, """BEGIN;
      SET LOCAL ROLE sql_rw_user;
      SELECT * FROM ql_console.instance;
      INSERT INTO ql_console.receipt(id,actor,target,generation,schema_name,table_name,relation_oid,action,expected,state)
      VALUES (gen_random_uuid(),'1','quantlab_user',1,'public','demo','demo'::regclass,'INSERT',1,'APPLIED')
      ON CONFLICT (id) DO NOTHING;
      LOCK TABLE ONLY demo IN SHARE ROW EXCLUSIVE MODE NOWAIT;
      INSERT INTO demo(note,flag) VALUES('synthetic',false);
      INSERT INTO strictid(note) VALUES('synthetic');
      UPDATE demo SET note='revised' WHERE id=1;
      SELECT id, xmin, ctid FROM demo;
      DELETE FROM demo WHERE id=1;
      COMMIT;""")
    sql(main, "SET ROLE sql_rw_user; UPDATE demo SET id=2", "permission denied")
    sql(main, "SET ROLE sql_rw_user; DELETE FROM ql_console.receipt", "permission denied")
    sql(main, "SET ROLE sql_rw_user; UPDATE ql_console.instance SET generation=2", "permission denied")
    sql(main, "SET ROLE sql_rw_user; TRUNCATE demo", "permission denied")
    sql(main, "SET ROLE sql_rw_user; SELECT setval('demo_id_seq', 3)", "permission denied")
    sql(main, "GRANT SELECT ON app_user TO sql_ro_user")
    sql(main, script(), "ACL mismatch")
    sql(main, "REVOKE SELECT ON app_user FROM sql_ro_user; REVOKE UPDATE(note) ON demo FROM sql_rw_user")
    sql(main, script(), "ACL mismatch")
    print("PASS serial, identity, version columns, lock, DML, receipt, witness and ACL drift", flush=True)
    sql(empty, "REVOKE ALL ON DATABASE quantlab_mcp FROM PUBLIC")
    review[empty] = [json.loads(s) for s in sql(empty, gen(empty, "plan", None).removesuffix("ROLLBACK;\n"))]
    require(len(review[empty]) == 1 and review[empty][0]["publicDatabase"] == [], "empty DB snapshot")
    sql(empty, gen(empty, "grant", None))
    sql(empty, gen(empty, "verify", None))
    sql(ctl, "CREATE TABLE ql_console.unrelated(id serial)")
    sql(ctl, gen(ctl, "grant", None), "PUBLIC")
    sql(ctl, "REVOKE TEMP ON DATABASE ql_console_control FROM PUBLIC")
    sql(ctl, gen(ctl, "grant", None), "PUBLIC")
    sql(ctl, "REVOKE CONNECT ON DATABASE ql_console_control FROM PUBLIC")
    sql(ctl, gen(ctl, "grant", None))
    sql(ctl, gen(ctl, "verify", None))
    sql(ctl, "GRANT CONNECT ON DATABASE ql_console_control TO PUBLIC")
    sql(ctl, gen(ctl, "verify", None), "PUBLIC")
    sql(ctl, "REVOKE CONNECT ON DATABASE ql_console_control FROM PUBLIC")
    sql(ctl, "SET ROLE sql_ctl; CREATE TEMP TABLE forbidden(n int)", "permission denied")
    sql(ctl, """SET ROLE sql_ctl;
        INSERT INTO ql_console.event(id,actor,target,policy,schema_name,table_name,action,state,grants,request_id)
        VALUES(gen_random_uuid(),'1','synthetic','v1','public','demo','UPDATE','COMMITTED','{}',gen_random_uuid())""")
    for statement in ("UPDATE ql_console.event SET state='FAILED'", "SELECT * FROM ql_console.unrelated",
                      "SELECT nextval('ql_console.unrelated_id_seq')"):
        sql(ctl, "SET ROLE sql_ctl; " + statement, "permission denied")
    print("PASS empty read-only target and restricted control grants", flush=True)
    console_barrier(qa, migrations.parent, dsn)


GO_TEST = r'''package console

import "testing"

func TestDirectPublicTemporaryBoundary(t *testing.T) {
    l := directLab(t)
    session := l.open()
    target := l.s.targets["demo"]
    for _, role := range []string{target.reader, target.writer} {
        var allowed bool
        err := l.db.QueryRow("SELECT has_database_privilege($1::name,current_database(),'TEMP')", role).Scan(&allowed)
        if err != nil || !allowed {
            t.Fatal("fixture must have default database TEMP")
        }
    }
    l.api("query", session, SQL("SELECT id FROM public.demo_note"), 200)
    for _, statement := range []string{
        "CREATE TEMP TABLE shadow(id int)",
        "CREATE TEMPORARY TABLE shadow AS SELECT id FROM public.demo_note",
        "SELECT id INTO TEMP shadow FROM public.demo_note",
        "SELECT id INTO pg_temp.shadow FROM public.demo_note",
        "SELECT id INTO shadow FROM public.demo_note",
        "SELECT id FROM pg_temp.demo_note",
        "SELECT id FROM pg_temp_1.demo_note",
        "INSERT INTO pg_temp.demo_note(id,note) VALUES (11,'x')",
        "UPDATE pg_temp.demo_note SET note='x' WHERE id=42",
        "DELETE FROM pg_temp.demo_note WHERE id=42",
    } {
        for _, endpoint := range []string{"query", "preview"} {
            directDenied(t, l, session, endpoint, statement)
        }
    }
    var count int
    if err := l.db.QueryRow("SELECT count(*) FROM pg_class WHERE relname='shadow'").Scan(&count); err != nil || count != 0 {
        t.Fatal("side effect of rejected statement")
    }
    l.api("query", session, SQL("SELECT id FROM public.demo_note"), 200)
    if l.value() != "待核对" {
        t.Fatal("unexpected mutation")
    }
}
'''


def console_barrier(qa, module, dsn):
    require(module.parent.parent.parent == qa and module.resolve() == module, "wrong export")
    target = module / "internal/console/direct_public_temporary_test.go"
    require(not target.exists(), "would shadow a source file")
    with tempfile.TemporaryDirectory(dir=qa / "native-db", prefix="boundary-") as temp:
        source, overlay = Path(temp) / target.name, Path(temp) / "overlay.json"
        source.write_text(GO_TEST)
        overlay.write_text(json.dumps({"Replace": {str(target): str(source)}}))
        env = dict(os.environ, QL_SQL_TEST_DSN=dsn, GOTOOLCHAIN="local", GOPROXY="off",
                   GOFLAGS="", GOWORK="off", CGO_ENABLED="1")
        run = subprocess.run(["go", "test", "-count=1", "-v", "-overlay=" + str(overlay),
                              "./internal/console", "-run", "^TestDirectPublicTemporaryBoundary$"],
                             cwd=module, env=env, timeout=90, text=True, capture_output=True)
        require(run.returncode == 0 and "--- PASS: TestDirectPublicTemporaryBoundary" in run.stdout,
                (run.stdout + run.stderr).replace(dsn, "***").replace(urlsplit(dsn).password, "***")[-1200:])
        print("PASS real direct console rejects 10 TEMP / SELECT INTO / pg_temp statements on query and preview")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("qa", type=Path)
    args = parser.parse_args()
    os.umask(0o077)
    qa = args.qa.resolve(strict=True)
    require(not (qa / "logs/pressure.started").exists() or (qa / "logs/pressure.ok").exists(),
            "do not overlap D8")
    for key in list(os.environ):
        if key.startswith("PG"):
            os.environ.pop(key)
    os.environ["QA"] = str(qa)
    new_database = runpy.run_path(str(HERE / "native-suite.py"))["database"]
    with new_database("postgres:16-alpine") as (_, dsn):
        exercise(qa, dsn)
