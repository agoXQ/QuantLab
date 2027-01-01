#!/usr/bin/env python3
"""Run the generated SQL against a new, private native-suite fixture only."""
import argparse
import json
import os
from pathlib import Path
import runpy
import tempfile

HERE = Path(__file__).resolve().parent
p = runpy.run_path(str(HERE / "prepare-roles.py"))
g = p["g"]
C, D = g.CONTROL, "quantlab_strategy"


class ExportFixture(p["Bundle"]):
    """Test only, while packaging runs separately. No release archive is produced."""

    @staticmethod
    def read_package():
        be = json.loads((HERE / "market-exports.json").read_bytes())["QuantLab"]
        records = json.loads((HERE / "market-candidates.json").read_bytes())
        reviewed, = [r for r in records if r["binding"]["repo"] == "QuantLab"]
        g.require(all(be[k] == reviewed[k] for k in ("commit", "digest", "tree")), "wrong source")
        scripts = {}
        for path in ("app/sqlconsole/migrations/control.sql", "app/sqlconsole/migrations/target.sql",
                     "deploy/production/sql-console/role-policy.sql"):
            raw = (Path(be["test"]) / path).read_bytes()
            g.require(raw == (Path(be["build"]) / path).read_bytes()
                      == (Path(reviewed["binding"]["path"]) / path).read_bytes(), "source drift")
            scripts[Path(path).stem] = raw.decode()
        return be["commit"], "NO_ARCHIVE_TEST_ONLY", scripts


def exercise(qa, dsn, bundle):
    # Local checks the URI, accepts only a newly returned native-suite DSN
    # and supplies the libpq 16.16 signatures. We test all 11 distinct DBs.
    client = runpy.run_path(str(HERE / "direct-grants-test.py"))["Local"](qa, dsn)
    lib = client.pq

    def sql(db, stmt, reject=None):
        g.require(db in ("postgres", C, *g.DBS), "unexpected test DB")
        conn = lib.PQconnectdb(dsn.replace("/ql_test?", "/" + db + "?").encode())
        g.require(conn, "fixture unavailable")
        try:
            g.require(lib.PQstatus(conn) == 0, "fixture connection error")
            result = lib.PQexec(conn, stmt.encode())
            g.require(result, "fixture query unavailable")
            try:
                err = lib.PQresultErrorMessage(result).decode()
                if reject:
                    g.require(lib.PQresultStatus(result) == 7 and reject in err, f"expected {reject}: {err}")
                    return
                g.require(lib.PQresultStatus(result) in (1, 2), err)
                return [lib.PQgetvalue(result, i, 0).decode() for i in range(lib.PQntuples(result))]
            finally:
                lib.PQclear(result)
        finally:
            lib.PQfinish(conn)

    for db in g.DBS:
        sql("postgres", f"CREATE DATABASE {db} TEMPLATE template0")
    sql(D, """CREATE TABLE sample(id bigserial PRIMARY KEY, note text NOT NULL);
      INSERT INTO sample(note) VALUES('kept');
      CREATE TABLE private_key_store(id int PRIMARY KEY);
      CREATE TABLE temp_guard(id int PRIMARY KEY, token text)""")
    sql("quantlab_user", "CREATE TABLE display_only(id int PRIMARY KEY, measure float8)")
    plans = {}
    for db in g.DBS:
        report, = sql(db, p["probe"](db).removesuffix("ROLLBACK;\n"))
        info = json.loads(report)
        g.require(info["database"] == db and info["primary"] and not info["schemaExists"]
                  and not info["reservedRoles"] and not info["controlExists"], "unexpected initial state")
        plans[db] = [json.loads(s) for s in sql(db, g.generate(db).removesuffix("ROLLBACK;\n"))]
    system = info["system"]
    print("PASS new PG 16.16 fixture, 11 inventory probes and 11 plans", flush=True)
    with tempfile.TemporaryDirectory(dir=qa / "native-db", prefix="role-bundle-") as temp:
        root = Path(temp) / "sql"
        b = bundle(plans, system)
        print("Testing", b.commit, b.archive, flush=True)
        files = b.save(root)
        g.require(files["writable"] == [D] and len(files["roles"]) == 13, "unexpected role scope")
        for entry in files["entries"]:
            data = (root / entry["file"]).read_bytes()
            g.require(entry["sha256"] == p["sha"](data), "SQL digest mismatch")
        for phase, db, label, stmt in b.sql:
            if phase == "preflight" and db == D:
                sql(db, stmt.replace(system, str(int(system) + 1)), "wrong primary")
                sql(db, "GRANT SELECT ON private_key_store TO PUBLIC")
                sql(db, stmt, "PUBLIC exposure")
                sql(db, "REVOKE SELECT ON private_key_store FROM PUBLIC")
                sql(db, "ALTER TABLE sample ADD COLUMN other integer")
                sql(db, stmt, "reviewed catalog")
                # ALTER leaves a dropped-column marker. Use a new reviewed snapshot.
                sql(db, "ALTER TABLE sample DROP COLUMN other")
                plans[D] = [json.loads(s) for s in sql(db, g.generate(db).removesuffix("ROLLBACK;\n"))]
                break
        b = bundle(plans, system)
        rows = b.generate()
        for phase, db, label, stmt in rows:
            if phase != "preflight":
                continue
            sql(db, stmt)
        print("PASS system and catalog drift rejected before provisioning", flush=True)
        for phase, db, label, stmt in rows:
            if phase != "initial":
                continue
            if label == "create-control":
                guard, create = stmt.split(p["STANDALONE"])
                sql(db, guard)
                sql(db, create)
                g.require(sql(db, "SELECT datallowconn FROM pg_database WHERE datname='ql_console_control'")
                          == ["f"], "new database open before ACL")
                sql(db, guard, "control DB exists")
            elif label == "roles":
                sql(db, stmt)
                sql(db, stmt, "role collision")
            elif db == D:
                sql(db, "GRANT SELECT ON private_key_store TO PUBLIC")
                sql(db, stmt, "PUBLIC")
                g.require(sql(db, "SELECT to_regnamespace('ql_console') IS NULL") == ["t"],
                          "failed grant committed partial migration")
                sql(db, "REVOKE SELECT ON private_key_store FROM PUBLIC")
                sql(db, stmt)
                sql(db, stmt, "schema collision")
            else:
                sql(db, stmt)
        print("PASS role policy, control access, collision guards, migration and ACL atomicity", flush=True)
        for phase, db, label, stmt in rows:
            if phase == "verify":
                sql(db, stmt)
                if db == D:
                    sql(db, "ALTER ROLE sql_ro_strategy SET log_statement='all'")
                    sql(db, stmt, "role scope")
                    sql(db, "ALTER ROLE sql_ro_strategy SET log_statement='none'")
                    sql(db, stmt)
        sql(D, "SET ROLE sql_ro_strategy; SELECT * FROM sample")
        sql(D, "SET ROLE sql_rw_strategy; DELETE FROM private_key_store", "permission denied")
        sql(D, "SET ROLE sql_ro_strategy; SELECT token FROM temp_guard", "permission denied")
        sql(D, "SET ROLE sql_rw_strategy; UPDATE ql_console.instance SET generation=2", "permission denied")
        sql(D, "SET ROLE sql_rw_strategy; SELECT * FROM ql_console.receipt")
        sql(C, "SET ROLE sql_ctl; CREATE TEMP TABLE forbidden(n int)", "permission denied")
        sql(C, "SET ROLE sql_ctl; DELETE FROM ql_console.event", "permission denied")
        print("PASS 12 NOLOGIN verifications, protected columns, control TEMP and receipt protections", flush=True)
        tag = "'00000000-1111-2222-3333-444444444444'"
        sql(C, f"""INSERT INTO ql_console.intent(id,actor,session_hash,policy,target,generation,schema_name,
         table_name,relation_oid,action,expected,grants,request_hash,snapshot_hash,confirmation_hash,state,expires_at)
         VALUES({tag},'1','x','p','synthetic',1,'public','sample',1,'UPDATE',1,'{{}}','a','b','c','UNKNOWN',now())""")
        sql(D, f"""INSERT INTO ql_console.receipt(id,actor,target,generation,schema_name,table_name,relation_oid,
         action,expected,state) VALUES({tag},'1','synthetic',1,'public','sample',1,'UPDATE',1,'CLOSED')""")
        for phase, db, label, stmt in rows:
            if phase != "revoke":
                continue
            if label == "drain":
                sql(db, stmt, "pending operations")
                sql(db, "UPDATE ql_console.intent SET state='NOT_COMMITTED' WHERE state='UNKNOWN'")
            sql(db, stmt)
        sql(D, "SET ROLE sql_ro_strategy; SELECT * FROM sample", "permission denied")
        sql(D, "SET ROLE sql_rw_strategy; DELETE FROM sample", "permission denied")
        sql(C, "SET ROLE sql_ctl; SELECT * FROM ql_console.event", "permission denied")
        g.require(sql(D, "SELECT note FROM sample") == ["kept"]
                  and sql(D, "SELECT state FROM ql_console.receipt") == ["CLOSED"]
                  and sql(C, "SELECT state FROM ql_console.intent") == ["NOT_COMMITTED"],
                  "rollback destroyed retained data")
        for db in g.DBS:
            g.require(sql(db, g.PUBLIC_DB) == ["{CONNECT,TEMPORARY}"], "business database PUBLIC drift")
        print("PASS pending operation blocks revocation, 12 ACLs revoked, data and independent evidence retained")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("qa", type=Path)
    parser.add_argument("--sources-only", action="store_true",
                        help="test matching market source exports before packaging; not an artifact verification")
    args = parser.parse_args()
    os.umask(0o077)
    qa = args.qa.resolve(strict=True)
    for key in list(os.environ):
        if key.startswith("PG"):
            os.environ.pop(key)
    os.environ["QA"] = str(qa)
    new_database = runpy.run_path(str(HERE / "native-suite.py"))["database"]
    with new_database("postgres:16-alpine") as (_, dsn):
        exercise(qa, dsn, ExportFixture if args.sources_only else p["Bundle"])
