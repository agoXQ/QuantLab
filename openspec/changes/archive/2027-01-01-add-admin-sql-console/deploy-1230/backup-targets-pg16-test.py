#!/usr/bin/env python3
"""Isolated Docker Desktop test of backup-targets.py. No external network or mounted data."""
import fcntl
import importlib.util
import json
import os
from pathlib import Path
import re
import secrets
import shutil
import stat
import subprocess
import tempfile
import time
from types import SimpleNamespace

HERE = Path(__file__).resolve().parent


def module(name):
    spec = importlib.util.spec_from_file_location(name, HERE / (name + ".py"))
    obj = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(obj)
    return obj


t = module("backup-targets")
grants = module("direct-grants")
b = t.base
DB = "quantlab_strategy"
BATCH = "targets-sql-abcdef0-1234567-01"
VECTOR = b"0123456789abcdef"*4 + b"fedcba9876543210"*4  # public synthetic vector, never a real key
CLIENT = [shutil.which("docker"), "--host", "unix://" + str(Path.home() / ".docker/run/docker.sock")]
LABEL = "ql-target-test-" + secrets.token_hex(8)
CID = ""
EVENTS = []
require = b.require


def call(*args, data=b"", optional=False):
    p = subprocess.run(CLIENT + list(args), input=data, capture_output=True, timeout=75, env=b.ENV)
    if not optional and p.returncode:
        # Never log statements, rows or credentials from a child.
        reason = next((line.split("ERROR:")[-1].strip()[:100] for line in p.stderr.decode(errors="ignore").splitlines()
                       if "ERROR:" in line and re.match(r"^ERROR: [a-zA-Z ]+$", line)), "command failed")
        raise RuntimeError(args[0] + " " + reason)
    return p


def docker(*args, data=b""):
    require(CID and args[0] == "exec" and CID in args[:6], "non-test container")
    return call(*args, data=data).stdout


def sql(db, statement):
    require(db in (*b.DBS, t.CONTROL, "postgres"), "unexpected lab database")
    return docker("exec", "-i", CID, "psql", "-XAtqw", "-U", "quantlab", "-v",
                  "ON_ERROR_STOP=1", "-d", db, data=statement.encode()).decode().strip()


def provision():
    root, = [Path(i["binding"]["path"]) for i in json.loads((HERE / "core-candidates.json").read_text())
             if i["binding"]["repo"] == "QuantLab"]
    migrations = root / "app/sqlconsole/migrations"
    require(sql("postgres", "SHOW server_version_num; SELECT current_user;") == "160016\nquantlab",
            "wrong PG release or user")
    for tool in ("pg_dump", "pg_restore"):
        require(b"16.16" in docker("exec", CID, tool, "--version"), "wrong PG client")
    print("PG 16.16, monitor preloaded, quantlab local socket, pg_dump/pg_restore 16.16", flush=True)
    statements = ["CREATE DATABASE " + db + " TEMPLATE template0;" for db in (*b.DBS, t.CONTROL)]
    statements += ["CREATE ROLE " + role + " NOLOGIN NOINHERIT;" for role in
                   ["sql_ctl", "sql_rw_strategy"] + ["sql_ro_" + db[9:] for db in b.DBS]]
    statements += ["REVOKE ALL ON DATABASE ql_console_control FROM PUBLIC;"]
    sql("postgres", "\n".join(statements))
    sql(DB, """CREATE TABLE public.fixture(id bigserial PRIMARY KEY, note text NOT NULL);
    INSERT INTO public.fixture(note) SELECT md5(i::text) FROM generate_series(1,6000) i;
    CREATE TABLE public.read_only(id bigint PRIMARY KEY, score float8);
    CREATE TABLE public.audit_private(id bigint PRIMARY KEY, note text);""")
    plans = {db: [json.loads(row) for row in sql(db, grants.generate(db, "plan", 1)).splitlines()]
             for db in b.DBS}
    require(all(rows[0] == grants.database_row(db, ["CONNECT", "TEMPORARY"])
                for db, rows in plans.items()), "missing database rows")
    write, = [row for rows in plans.values() for row in rows if row["delete"]]
    require(write["table"] == "fixture" and len(write["sequence"]) == 1 and
            sql(DB, "SELECT 'public.fixture_id_seq'::regclass::oid") == str(write["sequence"][0]),
            "wrong serial dependency")
    require(set(t.approved(plans)) == {DB}, "wrong write scope")
    sql(t.CONTROL, (migrations / "control.sql").read_text())
    sql(DB, (migrations / "target.sql").read_text() +
        "\nINSERT INTO ql_console.instance(target,generation) VALUES(current_database(),1);")
    for db in (t.CONTROL, *b.DBS):
        sql(db, grants.generate(db, "grant", 1 if db == DB else None, plans))
    print("11 reviewed database rows, 1 serial business target, 1 read-only table, 1 protected table", flush=True)
    return plans


def verify_grants(plans):
    for db in (t.CONTROL, *b.DBS):
        sql(db, grants.generate(db, "verify", 1 if db == DB else None, plans))


def child(argv, **kwargs):
    # Replace Linux-only timeout/socket prefix. Leave all docker exec arguments and pipes intact.
    require(argv[:7] == ["/usr/bin/timeout", "--kill-after=5", "900", "/usr/bin/docker", "--host",
                        "unix:///var/run/docker.sock", "exec"] and CID in argv[7:11], "wrong child")
    tool = argv[argv.index(CID) + 1]
    require(tool in ("pg_dump", "pg_restore"), "wrong archive tool")
    EVENTS.append(tool)
    return subprocess.Popen(CLIENT + argv[6:], **kwargs)


def exercise(root, plans):
    # Replace only production host bindings, root uid checks and lock identities. No key file.
    b.PG, b.ROOT, b.docker = CID, root, docker
    t.subprocess = SimpleNamespace(Popen=child, PIPE=subprocess.PIPE, DEVNULL=subprocess.DEVNULL)
    dest = root / BATCH
    t.location = lambda batch: (dest, VECTOR) if batch == BATCH else None
    locks = [tempfile.TemporaryFile(dir=root) for _ in range(3)]
    for f in locks:
        fcntl.flock(f.fileno(), fcntl.LOCK_EX | fcntl.LOCK_NB)
    fds = [f.fileno() for f in locks]
    b.verify_locks = lambda v: require(v == fds and all(not f.closed for f in locks), "wrong test locks")
    b.directory = lambda p, private: require(p == dest and private and p.resolve() == p
                              and stat.S_IMODE(p.stat().st_mode) == 0o700, "wrong test directory")
    read = b.read_file

    def local_file(path, *, private, limit):
        data, s = read(path, limit=limit)
        require(path.parent == dest and private and s.st_nlink == 1 and s.st_uid == os.getuid()
                and stat.S_IMODE(s.st_mode) == 0o600, "bad test file mode")
        return data, s

    b.read_file = local_file
    t.BLOCK = 64 * 1024  # force multipart operation using very little synthetic data
    try:
        verify_grants(plans)
        print("Initial ACL/pin verification passed, starting two custom archives", flush=True)
        report = t.create(BATCH, plans, fds)
        require(report["databases"] == 2 and report["business_tables"] == 1 and report["verified"],
                "wrong recovery set")
        count = len(list(dest.glob(DB + "-*.enc")))
        require(count > 1 and t.verify(BATCH, plans) == report, "second readback failed")
        require(EVENTS == ["pg_dump"] * 2 + ["pg_restore"] * 4, "unexpected archive execution")
        verify_grants(plans)
        require(sql(DB, "SELECT count(*) FROM public.fixture; SELECT count(*) FROM ql_console.receipt;")
                == "6000\n0", "fixture changed")
        print("TOC TABLE / TABLE DATA / OID / serial / event_seq_seq verified")
        print("Two pg_dump -Fc streams, two authenticated readback passes, four pg_restore -f /dev/null streams")
        print("Business ciphertext parts", count, "with a 64 KiB test block, 6000 synthetic rows unchanged")
        print("Final ACL/pin checks passed, empty receipts, no database restore")
    finally:
        for f in locks:
            f.close()


def main():
    global CID
    os.umask(0o077)
    image = call("image", "inspect", "-f", "{{.Id}}", b.PG_IMAGE).stdout.decode().strip()
    require(image == b.PG_IMAGE, "wrong image")
    print("Local test image", image, flush=True)
    CID = call("run", "--rm", "--pull=never", "--platform=linux/amd64", "--network=none",
               "--name", LABEL, "--memory=768m", "--cpus=1", "--tmpfs", b.PGDATA + ":rw,size=384m",
               "-e", "POSTGRES_USER=quantlab", "-e", "POSTGRES_HOST_AUTH_METHOD=trust",
               "-d", image, "-c", "listen_addresses=", "-c", "shared_preload_libraries=monitor",
               "-c", "compute_query_id=on", "-c", "max_connections=80").stdout.decode().strip()
    require(re.fullmatch("[0-9a-f]{64}", CID), "invalid test id")
    try:
        require(call("inspect", "--format", "{{.Name}} {{.HostConfig.NetworkMode}}", CID).stdout.strip()
                == ("/" + LABEL + " none").encode(), "wrong test isolation")
        for _ in range(120):
            if call("exec", CID, "sh", "-ec", 'test "$(cat /proc/1/comm)" = postgres && '
                    "pg_isready -U quantlab -d postgres", optional=True).returncode == 0:
                break
            time.sleep(.4)
        else:
            raise RuntimeError("fixture failed to start")
        require(sql("postgres", "SHOW shared_preload_libraries;") == "monitor", "missing monitor")
        with tempfile.TemporaryDirectory(prefix=LABEL) as tmp:
            exercise(Path(tmp).resolve(), provision())
        print("Temporary local files removed", flush=True)
    finally:
        call("stop", "--time", "8", CID)
        for _ in range(20):
            check = call("container", "inspect", "--format", "{{.Id}}", CID, optional=True)
            if check.returncode and b"No such" in check.stderr:
                print("Private no-network container auto-removed", flush=True)
                break
            time.sleep(.25)
        else:
            raise RuntimeError("cleanup not confirmed")


if __name__ == "__main__":
    main()

