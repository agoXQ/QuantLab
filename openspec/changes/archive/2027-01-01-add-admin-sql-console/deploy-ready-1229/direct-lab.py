"""Disposable Linux/PG16 smoke test. No host ports, external databases or production mounts."""
from contextlib import ExitStack
from pathlib import Path
import json
import os
import re
import secrets
import subprocess
import tempfile
import time

# The only live inputs are a local, isolated Docker daemon and the pinned test export.
EVIDENCE = Path(__file__).resolve().parent
HERE = Path("/private/tmp/ql-direct-final-1229-0006/QuantLab-add-admin-sql-console-d4f9c9f-test-18") / "deploy/production/sql-console"
ROOT = HERE.parents[2]
MODULE = ROOT / "app/sqlconsole"
MARKER = "SENSITIVE_DEMO_SQL"
ORIGIN = "https://127.0.0.1:8443"
ALPINE = "alpine:3.21"
MONITOR = "quantlab-postgres-monitor:e8a86ea"


def require(ok, message):
    if not ok:
        raise RuntimeError(message)


def run(*args, stdin=None, check=True, **kwargs):
    p = subprocess.run(args, cwd=ROOT, input=stdin, capture_output=True, text=True,
                       timeout=300, **kwargs)
    if check and p.returncode:
        # Never include input or command lines containing generated credentials.
        raise RuntimeError(f"{args[0]} {args[1]} exited {p.returncode}")
    return p


def docker(*args, **kwargs):
    return run("docker", *args, **kwargs).stdout.strip()


def certificate(path, subject, san):
    path.mkdir()
    cfg = path / "openssl.cnf"
    cfg.write_text("[req]\ndistinguished_name=dn\nx509_extensions=v3\nprompt=no\n"
                   f"[dn]\nCN={subject}\n[v3]\nsubjectAltName={san}\nbasicConstraints=CA:true\n")
    run("openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "1",
        "-config", cfg, "-keyout", path / "tls.key", "-out", path / "tls.crt")


def clean(output):
    require(MARKER not in output and "postgres://" not in output, "sensitive values in logs")


def test(temp, stack):
    endpoint = os.getenv("DOCKER_HOST") or docker("context","inspect","--format","{{.Endpoints.docker.Host}}")
    require(endpoint.startswith("unix://"), "local daemon required")
    require(docker("image","inspect",MONITOR,"--format","{{.Id}}") == "sha256:f51ef2d1f65ca79c1226b226a86cc91768d1782dafbd825cb9478bd173f2f8b5", "monitor image")
    name = "ql-sql-lab-" + secrets.token_hex(8)
    lab = temp / "lab"
    lab.mkdir()
    arch = docker("version", "--format", "{{.Server.Arch}}")
    gateway_test = ROOT/"app/gateway/sql_console_stack_test.go"
    code = (EVIDENCE/"direct-stack.overlay").read_text()
    adjusted = temp/"direct_stack_test.go"
    adjusted.write_text(code)
    overlay = temp/"direct-overlay.json"
    overlay.write_text(json.dumps({"Replace": {str(gateway_test):str(adjusted)}}))
    run("go", "test", "-c", "-overlay="+str(overlay), "-tags", "sql_console_stack", "-o", lab / "gateway.test", "./app/gateway",
        env=dict(os.environ, CGO_ENABLED="0", GOOS="linux", GOARCH=arch, GOPROXY="off"))
    migrations = {f.stem: f.read_text() for f in (MODULE / "migrations").glob("*.sql")}
    image = docker("image", "inspect", "quantlab-sql-console:d4f9c9f-9f3258495fd2","--format","{{.Id}}")
    require(image=="sha256:06d583f5a007427099b424893bf5508af648addc970f9c715dc38a192fd0c7b1","wrong executor")
    require(image.startswith("sha256:"), "missing executor image")
    print("Isolated gateway fixture with accepted executor", image, flush=True)
    docker("image", "inspect", MONITOR, "--format", "{{.Id}}")
    docker("network", "create", "--internal", name)
    # docker stop can return before --rm has released a network/volume.
    def release(kind, resource):
        for _ in range(25):
            if not run("docker", kind, "rm", resource, check=False).returncode:
                return
            time.sleep(.2)
        raise RuntimeError(f"could not release disposable {kind} {resource}")

    stack.callback(release, "network", name)

    def volume(kind):
        v = docker("volume", "create", name + "-" + kind)
        stack.callback(release, "volume", v)
        return v

    def start(*args):
        cid = docker("run", "--pull=never", "-d", "--rm", *args)
        stack.callback(docker, "stop", "-t", "8", cid, check=False)
        return cid

    def logs(cid):
        p = run("docker", "logs", cid)
        clean(p.stdout + p.stderr)
        return p.stdout + p.stderr

    def prepare(src, vol, owner):
        docker("run", "--pull=never", "--rm", "--network", "none", "-v", vol + ":/out",
               "-v", f"{src}:/input:ro", ALPINE, "sh", "-ec",
               f"cp -R /input/. /out/; chown -R {owner} /out; chmod 0700 /out; chmod 0600 /out/*")

    sockets = volume("sockets")
    docker("run", "--pull=never", "--rm", "--network", "none", "-v", sockets + ":/sock", ALPINE,
           "sh", "-ec", "chown 10003:10010 /sock && chmod 0750 /sock")
    pgcert = volume("tls")
    certificate(temp / "pgtls", "postgresql", "DNS:postgresql")
    prepare(temp / "pgtls", pgcert, "70:70")
    pg = start("--network", name, "--network-alias", "postgresql", "-v", pgcert + ":/tls:ro",
               "--tmpfs", "/var/lib/postgresql/data:rw,size=256m", "-e", "POSTGRES_PASSWORD=" + secrets.token_hex(32),
               MONITOR, "-c", "ssl=on", "-c", "ssl_cert_file=/tls/tls.crt", "-c", "ssl_key_file=/tls/tls.key",
               "-c", "shared_preload_libraries=monitor", "-c", "compute_query_id=on")
    for _ in range(80):
        if not run("docker", "exec", pg, "pg_isready", "-h", "127.0.0.1", "-U", "postgres", check=False).returncode:
            break
        time.sleep(.4)
    else:
        raise RuntimeError("disposable monitor database unavailable")

    def sql(db, statement, user="postgres", expected_error=None):
        p = run("docker", "exec", "-i", pg, "psql", "-XAtq", "-v", "ON_ERROR_STOP=1", "-U", user, "-d", db,
                stdin=statement, check=False)
        if expected_error:
            require(p.returncode != 0 and expected_error in p.stderr, "expected PG error not observed")
        elif p.returncode:
            raise RuntimeError(f"PG fixture failed on {db} as {user}")
        return p.stdout.strip()

    control = "ql_console_control"
    sql("postgres", "CREATE DATABASE ql_console_control; CREATE DATABASE demo; CREATE ROLE sql_locker NOLOGIN;")
    creds = temp / "secrets"
    creds.mkdir(mode=0o700)

    def secret(file, value):
        f = creds / file
        f.write_text(value)
        f.chmod(0o600)

    secret("hmac", secrets.token_hex(48))
    secret("ca.pem", (temp / "pgtls/tls.crt").read_text())
    for file, role, db in (("ctl", "sql_ctl", control), ("read", "sql_ro", "demo"), ("write", "sql_rw", "demo")):
        password = secrets.token_hex(32)
        sql("postgres", f"CREATE ROLE {role} LOGIN NOINHERIT PASSWORD '{password}';")
        sql("postgres", f"\\set role {role}\n" + (HERE / "role-policy.sql").read_text())
        secret(file, f"postgres://{role}:{password}@postgresql/{db}?sslmode=verify-full&sslrootcert=/run/secrets/ca.pem")
    template = json.loads((EVIDENCE/"read-only.template.json").read_bytes())
    require(len(template["targets"])==11 and all(t["directSql"] and not t["writeEnabled"] and not t.get("tables") and t["admins"]==["1"] and not t["readers"] and "writeFile" not in t for t in template["targets"]),"unexpected read policy")
    # Synthetic databases with distinct read credentials in an internal network.
    for i in range(1,11):
        db, role = f"lab_{i}", f"reader_{i}"
        password = secrets.token_hex(32)
        sql("postgres", f"CREATE DATABASE {db}; CREATE ROLE {role} LOGIN NOINHERIT PASSWORD '{password}';")
        sql("postgres", f"\\set role {role}\n" + (HERE / "role-policy.sql").read_text())
        secret(f"lab_ro_{i}", f"postgres://{role}:{password}@postgresql/{db}?sslmode=verify-full&sslrootcert=/run/secrets/ca.pem")
        sql(db, f"CREATE TABLE public.demo_note(id bigint PRIMARY KEY, note text NOT NULL); INSERT INTO public.demo_note VALUES({i},'other'); GRANT USAGE ON SCHEMA public TO {role}; GRANT SELECT ON public.demo_note TO {role};")
    readonly = temp/"readonly"
    readonly.mkdir(mode=0o700)
    for f in creds.iterdir():
        if f.name != "write":
            other = readonly/f.name
            other.write_bytes(f.read_bytes())
            other.chmod(0o600)
    require(not (readonly/"write").exists(), "writer secret cannot be mounted at cold start")
    ro_vol = volume("readonly")
    prepare(readonly, ro_vol, "10003:10010")
    secret_vol = volume("secrets")
    prepare(creds, secret_vol, "10003:10010")
    sql(control, migrations["control"] + (HERE / "control-grants.sql").read_text())
    sql("demo", migrations["target"] + """
        CREATE TABLE public.demo_note(id bigint PRIMARY KEY, note text NOT NULL UNIQUE);
        INSERT INTO public.demo_note VALUES(42,'待核对'),(44,'secondary');
        CREATE TABLE public.labels(id bigint PRIMARY KEY, note_id bigint NOT NULL, tag varchar(30) NOT NULL);
        INSERT INTO public.labels VALUES(1,42,'A'),(2,42,'B');
        GRANT SELECT(id,note_id,tag) ON public.labels TO sql_ro;
        CREATE FUNCTION public.ql_events(bigint) RETURNS SETOF text AS '$libdir/monitor','ql_events'
          LANGUAGE C VOLATILE STRICT PARALLEL UNSAFE;
        REVOKE ALL ON FUNCTION public.ql_events(bigint) FROM PUBLIC;
        """ + (HERE / "demo-grants.sql").read_text())
    require(sql("demo", "SELECT target,generation FROM ql_console.instance;", "sql_rw") == "demo|1",
            "wrong primary witness")
    sql("demo", "UPDATE ql_console.instance SET generation=2;", "sql_rw", "permission denied")
    sql("demo", "SELECT * FROM ql_console.receipt;", "sql_ro", "permission denied")
    sql(control, "DELETE FROM ql_console.event;", "sql_ctl", "permission denied")
    print("Verified read-only primary witness and restricted grants", flush=True)
    sql("demo", "BEGIN; SELECT ql_console.lock_" + sql("demo", "SELECT 'public.demo_note'::regclass::oid;") + "(); ROLLBACK;", "sql_rw")
    sql("demo", f"SELECT pg_sleep(1.1), '{MARKER}';", "sql_ro")
    sql("demo", f"SET statement_timeout='100ms'; SELECT pg_sleep(1), '{MARKER}';", "sql_ro", "statement timeout")
    events = sql("demo", "SELECT public.ql_events(0);")
    clean(events)
    require(any(json.loads(e)[4] >= 1000000 for e in events.splitlines()), "missing monitored slow query")
    logs(pg)
    print("Verified PG16 monitor slow event and timeout log policy", flush=True)

    proxy = temp / "proxy"
    certificate(proxy, "127.0.0.1", "IP:127.0.0.1")
    (lab / "ca.crt").write_bytes((proxy / "tls.crt").read_bytes())
    conf = (HERE.parent / "nginx.conf").read_text()
    (proxy / "default.conf").write_text(conf.replace("listen 80 default_server;", """
        listen 80 default_server;
        listen 8443 ssl;
        ssl_certificate /tls/tls.crt;
        ssl_certificate_key /tls/tls.key;"""))
    nginx = start("--network", "none", "-v", f"{proxy}:/tls:ro",
                  "-v", f"{proxy}/default.conf:/etc/nginx/conf.d/default.conf:ro", "nginx:1.28-alpine")
    docker("exec", nginx, "nginx", "-t")

    def executor(write, revision):
        cfg = json.loads((EVIDENCE/"read-only.template.json").read_bytes())
        cfg.update(enabled=True, revision=revision, origin=ORIGIN)
        target = cfg["targets"][0]
        target.update(targetId="demo", database="demo",readFile="/run/secrets/read",writeEnabled=write)
        if revision > 1:
            target.update(writeFile="/run/secrets/write")
        for i, extra in enumerate(cfg["targets"][1:],1):
            extra.update(targetId=f"lab_{i}",database=f"lab_{i}",readFile=f"/run/secrets/lab_ro_{i}")
        cold = revision == 1
        path = temp / f"cfg{revision}.json"
        path.write_text(json.dumps(cfg))
        path.chmod(0o644)
        run("python3", "-B", HERE / "check.py", path, "--secrets", readonly if cold else creds)
        cid = start("--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
                    "--network", name, "--memory", "256m", "--cpus", "1", "--pids-limit", "64",
                    "-v", sockets + ":/run/quantlab-sql", "-v", (ro_vol if cold else secret_vol) + ":/run/secrets:ro",
                    "-v", f"{path}:/etc/ql-sql/config.json:ro", image)
        docker("run", "--pull=never", "--rm", "--network", "none", "-v", sockets + ":/sock", ALPINE,
               "sh", "-ec", "for i in $(seq 1 50); do [ -S /sock/console.sock ] && break; sleep .1; done; "
               "test -S /sock/console.sock && test $(stat -c %a /sock/console.sock) = 660")
        return cid

    def gateway(phase, operation=""):
        p = run("docker", "run", "--pull=never", "--rm", "--network", "container:" + nginx,
                "-u", "10002:10010" if phase == "peer" else "10001:10010",
                "-v", sockets + ":/run/quantlab-sql:ro", "-v", f"{lab}:/lab:ro",
                "-e", "GIN_MODE=release", "-e", "QL_SQL_LAB_PHASE=" + phase, "-e", "QL_SQL_LAB_OPERATION=" + operation,
                "-e", "QUANTLAB_SQL_ENABLED=" + ("false" if phase == "disabled" else "true"),
                "-e", "QUANTLAB_SQL_ORIGIN=" + ORIGIN, ALPINE, "/lab/gateway.test",
                "-test.v", "-test.run", "^TestSQLDeployment$", check=False)
        clean(p.stdout + p.stderr)
        if p.returncode or "--- PASS: TestSQLDeployment" not in p.stdout:
            for line in p.stdout.splitlines():
                if "stack_test.go:" in line:
                    print(line)
            raise RuntimeError("Gateway lab failed: " + phase)
        print("Verified phase:", phase, flush=True)
        return p.stdout

    first = executor(False, 1)
    gateway("peer")
    gateway("closed")
    gateway("reader")
    print("Read-only cold start: 11 direct targets, no write credential, ID 2 rejected")
    require(sql("demo", "SELECT count(*) FROM ql_console.receipt;") == "0", "closed target wrote receipts")
    logs(first)
    docker("stop", first)
    second = executor(True, 2)
    gateway("reader")
    gateway("second")
    result = gateway("write")
    operation = re.search(r"joined_operation=([0-9a-f-]{36})", result).group(1)
    sql("demo", "REVOKE SELECT(tag) ON public.labels FROM sql_ro;")
    gateway("revoked", operation)
    require(sql("demo", "SELECT count(*) FROM ql_console.receipt WHERE state='APPLIED';") == "1", "wrong receipt count")
    require(sql("demo", "SELECT note FROM public.demo_note WHERE id=44;") == "secondary", "conflict changed row")
    require(sql(control, "SELECT count(*) FROM ql_console.event WHERE state='CANCELLED';") == "1",
            "confirmation cancellation was not recorded")
    require(sql(control, "SELECT count(*) FROM ql_console.event WHERE state='NOT_COMMITTED';") == "1",
            "constraint error was not recorded")
    for table in ("workspace", "event", "intent", "policy_epoch"):
        clean(sql(control, f"SELECT row_to_json(x) FROM ql_console.{table} x;"))
    clean(sql("demo", "SELECT public.ql_events(0);"))
    logs(second)
    docker("stop", second)
    # Simulate a crash after acceptance in the disposable control DB. While
    # writes are off, reconciliation must seal a missing receipt, never replay.
    sql(control, """
        INSERT INTO ql_console.intent (id,actor,session_hash,policy,target,generation,schema_name,
            table_name,relation_oid,action,expected,grants,request_hash,snapshot_hash,confirmation_hash,
            state,expires_at,accepted_at,next_check)
        SELECT gen_random_uuid(),actor,session_hash,policy,target,generation,schema_name,
            table_name,relation_oid,action,expected,grants,'','','','UNKNOWN',expires_at,clock_timestamp(),clock_timestamp()
        FROM ql_console.intent WHERE state='COMMITTED' LIMIT 1;""")
    third = executor(False, 3)
    for _ in range(24):
        if sql("demo", "SELECT count(*) FROM ql_console.receipt WHERE state='CLOSED';") == "1":
            break
        time.sleep(.6)
    else:
        raise RuntimeError("missing receipt seal during write shutdown")
    require(sql(control, "SELECT count(*) FROM ql_console.intent WHERE state='UNKNOWN';") == "0",
            "unresolved operation after seal")
    require(sql("demo", "SELECT count(*) FROM ql_console.receipt WHERE state='APPLIED';") == "1",
            "operation replayed")
    gateway("closed")
    gateway("reader")
    require(sql("lab_1", "SELECT count(*) FROM public.demo_note WHERE note='other';") == "1", "unexpected secondary write")
    logs(third)
    docker("stop", third)
    print("Verified pending operation resolution with writes disabled", flush=True)
    gateway("offline")
    gateway("disabled")
    require("sql_console request_id=" in logs(nginx), "no proxy log evidence")
    logs(pg)
    print("Verified sanitized proxy, gateway, executor, control DB, PG and monitor outputs")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as tmp, ExitStack() as cleanup:
        test(Path(tmp), cleanup)
