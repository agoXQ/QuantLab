#!/usr/bin/env python3
"""Reproduce the old transaction abort, then exercise the narrower ACL on isolated native PG16."""
import argparse
import json
import os
from pathlib import Path
import runpy
import tempfile

HERE = Path(__file__).resolve().parent
p = runpy.run_path(str(HERE / "prepare-roles.py"))
r = runpy.run_path(str(HERE / "restrict-replay.py"))
g, db = p["g"], r["DB"]


def check(ok, message):
    if not ok:
        raise RuntimeError(message)


def exercise(native_qa, qa, dsn):
    client = runpy.run_path(str(HERE / "direct-grants-test.py"))["Local"](native_qa, dsn)
    lib = client.pq

    def sql(name, query, reject=None):
        check(name in (*g.DBS, g.CONTROL, "postgres"), "unexpected test database")
        conn = lib.PQconnectdb(dsn.replace("/ql_test?", "/" + name + "?").encode())
        check(conn, "private connection")
        try:
            check(lib.PQstatus(conn) == 0, "fixture unavailable")
            result = lib.PQexec(conn, query.encode())
            check(result, "fixture query")
            try:
                err = lib.PQresultErrorMessage(result).decode()
                if reject:
                    check(lib.PQresultStatus(result) == 7 and reject in err, "expected " + reject + ": " + err)
                    return
                check(lib.PQresultStatus(result) in (1, 2), err)
                return [lib.PQgetvalue(result, i, 0).decode() for i in range(lib.PQntuples(result))]
            finally:
                lib.PQclear(result)
        finally:
            lib.PQfinish(conn)

    for name in g.DBS:
        sql("postgres", f"CREATE DATABASE {name} TEMPLATE template0")
    sql(db, """CREATE SCHEMA replay_pack;
      CREATE TABLE replay_pack.bars(id int PRIMARY KEY, note text);
      CREATE TABLE replay_pack.levels(id int PRIMARY KEY, note text);
      CREATE TABLE replay_pack.ready(id int, note text);
      CREATE FUNCTION replay_pack.expire() RETURNS int LANGUAGE sql SECURITY DEFINER AS 'SELECT 1';
      CREATE FUNCTION replay_pack.expire_levels() RETURNS int LANGUAGE sql SECURITY DEFINER AS 'SELECT 1';
      CREATE SCHEMA feed;
      CREATE TABLE feed.norm(id bigserial PRIMARY KEY, note text);
      CREATE TABLE public.ordinary(id int PRIMARY KEY, note text);
      CREATE TABLE public.token_store(id int PRIMARY KEY);
      INSERT INTO feed.norm(note) VALUES ('retained')""")
    check(sql(db, """SELECT count(*) FROM pg_proc WHERE pronamespace='replay_pack'::regnamespace
       AND prosecdef AND proacl IS NULL""") == ["2"], "expected implicit PUBLIC EXECUTE")
    plans = {name: [json.loads(line) for line in sql(name, g.generate(name).removesuffix("ROLLBACK;\n"))]
             for name in g.DBS}
    system, = sql("postgres", "SELECT system_identifier FROM pg_control_system()")
    with tempfile.TemporaryDirectory(dir=native_qa / "native-db", prefix="replay-test-") as tmp:
        obj = p["Bundle"](plans, system)
        obj.save(Path(tmp) / "sql")
        for phase, name, label, statement in obj.sql:
            if phase in ("preflight", "initial") and name != db:
                for part in statement.split(p["STANDALONE"]):
                    sql(name, part)
        original = {i: obj.sql[i-1][-1] for i in r["SCRIPTS"]}
        changed = {i: r["derive"](i, body) for i, body in original.items()}
        if "unsafe inherited PUBLIC rights" not in original[23]:
            raise RuntimeError("missing historical policy")
        def pristine():
            check(sql(db, """SELECT to_regnamespace('ql_console') IS NULL AND
             NOT EXISTS (SELECT FROM pg_roles r WHERE r.rolname IN ('sql_ro_market_data','sql_rw_market_data')
               AND (has_schema_privilege(r.oid,'replay_pack','USAGE') OR has_schema_privilege(r.oid,'feed','USAGE')
                    OR has_any_column_privilege(r.oid,'public.ordinary','SELECT')))""") == ["t"],
                  "partial transaction leaked")
        for role in ("sql_ro_market_data", "sql_rw_market_data"):
            check(sql(db, f"SELECT has_function_privilege('{role}','replay_pack.expire()','EXECUTE')"
                      f" AND NOT has_schema_privilege('{role}','replay_pack','USAGE')") == ["t"],
                  "definer must be hidden before usage")
        sql(db, original[23], "unsafe inherited PUBLIC rights")
        pristine()
        print("PASS original #23 fails at existing PUBLIC guard and rolls back all changes")
        sql(db, """CREATE FUNCTION feed.elevated() RETURNS int LANGUAGE sql SECURITY DEFINER AS 'SELECT 1'""")
        sql(db, changed[23], "future schema exposes a security definer")
        pristine()
        sql(db, "REVOKE EXECUTE ON FUNCTION feed.elevated() FROM PUBLIC")
        sql(db, "GRANT USAGE ON SCHEMA replay_pack TO PUBLIC")
        sql(db, changed[23], "unexpected replay_pack access")
        sql(db, "REVOKE USAGE ON SCHEMA replay_pack FROM PUBLIC")
        pristine()
        print("PASS prospective USAGE with implicit EXECUTE and inherited excluded access blocked")
        sql(db, changed[23])
        sql(db, changed[24])
        for role in ("sql_ro_market_data", "sql_rw_market_data"):
            check(sql(db, f"""SELECT NOT has_schema_privilege('{role}','replay_pack','USAGE')
              AND NOT EXISTS (SELECT FROM pg_class WHERE relnamespace='replay_pack'::regnamespace AND relkind='r'
              AND (has_any_column_privilege('{role}',oid,'SELECT,INSERT,UPDATE')
                   OR has_table_privilege('{role}',oid,'DELETE')))""") == ["t"], "excluded ACL")
            for action in ("SELECT replay_pack.expire()", "SELECT replay_pack.expire_levels()",
                           "SELECT * FROM replay_pack.bars", "DELETE FROM replay_pack.levels", "SELECT * FROM replay_pack.ready",
                           "SELECT * FROM public.token_store"):
                sql(db, f"SET ROLE {role}; " + action, "permission denied")
            check(sql(db, f"SET ROLE {role}; SELECT note FROM feed.norm") == ["retained"], "ordinary read")
        sql(db, """BEGIN; SET LOCAL ROLE sql_rw_market_data;
          INSERT INTO feed.norm(note) VALUES('ok'); UPDATE feed.norm SET note='new' WHERE id=1;
          DELETE FROM feed.norm WHERE id=1; ROLLBACK;""")
        sql(db, "GRANT USAGE ON SCHEMA replay_pack TO sql_ro_market_data")
        sql(db, changed[24], "unexpected replay_pack access")
        sql(db, changed[45], "unexpected replay_pack access")
        sql(db, "REVOKE USAGE ON SCHEMA replay_pack FROM sql_ro_market_data")
        sql(db, "GRANT EXECUTE ON FUNCTION feed.elevated() TO PUBLIC")
        sql(db, changed[24], "unsafe inherited PUBLIC rights")
        sql(db, "REVOKE EXECUTE ON FUNCTION feed.elevated() FROM PUBLIC")
        print("PASS #23 and #24 preserve ordinary DML, no excluded privileges, inherited definer drift rejected")
        sql(db, changed[24])
        sql(db, changed[45])
        sql(db, "SET ROLE sql_ro_market_data; SELECT * FROM feed.norm", "permission denied")
        sql(db, "SET ROLE sql_rw_market_data; DELETE FROM public.ordinary", "permission denied")
        check(sql(db, "SELECT note FROM feed.norm") == ["retained"], "business data changed")
        print("PASS #45 revokes only the reduced grants, synthetic business data retained")
    release = qa / "release"
    derived = r["bundle"](qa)
    old = json.loads((release / "roles/manifest.json").read_bytes())
    new = json.loads(derived["manifest.json"])
    check({k:v for k,v in old.items() if k!="entries"} == {k:v for k,v in new.items() if k!="entries"},
          "manifest identity")
    check(derived["plan.json"] == (release/"plan.json").read_bytes(), "snapshot replaced")
    for i, entry in enumerate(old["entries"], 1):
        name = entry["file"]
        before = (release / "roles" / name).read_bytes()
        after = derived[name]
        check((before != after) == (i in r["SCRIPTS"]), "wrong changed files")
        check(new["entries"][i-1] == dict(entry,sha256=r["sha"](after)), "manifest hash")
    print("PASS pinned QA manifest, primary, role marker and full plan unchanged; only #23 #24 #45 differ")


if __name__ == "__main__":
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("native_qa", type=Path)
    ap.add_argument("qa", type=Path)
    args = ap.parse_args()
    os.umask(0o077)
    for key in list(os.environ):
        if key.startswith("PG"):
            del os.environ[key]
    native = args.native_qa.resolve(strict=True)
    os.environ["QA"] = str(native)
    db_factory = runpy.run_path(str(HERE / "native-suite.py"))["database"]
    with db_factory("postgres:16-alpine") as (_, uri):
        exercise(native, args.qa.resolve(strict=True), uri)
