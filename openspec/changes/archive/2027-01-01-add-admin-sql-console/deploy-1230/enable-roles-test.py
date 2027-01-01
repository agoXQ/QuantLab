#!/usr/bin/env python3
"""Private disposable PG16 data only. No production entry point, Docker or network outside the fixture."""
import argparse
import contextlib
import hashlib
import json
import os
from pathlib import Path
import re
import runpy
import tempfile
from types import SimpleNamespace
from urllib.parse import urlsplit

HERE = Path(__file__).resolve().parent
test = runpy.run_path(str(HERE / "prepare-roles-test.py"))
p, g = test["p"], test["g"]
enable = runpy.run_path(str(HERE / "enable-roles.py"))
b = enable["load"]("backup-console.py")
t = enable["load"]("backup-targets.py", base=b)
C, D = g.CONTROL, "quantlab_strategy"
BATCH = "sql-b95e7d9-dd67624-01"


def check(ok):
    if not ok:
        raise ValueError("synthetic assertion failed")


def refused(function):
    try:
        function()
    except (ValueError, OSError, RuntimeError, b.Refused):
        return
    raise RuntimeError("unexpected acceptance")


class SourceFixture(test["ExportFixture"]):
    @staticmethod
    def read_package():
        commit, _, scripts = test["ExportFixture"].read_package()
        return commit, b.stable_digest(["synthetic", scripts]), scripts


def backup_cases(manifest, plans, selected):
    """Check failure decisions with synthetic metadata only. No pg_dump or filesystem backup."""
    status = dict(closed=True, primary=True, server="160016", start="fixed", roles=sorted(manifest["roles"]),
                  system=manifest["system"])
    index = b.enc(dict(status=status, plans=manifest["plan"], batch="targets-" + BATCH))
    base = SimpleNamespace(read_file=lambda path, **kw: ((b"fixture" if path.name == "index.enc" else b"auth"), None),
                           cipher=lambda *a, **kw: index, match_state=b.match_state)
    stub = SimpleNamespace(base=base, CONTROL=C, STATUS="state", MAX_INDEX=1024, mac=lambda *a: b"auth",
                           location=lambda batch: (Path("unused"), None), verify=lambda *a: dict(verified=True),
                           scan=lambda selected: (status, 0), query=lambda db, q: [status if q=="state" else True])
    def read():
        enable["readback"](stub, "read", BATCH, plans, manifest, selected)
    read()
    stub.verify = lambda *a: dict(verified=False)
    refused(read)
    stub.verify = lambda *a: dict(verified=True)
    stub.query = lambda db, q: [dict(status, start="restarted")]
    refused(read)
    stub.query = lambda db, q: [status if q=="state" else False]
    refused(read)
    stub.mac = lambda *a: b"changed"
    refused(read)
    print("PASS synthetic backup guards: incomplete, restart, TLS drift and changed authenticator")


def exercise(qa, dsn, fixture):
    local = runpy.run_path(str(HERE / "direct-grants-test.py"))["Local"](qa, dsn)
    lib = local.pq

    @contextlib.contextmanager
    def connect(uri):
        parsed = urlsplit(uri)
        check(parsed.hostname == "127.0.0.1" and parsed.port == urlsplit(dsn).port)
        handle = lib.PQconnectdb(uri.encode())
        check(handle)
        try:
            yield handle
        finally:
            lib.PQfinish(handle)

    def sql(db, stmt):
        check(db in ("postgres", C, *g.DBS))
        with connect(dsn.replace("/ql_test?", "/" + db + "?")) as conn:
            check(lib.PQstatus(conn) == 0)
            result = lib.PQexec(conn, stmt.encode())
            check(result)
            try:
                if lib.PQresultStatus(result) not in (1, 2):
                    # Never include the statement, stored verifier or DSN in a failure.
                    raise RuntimeError("private SQL rejected")
                return [lib.PQgetvalue(result, i, 0).decode() for i in range(lib.PQntuples(result))]
            finally:
                lib.PQclear(result)

    for db in g.DBS:
        sql("postgres", f"CREATE DATABASE {db} TEMPLATE template0")
    sql(D, "CREATE TABLE sample(id bigserial PRIMARY KEY, note text)")
    plans = {db: [json.loads(x) for x in sql(db, g.generate(db).removesuffix("ROLLBACK;\n"))] for db in g.DBS}
    system, = sql("postgres", "SELECT system_identifier FROM pg_control_system()")
    with tempfile.TemporaryDirectory(dir=qa / "native-db", prefix="login-test-") as td:
        bundle = fixture(plans, system)
        manifest = bundle.save(Path(td) / "sql")
        print("Testing", bundle.commit, "package" if fixture is p["Bundle"] else "source exports only", flush=True)
        for phase, db, label, stmt in bundle.sql:
            if phase in ("preflight", "initial", "verify"):
                for query in stmt.split(p["STANDALONE"]):
                    sql(db, query)
        reads, writes, selected = enable["scope"](t, plans, manifest, BATCH)
        check(len(reads) == 12 and writes == {"sql_rw_strategy": D})
        refused(lambda: enable["scope"](t, plans, dict(manifest, admins=["2"]), BATCH))
        refused(lambda: enable["scope"](t, plans, dict(manifest, roleMarker="wrong"), BATCH))
        refused(lambda: enable["scope"](t, plans, dict(manifest, webCommit="0"*40), BATCH))
        backup_cases(manifest, plans, selected)
        root = Path(td) / "secrets"
        root.mkdir(mode=0o700)
        owner = (os.getuid(), os.getgid())
        (root / "ca.pem").write_bytes(b"-----BEGIN CERTIFICATE----- synthetic")
        (root / "hmac").write_bytes(hashlib.sha256(b"fixture-key").hexdigest().encode())
        # On macOS a new temporary directory can inherit /private/tmp's group.
        for path in (root, root / "ca.pem", root / "hmac"):
            os.chown(path, *owner)
        statements = []
        calls = []
        def send(query):
            statements.append(query)
            sql(C, query)
        def locks():
            calls.append(True)
        def run(action, guard=locks):
            return enable["phase"](action, manifest, reads, writes, root, owner, send, guard)

        def identity(role, db, enabled):
            raw = (root / role).read_text()
            u = urlsplit(raw)
            check(u.username == role and re.fullmatch("[a-f0-9]{64}", u.password))
            check(enable["url"](role, db, u.password) == raw.encode())
            check(all(u.password not in stmt and "postgres://" not in stmt for stmt in statements))
            check((root / role).stat().st_mode & 0o777 == 0o600)
            endpoint = f"postgres://{role}:{u.password}@127.0.0.1:{urlsplit(dsn).port}/{db}?sslmode=disable"
            with connect(endpoint) as conn:
                check((lib.PQstatus(conn) == 0) == enabled)

        def live():
            return set(sql(C, "SELECT rolname FROM pg_roles WHERE rolcanlogin AND rolname LIKE 'sql_%'"))
        refused(lambda: run("write"))
        refused(lambda: run("read", lambda: check(False)))
        root.chmod(0o755)
        refused(lambda: run("read"))
        root.chmod(0o700)
        unsafe = root / "sql_ctl"
        unsafe.symlink_to(root / "hmac")
        refused(lambda: run("read"))
        unsafe.unlink()
        check(not live() and len(list(root.iterdir())) == 2)
        check(run("read") == 12 and live() == set(reads))
        prior = {role: (root / role).read_bytes() for role in reads}
        for role, db in reads.items():
            identity(role, db, True)
        refused(lambda: run("read"))
        check(all(not (root / role).exists() for role in writes))
        print("PASS 12 read/control SCRAM logins, gate and symlink failures, replay denied, no writer files")
        check(run("write") == 1 and live() == set(reads) | set(writes))
        check(all((root / role).read_bytes() == data for role, data in prior.items()))
        for role, db in writes.items():
            identity(role, db, True)
        refused(lambda: run("write"))
        check(len(set((root / role).read_bytes().split(b":")[2].split(b"@")[0]
                      for role in [*reads, *writes])) == 13)
        print("PASS writer-only activation, unchanged reader files, private file modes, no raw passwords in SQL")
        sql(C, """INSERT INTO ql_console.intent(id,actor,session_hash,policy,target,generation,schema_name,
         table_name,relation_oid,action,expected,grants,request_hash,snapshot_hash,confirmation_hash,state,expires_at)
         VALUES(gen_random_uuid(),'1','x','p','synthetic',1,'public','sample',1,'UPDATE',1,'{}','a','b','c',
         'UNKNOWN',now())""")
        refused(lambda: run("freeze"))
        check(live() == set(reads) | set(writes))
        sql(C, "UPDATE ql_console.intent SET state='NOT_COMMITTED' WHERE state='UNKNOWN'")
        check(run("freeze") == 0 and not live() and len(calls) > 20)
        for role, db in {**reads, **writes}.items():
            identity(role, db, False)
        refused(lambda: run("read"))
        print("PASS pending operation blocks freeze, all 13 logins disabled, files preserved and no retry")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("qa", type=Path)
    parser.add_argument("--sources-only", action="store_true")
    args = parser.parse_args()
    os.umask(0o077)
    qa = args.qa.resolve(strict=True)
    for key in list(os.environ):
        if key.startswith("PG"):
            os.environ.pop(key)
    os.environ["QA"] = str(qa)
    new_database = runpy.run_path(str(HERE / "native-suite.py"))["database"]
    with new_database("postgres:16-alpine") as (_, uri):
        exercise(qa, uri, SourceFixture if args.sources_only else p["Bundle"])
