#!/usr/bin/env python3
"""First-enable recovery set. Requires backup-console.py beside this program.

Feed the reviewed direct-grants.py plans on stdin as {all 11 db names: [rows]}.
The parent verifies D9 structure pins, the disabled gateway/executor, production
baseline, workload, approvals and the three exclusive locks. Run before LOGIN.
  create targets-sql-<backend>-<web>-NN --lock-fds FD1 FD2 FD3
  verify targets-sql-<backend>-<web>-NN
Use a separately provisioned <batch>.key, with the backup-console.py key format.
One PG16 custom dump per database. Each business dump includes its own receipt
and instance in the same snapshot. There is no cluster-wide atomic snapshot.
Sequence values are not transactional. Recheck their high-water marks and
schema dependencies separately if a future restore is explicitly approved.
No SQL is replayed. No recovery, access changes or service controls are provided.
"""
import argparse
import datetime
import hmac
import importlib.util
import json
import os
from pathlib import Path
import re
import resource
import socket
import subprocess
import sys

if "base" not in globals():
    spec = importlib.util.spec_from_file_location("backup_console", Path(__file__).with_name("backup-console.py"))
    base = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(base)

require = base.require
CONTROL = "ql_console_control"
CONTROL_TABLES = ("event", "intent", "policy_epoch", "workspace")
RECEIPTS = ("instance", "receipt")
BLOCK = 48 * 1024**2
RESERVE = 4 * 1024**3
MAX_INDEX = 8 * 1024**2
TAG = b"sql-targets-v1\0"
HIDDEN = re.compile("password|passwd|credential|token|secret|api_key|private_key|audit|permission|"
                    "account|app_user|ql_console|information_schema|auth|session|user_role|^pg_|^_timescaledb_")
DENY = {"mcp.clients", "mcp.codes", "mcp.grants", "mcp.compute_limits", "public.backtest_evidence_access"}


def excluded(db, row):
    return db == "quantlab_market_data" and row.get("schema") == "replay_pack"


def approved(plans):
    require(isinstance(plans, dict) and set(plans) == set(base.DBS), "incomplete approved databases")
    require(base.stable_digest(plans)=="bab26036ccabc69a0ddec817ad1b913d66d5fdebf438d0ca3035da565b9ad8d5", "unexpected discovery")
    scope = {}
    for db, rows in plans.items():
        require(isinstance(rows, list), "bad plan")
        for row in rows:
            require(row["database"] == db and type(row["delete"]) is bool, "invalid database plan")
            if excluded(db, row):
                continue
            if not row["delete"]:
                require(not (row.get("insert") or row.get("update")), "unreviewed partial write")
                continue
            name = row["schema"] + "." + row["table"]
            require(name not in DENY and row["select"] and type(row["oid"]) is int and row["oid"] > 0
                    and re.fullmatch("[0-9a-f]{64}", row["version"]), "unverified write target")
            for col in [row["schema"], row["table"], *row["select"]]:
                require(re.fullmatch("[a-z_][a-z0-9_]{0,62}", col) and not HIDDEN.search(col),
                        "protected object")
            target = scope.setdefault(db, {})
            require(name not in target, "duplicate write target")
            rights = {k: sorted(row[k] or []) for k in ("select", "insert", "update")}
            require(set(rights["insert"] + rights["update"]) <= set(rights["select"]), "write-only column")
            target[name] = dict(rights, oid=row["oid"], role="sql_rw_" + db[9:], delete=True, safe=True)
    require(sum(map(len,scope.values()))==38, "wrong restricted write scope")
    return scope


def query(db, sql):
    require(db in (*base.DBS, CONTROL), "unexpected database")
    stmt = "BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY; SET LOCAL search_path=pg_catalog;\n"
    raw = base.docker("exec", "-i", "-e", "PGOPTIONS=-c default_transaction_read_only=on "
                      "-c statement_timeout=5000 -c lock_timeout=250", base.PG,
                      "psql", "-XAtqw", "-U", "quantlab", "-v", "ON_ERROR_STOP=1", "-d", db,
                      data=(stmt + sql + ";\nROLLBACK;\n").encode())
    return [json.loads(line) for line in raw.splitlines()]


STATUS = """
SELECT json_build_object(
 'primary',NOT pg_is_in_recovery(),'server',current_setting('server_version_num'),
 'system',(SELECT system_identifier::text FROM pg_control_system()),'start',pg_postmaster_start_time(),
 'roles',array_agg(rolname::text ORDER BY rolname::text COLLATE "C"),
 'closed',bool_and(NOT (rolcanlogin OR rolsuper OR rolreplication OR rolcreaterole OR rolcreatedb
     OR rolbypassrls OR EXISTS (SELECT FROM pg_auth_members WHERE member=r.oid OR roleid=r.oid)
     OR EXISTS (SELECT FROM pg_stat_activity WHERE usesysid=r.oid)
     OR EXISTS (SELECT FROM pg_prepared_xacts WHERE owner=r.rolname))))
FROM pg_roles r WHERE rolname ~ '^sql_(ro_|rw_|ctl$)'
"""

# Check all effective write grants, including column grants and unexpected cross-database grants.
WRITES = """
SELECT json_build_object('name',n.nspname||'.'||c.relname,'role',r.rolname,'oid',c.oid::bigint,
 'bytes',pg_total_relation_size(c.oid),'delete',has_table_privilege(r.oid,c.oid,'DELETE'),
 'safe',c.relkind='r' AND c.relpersistence='p' AND NOT (c.relhasrules OR c.relhastriggers
     OR c.relispartition OR c.relrowsecurity OR c.relowner=r.oid)
     AND has_schema_privilege(r.oid,n.oid,'USAGE')
     AND NOT has_table_privilege(r.oid,c.oid,'TRUNCATE,TRIGGER')
     AND NOT EXISTS(SELECT FROM pg_inherits WHERE inhparent=c.oid OR inhrelid=c.oid)
     AND EXISTS(SELECT FROM pg_constraint WHERE conrelid=c.oid AND contype='p' AND NOT condeferrable),
 """ + ",\n".join(f"""'{action}',ARRAY(SELECT attname::text FROM pg_attribute
 WHERE attrelid=c.oid AND attnum>0 AND NOT attisdropped
 AND has_column_privilege(r.oid,c.oid,attnum,'{action.upper()}') ORDER BY attname::text COLLATE "C")"""
                   for action in ("select", "insert", "update")) + """
 ) FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace CROSS JOIN pg_roles r
 WHERE c.relkind IN ('r','p','v','f') AND n.nspname !~ '^pg_'
 AND n.nspname NOT IN ('information_schema','ql_console')
 AND r.rolname ~ '^sql_(rw_|ro_|ctl$)' AND (has_table_privilege(r.oid,c.oid,'DELETE')
 OR has_any_column_privilege(r.oid,c.oid,'INSERT,UPDATE'))
 ORDER BY c.oid,r.oid
"""


def scan(scope):
    status, = query(CONTROL, STATUS)
    roles = ["sql_ctl"] + ["sql_ro_" + db[9:] for db in base.DBS] + ["sql_rw_" + db[9:] for db in scope]
    require(status["primary"] and status["closed"] and status["server"] == "160016" and
            status["roles"] == sorted(roles), "unexpected role scope or live connections")
    total = 0
    for db in (CONTROL, *base.DBS):
        expected = CONTROL_TABLES if db == CONTROL else RECEIPTS if db in scope else ()
        sql = """SELECT json_build_object('exists',to_regnamespace('ql_console') IS NOT NULL,
          'tables',ARRAY(SELECT relname::text FROM pg_class WHERE relnamespace=to_regnamespace('ql_console')
          AND relkind IN ('r','p','v','m','f') ORDER BY relname::text COLLATE "C"))"""
        if db == CONTROL:
            sql += ";SELECT to_json(" + " AND ".join(
                "NOT EXISTS (SELECT FROM ql_console." + t + ")" for t in CONTROL_TABLES) + ")"
        elif db in scope:
            sql += """;SELECT to_json(NOT EXISTS (SELECT FROM ql_console.receipt)
              AND (SELECT count(*)=1 AND bool_and(singleton AND generation=1 AND target=current_database())
              FROM ql_console.instance))"""
        meta, *checks = query(db, sql + ";\n" + WRITES)
        require(meta == {"exists": bool(expected), "tables": list(expected)}, "unexpected console schema")
        if expected:
            require(checks.pop(0) is True, "control or receipt state not pristine")
        actual = {}
        for row in checks:
            name = row.pop("name")
            total += int(row.pop("bytes"))
            require(name not in actual, "overlapping write grants")
            actual[name] = row
        require(actual == scope.get(db, {}), "effective grants differ from approved scope")
    return status, total


def selected(scope):
    return {CONTROL: ["ql_console." + t for t in CONTROL_TABLES],
            **{db: sorted([*scope[db], *("ql_console." + t for t in RECEIPTS)]) for db in sorted(scope)}}


def dump_args(db, names):
    require(db in (CONTROL, *base.DBS) and names and
            all(re.fullmatch("[a-z_][a-z0-9_]{0,62}[.][a-z_][a-z0-9_]{0,62}", t) for t in names),
            "unbounded dump")
    return ["-e", "PGOPTIONS=-c default_transaction_read_only=on", base.PG, "pg_dump",
            "--format=custom", "--compress=1", "--lock-wait-timeout=250ms", "--strict-names",
            "-w", "-U", "quantlab", "-d", db, *("--table=" + t for t in names)]


def check_toc(toc, db, names, plan):
    plan = [row for row in plan if not excluded(db, row)]
    expected = [x["schema"] + "." + x["table"] for x in plan if x["delete"]]
    require(sorted(expected) == sorted(n for n in names if not n.startswith("ql_console.")),
            "recovery and grant scopes disagree")
    text = toc.decode()
    for field, value in (("dbname", db), ("Format", "CUSTOM")):
        require(re.search(r"^;\s+" + field + ": " + re.escape(value) + r"\s*$", text, re.M),
                "wrong archive header")
    require(re.search(r"^;\s+Dumped by pg_dump version: 16\.", text, re.M), "wrong pg_dump")
    for kind in ("TABLE", "TABLE DATA"):
        actual = re.findall(r"^\d+; \d+ (\d+) " + kind + r" (\S+) (\S+) \S+\s*$", text, re.M)
        require(sorted(a + "." + b for _, a, b in actual) == sorted(names), "wrong archive table set")
        if kind == "TABLE":
            ids = {a + "." + b: int(oid) for oid, a, b in actual}
            require(all(ids.get(x["schema"] + "." + x["table"]) == x["oid"]
                        for x in plan if x["delete"]), "archive table identity changed")
    sequences = {int(oid): a + "." + b for oid, a, b in re.findall(
        r"^\d+; \d+ (\d+) SEQUENCE (\S+) (\S+) \S+\s*$", text, re.M)}
    values = {a + "." + b for a, b in re.findall(
        r"^\d+; \d+ \d+ SEQUENCE SET (\S+) (\S+) \S+\s*$", text, re.M)}
    require(all(sequences.get(oid) in values for x in plan if x["delete"] for oid in x["sequence"])
            and (db != CONTROL or "ql_console.event_seq_seq" in values), "missing sequence recovery data")
    require(not re.search(r"^\d+; \d+ \d+ (?:BLOB|FOREIGN TABLE|MATERIALIZED VIEW)", text, re.M),
            "unexpected archive object")


def room(path, n):
    st = os.statvfs(path)
    require(0 <= n and st.f_bavail * st.f_frsize > RESERVE + n, "insufficient disk reserve")


def stream(args, reading):
    return subprocess.Popen(["/usr/bin/timeout", "--kill-after=5", "900", "/usr/bin/docker",
                             "--host", "unix:///var/run/docker.sock", "exec", *args],
                            stdin=subprocess.DEVNULL if reading else subprocess.PIPE,
                            stdout=subprocess.PIPE if reading else subprocess.DEVNULL,
                            stderr=subprocess.DEVNULL, env=base.ENV)


def part(dest, db, i):
    require(db in (CONTROL, *base.DBS) and 0 <= i < 4096, "unexpected part")
    return dest / f"{db}-{i:04d}.enc"


def capture(dest, key, db, names):
    pieces = []
    with stream(dump_args(db, names), True) as p:
        try:
            while True:
                plain = p.stdout.read(BLOCK)
                if not plain:
                    break
                room(dest, len(plain) + 1024)
                encrypted = base.cipher(plain, key)
                del plain
                base.write_once(part(dest, db, len(pieces)), encrypted)
                pieces.append(base.sha(encrypted))
                del encrypted
            require(p.wait(timeout=30) == 0 and pieces, "pg_dump failed")
        finally:
            if p.poll() is None:
                p.kill()
    return pieces


def inspect_dump(dest, key, db, names, digests, plan):
    require(isinstance(digests, list) and 0 < len(digests) <= 4096, "empty or oversized dump")
    # No -d, no server connection. Discard the reconstructed SQL stream inside
    # the container after pg_restore has read all custom-format data blocks.
    with stream(["-i", base.PG, "pg_restore", "--exit-on-error", "--file=/dev/null"], False) as p:
        try:
            for i, digest in enumerate(digests):
                raw = base.read_file(part(dest, db, i), private=True, limit=BLOCK + 128)[0]
                require(base.sha(raw) == digest, "damaged archive part")
                plain = base.cipher(raw, key, decrypt=True)
                del raw
                if i == 0:
                    check_toc(base.docker("exec", "-i", base.PG, "pg_restore", "--list",
                                          data=plain), db, names, plan)
                p.stdin.write(plain)
                del plain
            p.stdin.close()
            require(p.wait(timeout=120) == 0, "archive data unreadable")
        finally:
            if p.poll() is None:
                p.kill()


def mac(batch, key, body):
    return hmac.digest(bytes.fromhex(key[64:].decode()), TAG + batch.encode() + b"\0" + body, "sha256")


def location(batch):
    require(batch.startswith("targets-"), "wrong sub-batch")
    base.valid_batch(batch[8:])
    require(sys.platform == "linux" and os.geteuid() == 0 and
            socket.gethostname().split(".")[0] == base.HOST, "wrong host or identity")
    base.directory(base.ROOT)
    base.directory(base.KEYS, private=True)
    key = base.valid_material(base.read_file(base.KEYS / (batch + ".key"), private=True, limit=129)[0])
    require(base.docker("inspect", "--type=container", "-f", "{{.Image}}", base.PG).decode().strip()
            == base.PG_IMAGE, "PG image changed")
    return base.ROOT / batch, key


def readback(dest, key, batch, plans, scope, complete):
    base.directory(dest, private=True)
    body = base.read_file(dest / "index.enc", private=True, limit=MAX_INDEX)[0]
    signature = base.read_file(dest / "auth", private=True, limit=32)[0]
    require(hmac.compare_digest(signature, mac(batch, key, body)), "index authentication failed")
    if complete:
        require(base.read_file(dest / "complete", private=True, limit=64)[0] ==
                base.sha(signature).encode(), "incomplete archive")
    index = json.loads(base.cipher(body, key, decrypt=True))
    wanted = selected(scope)
    require(index["host"] == base.HOST and index["batch"] == batch and
            index["plans"] == base.stable_digest(plans) and index["tables"] == wanted
            and set(index["parts"]) == set(wanted), "wrong archive scope")
    for db, names in wanted.items():
        inspect_dump(dest, key, db, names, index["parts"][db], plans.get(db, []))
    return dict(batch=batch, archive_digest=base.sha(body), databases=len(wanted),
                business_tables=sum(map(len, scope.values())), verified=True,
                snapshot="per-database", restore_performed=False)


def create(batch, plans, fds):
    base.verify_locks(fds)
    scope = approved(plans)
    dest, key = location(batch)
    require(not os.path.lexists(dest), "batch exists")
    before, size = scan(scope)
    room(base.ROOT, size + size // 4 + 512 * 1024**2)
    dest.mkdir(mode=0o700)
    base.directory(dest, private=True)
    base.sync_dir(base.ROOT)
    tables = selected(scope)
    index = dict(host=base.HOST, batch=batch, plans=base.stable_digest(plans), status=before,
                 tables=tables, parts={}, utc=datetime.datetime.now(datetime.timezone.utc).isoformat())
    for db, names in tables.items():
        base.verify_locks(fds)
        index["parts"][db] = capture(dest, key, db, names)
    body = base.cipher(base.enc(index), key)
    require(len(body) <= MAX_INDEX, "oversized archive index")
    room(dest, len(body) + 4096)
    signature = mac(batch, key, body)
    base.write_once(dest / "index.enc", body)
    base.write_once(dest / "auth", signature)
    base.sync_dir(dest)
    report = readback(dest, key, batch, plans, scope, complete=False)
    base.match_state(before, scan(scope)[0])
    base.verify_locks(fds)
    base.write_once(dest / "complete", base.sha(signature).encode())
    base.sync_dir(dest)
    return report


def verify(batch, plans):
    scope = approved(plans)
    dest, key = location(batch)
    return readback(dest, key, batch, plans, scope, complete=True)


if __name__ == "__main__":
    os.umask(0o077)
    resource.setrlimit(resource.RLIMIT_CORE, (0, 0))
    cli = argparse.ArgumentParser()
    cli.add_argument("action", choices=("create", "verify"))
    cli.add_argument("batch")
    cli.add_argument("--lock-fds", nargs=3, type=int)
    args = cli.parse_args()
    try:
        plans = json.loads(sys.stdin.buffer.read(MAX_INDEX))
        report = (create(args.batch, plans, args.lock_fds or []) if args.action == "create"
                  else verify(args.batch, plans))
        print(base.enc(report).decode().strip())
    except Exception as exc:
        print("Targets backup refused", str(exc) if isinstance(exc, base.Refused)
              else type(exc).__name__, file=sys.stderr)
        sys.exit(1)

