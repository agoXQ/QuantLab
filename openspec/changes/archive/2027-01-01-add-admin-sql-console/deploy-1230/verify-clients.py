#!/usr/bin/env python3
"""Actual client logins before allocating .3 to the executor. Read-only PG sessions.
Use from the root-owned batch directory after the previous executor has stopped:
python3 -IB verify-clients.py read|write BATCH --plan PATH --lock-fds 7 8 9
"""
import json
import os
from pathlib import Path
import re
import resource
import runpy
import secrets
import socket
import stat
import subprocess
import sys
from types import SimpleNamespace

H = Path(__file__).resolve().parent
B = SimpleNamespace(**runpy.run_path(str(H / "backup-console.py")))
S = Path("/etc/quantlab/sql-console/secrets")
CTL, NET, DNS = "ql_console_control", "quantlab-sql-pg", "ql-sql-primary"
ADDR, CLIENT = "172.31.253.2", "172.31.253.3"
LOCKS = [7, 8, 9]
require = B.require
POLICY = {
    "search_path": "pg_catalog", "log_statement": "none", "log_min_duration_statement": "-1",
    "log_min_duration_sample": "-1", "log_parameter_max_length": "0",
    "log_parameter_max_length_on_error": "0", "log_min_error_statement": "panic",
    "log_min_messages": "fatal", "log_error_verbosity": "terse",
}


def roles(mode, plan, manifest):
    require(mode in ("read", "write") and set(plan) == set(B.DBS) and manifest["plan"] == B.stable_digest(plan)
            and manifest["admins"] == ["1"] and manifest["generation"] == 1, "unreviewed plan")
    targets = {"sql_ctl": CTL}
    writers = []
    for db in B.DBS:
        rows = plan[db]
        require(rows and rows[0]["kind"] == "database" and rows[0]["delete"] is False
                and all(x["database"] == db and type(x["delete"]) is bool for x in rows), "bad plan row")
        targets["sql_ro_" + db[9:]] = db
        if any(x["delete"] for x in rows):
            writers.append(db)
    require(writers == manifest["writable"] and
            manifest["roles"] == [*targets, *("sql_rw_" + db[9:] for db in writers)],
            "write scope or role drift")
    if mode == "write":
        require(writers, "no write targets")
        targets.update(("sql_rw_" + db[9:], db) for db in writers)
    return targets, writers


def credential(raw, role, db):
    # Match the exact bytes published by enable-roles.py.
    expected = (f"postgres://{role}:SLOT@{DNS}:5432/{db}"
                "?sslmode=verify-full&sslrootcert=/run/secrets/ca.pem").encode("ascii")
    m = re.fullmatch(re.escape(expected).replace(b"SLOT", rb"([a-f0-9]{64})"), raw)
    require(m, "credential scope")
    return B.sha(m[1])


def file(scope, name):
    raw, s = B.read_file(scope / name, limit=8192)
    require((s.st_uid, s.st_gid, stat.S_IMODE(s.st_mode), s.st_nlink) == (10003, 10010, 0o600, 1),
            "unsafe client file")
    return raw


def private(path):
    return json.loads(B.read_file(path, private=True, limit=1024**2)[0])


def validate(args):
    require(len(args) == 8 and args[0] in ("read", "write") and args[2] == "--plan"
            and args[4:] == ["--lock-fds", "7", "8", "9"], "unexpected arguments")
    mode, batch = args[:2]
    B.valid_batch(batch)
    require(sys.platform == "linux" and sys.flags.isolated and sys.dont_write_bytecode and
            os.geteuid() == os.getegid() == 0 and socket.gethostname().split(".")[0] == B.HOST, "wrong host")
    B.verify_locks(LOCKS)
    B.directory(H, private=True)
    require(H == Path("/opt/quantlab") / batch and Path(args[3]).absolute() == H / "plan.json", "wrong batch")
    plan, manifest, delivery = [private(H / x) for x in ("plan.json", "manifest.json", "delivery.json")]
    require(manifest["commit"] == delivery["backend"] and manifest["webCommit"] == delivery["frontend"]
            and manifest["package"] == delivery["sha"] and
            batch == "sql-" + delivery["backend"][:7] + "-" + delivery["frontend"][:7] + "-01",
            "unexpected delivery")
    targets, writers = roles(mode, plan, manifest)
    edge = S.parent.parent / ("pg-edge-" + batch)
    B.directory(edge, private=True)
    state = private(edge / "prepared")
    require(private(edge / "ready") is True and not os.path.lexists(edge / "rolled-back") and
            state["plan"] == dict(system=manifest["system"], scope=manifest["plan"], writes=writers),
            "unverified edge state")
    B.directory(S.parent)
    s = S.lstat()
    require(S.resolve(strict=True) == S and stat.S_ISDIR(s.st_mode) and
            (s.st_uid, s.st_gid, stat.S_IMODE(s.st_mode)) == (10003, 10010, 0o700), "secret directory")
    require(B.sha(file(S, "ca.pem")) == state["ca"], "issuer drift")
    fingerprints = {credential(file(S, role), role, db) for role, db in targets.items()}
    require(len(fingerprints) == len(targets), "shared credential")
    return mode, batch, targets, state["cid"], private(edge / "network")


def network(batch, cid, nid):
    fields = {}
    for field in ("Id", "Image", "State.Running", "NetworkSettings.Networks"):
        fields[field] = json.loads(B.docker("inspect", "--type=container", "-f", "{{json ." + field + "}}", B.PG))
    require(fields["Id"] == cid and fields["Image"] == B.PG_IMAGE and fields["State.Running"]
            and DNS in fields["NetworkSettings.Networks"][NET]["Aliases"], "changed primary")
    info, = json.loads(B.docker("network", "inspect", NET))
    require(info["Name"] == NET and info["Id"] == nid and info["Internal"] and not info["EnableIPv6"]
            and info["Driver"] == "bridge" and info["Labels"]["wang.quantlab.sql.batch"] == batch
            and info["IPAM"]["Config"] == [{"Subnet": "172.31.253.0/29", "Gateway": "172.31.253.1"}]
            and set(info["Containers"]) == {cid} and info["Containers"][cid]["IPv4Address"] == ADDR + "/29",
            "network drift or occupied client address")


def probe_sql(targets):
    policy = "\n AND ".join(f"current_setting('{k}')='{v}'" for k, v in POLICY.items())
    enabled = ",".join("'" + name + "'" for name in sorted(targets))
    return f"""BEGIN READ ONLY;
SELECT current_user=:'login' AND session_user=current_user AND current_database()=:'expected'
 AND inet_server_addr()=inet '{ADDR}' AND inet_client_addr()=inet '{CLIENT}'
 AND inet_server_port()=5432 AND NOT pg_is_in_recovery()
 AND current_setting('server_version_num')='160016'
 AND current_setting('transaction_read_only')='on'
 AND current_setting('default_transaction_read_only')='on'
 AND (SELECT ssl AND version IN ('TLSv1.2','TLSv1.3') FROM pg_stat_ssl WHERE pid=pg_backend_pid())
 AND (SELECT array_agg(rolname::text ORDER BY rolname::text COLLATE "C") FROM pg_roles
      WHERE rolcanlogin AND rolname ~ '^(sql_(ctl$|ro_|rw_)|ql_console_owner$)')=ARRAY[{enabled}]::text[]
 AND {policy};
ROLLBACK;"""


# Neither the Docker command nor its environment contains passwords or URLs.
# The PGPASSFILE exists on container-private tmpfs for the positive login only.
# Negative checks deliberately cannot send a password, even if HBA is wrong.
SCRIPT = r"""
set -eu
set +x
umask 077
ulimit -c 0
unset PGHOSTADDR PGPASSWORD PGSERVICE PGSERVICEFILE PGUSER PGDATABASE
export LC_ALL=C PGCONNECT_TIMEOUT=4 PGSSLMODE=verify-full PGGSSENCMODE=disable
export PGHOST=ql-sql-primary PGPORT=5432 PGSSLROOTCERT=/run/secrets/ca.pem
export PGAPPNAME=ql_sql_probe
export PGOPTIONS='-c default_transaction_read_only=on -c lock_timeout=300 -c statement_timeout=4000 -c idle_in_transaction_session_timeout=4000'
export PGPASSFILE=/run/ql-check/pass
i=0
fail() { echo "FAIL $1 $i"; exit 1; }
denied() {
    if problem=$(PGSSLMODE="$1" PGPASSFILE=/run/ql-check/absent psql -XAtqw -v ON_ERROR_STOP=1 \
             -U "$role" -d "$2" -c "BEGIN READ ONLY; SELECT 1; ROLLBACK;" 2>&1); then
        fail "$3"
    fi
    case "$problem" in
        *"pg_hba.conf rejects connection for host \"172.31.253.3\", user \"$role\", database \"$2\", $4"*) ;;
        *) fail "$3" ;;
    esac
    unset problem
}
while [ "$#" -gt 0 ]; do
    role=$1
    db=$2
    shift 2
    i=$((i+1))
    uri=$(cat "/run/secrets/$role")
    pw=${uri#postgres://"$role":}
    pw=${pw%%@*}
    case "$pw" in *[!a-f0-9]*) fail input ;; esac
    [ "${#pw}" = 64 ] || fail input
    cat >"$PGPASSFILE" <<EOF
ql-sql-primary:5432:$db:$role:$pw
EOF
    unset pw uri
    reply=$(psql -XAtqw -v ON_ERROR_STOP=1 -v "login=$role" -v "expected=$db" \
      -U "$role" -d "$db" 2>/dev/null <<'SQL'
@QUERY@
SQL
    ) || fail login
    [ "$reply" = t ] || fail policy
    : >"$PGPASSFILE"
    wrong=ql_console_control
    if [ "$db" = "$wrong" ]; then wrong=quantlab_user; fi
    denied verify-full "$wrong" wrongdb 'SSL encryption'
    denied disable "$db" cleartext 'no encryption'
done
echo "PASS $i"
"""


def command(targets, nid, label):
    require(re.fullmatch("[0-9a-f]{64}", nid) and re.fullmatch("ql-client-[0-9a-f]{16}", label),
            "invalid container identity")
    args = ["/usr/bin/docker", "--host", "unix:///var/run/docker.sock", "run", "--rm", "--pull=never",
            "--name", label, "--network", nid, "--ip", CLIENT, "--user", "10003:10010", "--read-only",
            "--cap-drop=ALL", "--security-opt=no-new-privileges:true", "--log-driver=none",
            "--cpus=0.5", "--memory=128m", "--pids-limit=32", "--stop-timeout=3",
            "--tmpfs", "/run/ql-check:rw,nodev,nosuid,noexec,size=1m,uid=10003,gid=10010,mode=0700",
            "--tmpfs", B.PGDATA + ":ro,nodev,nosuid,noexec,size=64k"]
    # Do not mount the HMAC file or disabled writer credentials.
    for name in ["ca.pem", *targets]:
        args.extend(("--mount", f"type=bind,src={S}/{name},dst=/run/secrets/{name},readonly"))
    args.extend(("--entrypoint", "/bin/sh", B.PG_IMAGE, "-c", SCRIPT.replace("@QUERY@", probe_sql(targets)),
                 "ql-client"))
    for pair in targets.items():
        args.extend(pair)
    return args


def execute(args):
    mode, batch, targets, cid, nid = validate(args)
    network(batch, cid, nid)
    cmd = command(targets, nid, "ql-client-" + secrets.token_hex(8))
    B.verify_locks(LOCKS)
    proc = subprocess.run(cmd, stdin=subprocess.DEVNULL, capture_output=True, env=B.ENV, timeout=170)
    B.verify_locks(LOCKS)
    network(batch, cid, nid)
    failure = re.fullmatch(rb"FAIL (input|login|policy|wrongdb|cleartext) ([0-9]{1,2})\n?", proc.stdout)
    if failure:
        raise B.Refused("probe " + failure[1].decode() + " #" + failure[2].decode())
    require(proc.returncode == 0 and proc.stdout.strip() == ("PASS " + str(len(targets))).encode(),
            "client verification failed")
    print(json.dumps(dict(batch=batch, mode=mode, roles=len(targets), tls="verify-full",
                          dns=True, policy=True, wrong_database_rejected=True, plaintext_rejected=True,
                          read_only=True, business_rows=False)))


if __name__ == "__main__":
    os.umask(0o077)
    resource.setrlimit(resource.RLIMIT_CORE, (0, 0))
    try:
        execute(sys.argv[1:])
    except Exception as exc:
        print("STOP", str(exc) if isinstance(exc, B.Refused) else type(exc).__name__, file=sys.stderr)
        sys.exit(1)

