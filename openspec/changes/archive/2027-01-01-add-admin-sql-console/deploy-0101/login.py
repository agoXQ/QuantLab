#!/usr/bin/env python3
"""Stage host-only login material for one locked D9 deployment.

python3 -IB enable-roles.py ACTION sql-<backend>-<web>-NN --plan /absolute/plan.json --lock-fds 7 8 9

Put prepare-roles.py's manifest.json next to plan.json. Before read, verify
the NOLOGIN SQL, primary, TLS/HBA, workload, backups and version. Before write,
separately accept the read-only checks, close the entry and inspect the same
safeguards. Freeze requires a drained service and resolved operations. It
never deletes credentials, claims a rollback or revokes database privileges.
Any failure after file staging or an uncertain COMMIT needs reconciliation.
Never retry blindly. Never pass this program a password.
"""
import argparse
import base64
import contextlib
import hashlib
import hmac
import json
import os
from pathlib import Path
import re
import resource
import secrets
import socket
import stat
import sys
import types

HERE = Path(__file__).resolve().parent
PINS = {
    "backup-console.py": "ab76e5640b21a3111d452e5a8f6ceec93590b1c2bc4a00565a46cbb822c3d248",
    "targets-03.py": "13cb5a0a3fed8132fc9ca14be2fc58c2463d5bee9b2e08094ef15a59c01d7073",
}
SECRETS = Path("/etc/quantlab/sql-console/secrets")
OWNER = (10003, 10010)
ROLES = "^(sql_(ctl$|ro_|rw_)|ql_console_owner$)"
OPTIONS = ("-c log_statement=none -c log_min_duration_statement=-1 -c log_min_duration_sample=-1 "
           "-c log_parameter_max_length=0 -c log_parameter_max_length_on_error=0 "
           "-c log_min_error_statement=panic -c log_error_verbosity=terse "
           "-c statement_timeout=10000 -c lock_timeout=500 -c idle_in_transaction_session_timeout=10000")
STAGE = "preflight"


def check(value):
    if not value:
        raise ValueError("guard failed")


def load(name, **bindings):
    module = types.ModuleType(name)
    module.__dict__.update(bindings)
    source = (HERE / name).read_bytes()
    check(hashlib.sha256(source).hexdigest() == PINS[name])
    exec(compile(source, name, "exec"), module.__dict__)
    return module


def b64(data):
    return base64.b64encode(data).decode("ascii")


def verifier(password):
    """PostgreSQL SCRAM-SHA-256. Random hex is SASLprep-safe ASCII."""
    check(re.fullmatch("[0-9a-f]{64}", password))
    salt = secrets.token_bytes(16)
    salted = hashlib.pbkdf2_hmac("sha256", password.encode("ascii"), salt, 4096)
    client = hmac.digest(salted, b"Client Key", "sha256")
    stored = hashlib.sha256(client).digest()
    server = hmac.digest(salted, b"Server Key", "sha256")
    return "SCRAM-SHA-256$4096:" + b64(salt) + "$" + b64(stored) + ":" + b64(server)


def url(role, db, password):
    return (f"postgres://{role}:{password}@ql-sql-primary:5432/{db}"
            "?sslmode=verify-full&sslrootcert=/run/secrets/ca.pem").encode("ascii")


def same_owner(s, owner):
    return (s.st_uid, s.st_gid) == owner


@contextlib.contextmanager
def secret_directory(root, owner):
    check(root.is_absolute() and root.resolve(strict=True) == root)
    fd = os.open(root, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
    try:
        s = os.fstat(fd)
        check(same_owner(s, owner) and stat.S_IMODE(s.st_mode) == 0o700 and os.path.samestat(root.lstat(), s))
        yield fd
        check(os.path.samestat(root.lstat(), s))
    finally:
        os.close(fd)


def read_secret(folder, name, owner):
    handle = os.open(name, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK, dir_fd=folder)
    with os.fdopen(handle, "rb") as f:
        s = os.fstat(handle)
        check(stat.S_ISREG(s.st_mode) and s.st_nlink == 1 and stat.S_IMODE(s.st_mode) == 0o600
              and same_owner(s, owner) and 0 < s.st_size <= 8192)
        data = f.read(s.st_size + 1)
        check(len(data) == s.st_size and os.fstat(handle).st_ctime_ns == s.st_ctime_ns
              and os.path.samestat(os.stat(name, dir_fd=folder, follow_symlinks=False), s))
        return data


def publish(folder, role, data, owner):
    fd = os.open(role, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600, dir_fd=folder)
    with os.fdopen(fd, "wb") as f:
        f.write(data)
        f.flush()
        os.fchown(fd, *owner)
        os.fsync(fd)
    check(hmac.compare_digest(read_secret(folder, role, owner), data))


def expected_directory(fd, mapping, owner):
    check(set(os.listdir(fd)) == set(mapping) | {"ca.pem", "hmac"})
    check(b"BEGIN CERTIFICATE" in read_secret(fd, "ca.pem", owner))
    key = read_secret(fd, "hmac", owner).strip()
    check(len(key) >= 32 and len(set(key)) >= 12)
    for role, db in mapping.items():
        raw = read_secret(fd, role, owner)
        pattern = re.escape(url(role, db, "SLOT")).replace(b"SLOT", b"[a-f0-9]{64}")
        check(re.fullmatch(pattern, raw))


def scope(t, plans, manifest, batch):
    b = t.base
    b.valid_batch(batch)
    selected = t.approved(plans)
    reads = {"sql_ctl": t.CONTROL, **{"sql_ro_" + db[9:]: db for db in b.DBS}}
    writes = {"sql_rw_" + db[9:]: db for db in b.DBS if db in selected}
    digest = b.stable_digest(plans)
    check(manifest["commit"].startswith(batch.split("-")[1])
          and manifest["webCommit"].startswith(batch.split("-")[2]) and manifest["plan"] == digest
          and manifest["admins"] == ["1"] and manifest["generation"] == 1
          and manifest["owner"] == "ql_console_owner" and manifest["roles"] == [*reads, *writes]
          and manifest["writable"] == list(writes.values())
          and re.fullmatch("[0-9a-f]{64}", manifest["package"])
          and re.fullmatch("[1-9][0-9]{15,19}", manifest["system"]))
    marker = "d9-" + b.stable_digest([manifest["system"], digest, manifest["package"]])
    check(manifest["roleMarker"] == marker)
    return reads, writes, selected


def array(roles):
    check(all(re.fullmatch("[a-z_][a-z_0-9]{0,62}", r) for r in roles))
    return "ARRAY[" + ",".join("'" + role + "'" for role in roles) + "]::text[]"


def role_sql(action, manifest, reads, writes, verifiers, precheck=False):
    """All changes are transactional. Only salted verifiers enter the SQL request."""
    check(action in ("read", "write", "freeze"))
    all_users = [*reads, *writes]
    enable = reads if action == "read" else writes if action == "write" else {}
    desired = list(enable) if enable else all_users
    check((precheck and not verifiers) or set(verifiers) == set(enable))
    check(all(re.fullmatch(r"SCRAM-SHA-256\$4096:[A-Za-z0-9+/]{22}==\$[A-Za-z0-9+/]{43}=:[A-Za-z0-9+/]{43}=", v)
              for v in verifiers.values()))
    roles = array(all_users + ["ql_console_owner"])
    affected = array(desired)
    marker, system = manifest["roleMarker"], manifest["system"]
    check(re.fullmatch("d9-[0-9a-f]{64}", marker) and re.fullmatch("[1-9][0-9]{15,19}", system))
    q = f"""BEGIN;
SET LOCAL search_path=pg_catalog;
SET LOCAL lock_timeout='500ms';
SET LOCAL statement_timeout='10s';
LOCK TABLE ql_console.intent IN SHARE ROW EXCLUSIVE MODE NOWAIT;
DO $check$ BEGIN
 IF current_database()<>'ql_console_control' OR pg_is_in_recovery()
 OR (SELECT system_identifier::text FROM pg_control_system())<>'{system}'
 OR current_setting('server_version_num')<>'160016'
 OR shobj_description((SELECT oid FROM pg_database WHERE datname=current_database()),'pg_database')
    IS DISTINCT FROM '{marker}'
 OR (SELECT count(*) FROM pg_authid WHERE rolname ~ '{ROLES}')<>cardinality({roles})
 OR EXISTS(SELECT FROM pg_authid r WHERE rolname ~ '{ROLES}' AND (
      rolname<>ALL({roles}) OR rolsuper OR rolcreatedb OR rolcreaterole OR rolinherit
      OR rolbypassrls OR rolreplication OR shobj_description(oid,'pg_authid') IS DISTINCT FROM '{marker}'
      OR (rolname='ql_console_owner' AND rolcanlogin)
      OR EXISTS(SELECT FROM pg_auth_members WHERE member=r.oid OR roleid=r.oid)))
 OR EXISTS(SELECT FROM ql_console.intent WHERE state IN ('PREVIEWED','EXECUTING','UNKNOWN'))
 OR EXISTS(SELECT FROM pg_prepared_xacts WHERE owner=ANY({roles}))
 OR EXISTS(SELECT FROM pg_stat_activity WHERE usename=ANY({affected}))
 THEN RAISE EXCEPTION 'unexpected scope or pending work'; END IF;
"""
    if enable:
        q += f""" IF EXISTS(SELECT FROM pg_authid WHERE rolname=ANY({affected})
   AND (rolcanlogin OR rolpassword IS NOT NULL OR rolvaliduntil IS NOT NULL))
 THEN RAISE EXCEPTION 'not a pristine login'; END IF;
"""
        if action == "read":
            q += f""" IF EXISTS(SELECT FROM pg_authid WHERE rolname=ANY({array(writes)})
   AND (rolcanlogin OR rolpassword IS NOT NULL)) THEN RAISE EXCEPTION 'writer already live'; END IF;
"""
        else:
            q += f""" IF EXISTS(SELECT FROM pg_authid WHERE rolname=ANY({array(reads)})
   AND (NOT rolcanlogin OR rolpassword IS NULL OR rolpassword NOT LIKE 'SCRAM-SHA-256$%'))
 THEN RAISE EXCEPTION 'reader not ready'; END IF;
"""
    q += "END $check$;\n"
    if precheck:
        return q + "ROLLBACK;\n"
    if enable:
        for role, value in verifiers.items():
            q += f"ALTER ROLE {role} LOGIN PASSWORD '{value}';\n"
        expect = ",".join("('%s','%s')" % (name, hashlib.sha256(value.encode()).hexdigest())
                          for name, value in verifiers.items())
        test = f"""SELECT FROM pg_authid r JOIN (VALUES {expect}) v(name,expected) ON r.rolname=v.name
 WHERE NOT r.rolcanlogin OR encode(sha256(convert_to(r.rolpassword,'UTF8')),'hex')
 IS DISTINCT FROM v.expected"""
    else:
        q += "".join(f"ALTER ROLE {name} NOLOGIN;\n" for name in desired)
        test = f"SELECT FROM pg_authid WHERE rolname=ANY({affected}) AND rolcanlogin"
    return q + f"""DO $result$ BEGIN IF EXISTS({test}) THEN RAISE EXCEPTION 'login state'; END IF;
END $result$;
COMMIT;
"""


def phase(action, manifest, reads, writes, root, owner, execute, locks):
    global STAGE
    locks()
    STAGE = "role-state"
    execute(role_sql(action, manifest, reads, writes, {}, precheck=True))
    if action == "freeze":
        locks()
        STAGE = "freeze-transaction"
        execute(role_sql(action, manifest, reads, writes, {}))
        locks()
        return 0
    mapping = reads if action == "read" else writes
    prior = {} if action == "read" else reads
    STAGE = "credential-directory"
    with secret_directory(root, owner) as fd:
        expected_directory(fd, prior, owner)
        values = {}
        STAGE = "stage-new-files"
        for role, db in mapping.items():
            locks()
            password = secrets.token_hex(32)
            values[role] = verifier(password)
            publish(fd, role, url(role, db, password), owner)
            del password
        os.fsync(fd)
        expected_directory(fd, {**prior, **mapping}, owner)
        locks()
        STAGE = "login-transaction"
        execute(role_sql(action, manifest, reads, writes, values))
        locks()
    return len(values)


def readback(t, action, batch, plans, manifest, selected):
    b = t.base
    check(batch=="sql-b95e7d9-dd67624-01")
    sub = "targets-sql-0b46dae-da55eb1-04"
    check(t.verify(sub, plans)["verified"] is True)
    dest, key = t.location(sub)
    body = b.read_file(dest / "index.enc", private=True, limit=t.MAX_INDEX)[0]
    signature = b.read_file(dest / "auth", private=True, limit=32)[0]
    check(hmac.compare_digest(t.mac(sub, key, body), signature))
    index = json.loads(b.cipher(body, key, decrypt=True))
    status = index["status"]
    now, = t.query(t.CONTROL, t.STATUS)
    check(index["batch"] == sub and index["plans"] == manifest["plan"]
          and status["system"] == now["system"] == manifest["system"] and status["closed"]
          and status["primary"] and now["primary"] and status["roles"] == now["roles"]
          and status["start"] == now["start"] and status["server"] == now["server"] == "160016")
    if action == "read":
        b.match_state(status, t.scan(selected)[0])
    # The caller separately verifies HBA, certificates and actual TLS path.
    safe, = t.query(t.CONTROL, """SELECT to_json(current_setting('ssl')='on'
      AND NOT EXISTS(SELECT FROM pg_hba_file_rules WHERE error IS NOT NULL))""")
    check(safe is True)


def run(args):
    global STAGE
    check(sys.platform == "linux" and os.geteuid() == os.getegid() == 0
          and sys.flags.isolated and sys.dont_write_bytecode and args.lock_fds == [7, 8, 9])
    b = load("backup-console.py")
    check(socket.gethostname().split(".")[0] == b.HOST)
    b.directory(HERE)
    t = load("targets-03.py", base=b)
    locks = lambda: b.verify_locks(args.lock_fds)
    locks()
    b.directory(args.plan.parent)
    plans = json.loads(b.read_file(args.plan, private=True, limit=t.MAX_INDEX)[0])
    manifest = json.loads(b.read_file(args.plan.with_name("manifest.json"), private=True, limit=t.MAX_INDEX)[0])
    reads, writes, selected = scope(t, plans, manifest, args.batch)
    if args.action != "freeze":
        STAGE = "authenticated-backup"
        readback(t, args.action, args.batch, plans, manifest, selected)
        b.directory(SECRETS.parent)
    else:
        check(b.docker("inspect", "--type=container", "-f", "{{.Image}}", b.PG).decode().strip() == b.PG_IMAGE)

    def execute(sql):
        locks()
        b.docker("exec", "-i", "-e", "PGOPTIONS=" + OPTIONS, b.PG, "psql", "-XAtqw",
                 "-v", "ON_ERROR_STOP=1", "-U", "quantlab", "-d", t.CONTROL, data=sql.encode())

    count = phase(args.action, manifest, reads, writes, SECRETS, OWNER, execute, locks)
    return dict(action=args.action, batch=args.batch, changed_files=count, verified_locks=True,
                target_backup_verified=args.action != "freeze")


if __name__ == "__main__":
    os.umask(0o077)
    resource.setrlimit(resource.RLIMIT_CORE, (0, 0))
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("action", choices=("read", "write", "freeze"))
    cli.add_argument("batch")
    cli.add_argument("--plan", type=Path, required=True)
    cli.add_argument("--lock-fds", type=int, nargs=3, required=True)
    try:
        print(json.dumps(run(cli.parse_args()), sort_keys=True))
    except Exception:
        print("Role operation stopped at " + STAGE + ". Inspect state before retry.", file=sys.stderr)
        sys.exit(1)
