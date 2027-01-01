"""Local-only rehearsal with the accepted package, two scratch containers and synthetic data.
The script accepts no host, service name, network, DSN, database or credentials.
"""
import contextlib
import hashlib
import os
from pathlib import Path
import secrets
import subprocess
import sys
import tarfile
import tempfile
import time

PG = "sha256:f51ef2d1f65ca79c1226b226a86cc91768d1782dafbd825cb9478bd173f2f8b5"
SHA = "0dd119aea27d67e3efc66b63e34e6f121608b03b9988928ecf06fbddf79c3bba"
CTL = "ql_console_control"
ROLE = "sql_ctl"
OWNER = "ql_console_owner"
BUS = "synthetic"
ID = "ql-rehearse-" + secrets.token_hex(8)


def require(value, reason):
    if not value:
        raise RuntimeError(reason)


def run(*argv, data="", reject=None):
    p = subprocess.run(argv, input=data, text=True, capture_output=True, timeout=120)
    if reject:
        require(p.returncode and reject in p.stderr, "unexpected result for negative control: " + reject)
    elif p.returncode:
        # Only generated local inputs. Never print SQL, passwords or keys.
        lines = [s[:160] for s in p.stderr.splitlines() if "password" not in s.lower()
                 and "KEY" not in s and "error:" in s.lower()]
        raise RuntimeError(f"{argv[0]} failed ({p.returncode}) {lines[:2]}")
    return p.stdout.strip()


def docker(*args, **kw):
    return run("docker", *args, **kw)


def shell(cid, script, data="", user="postgres"):
    return docker("exec", "-i", "-u", user, cid, "sh", "-ec", script, data=data)


def start(stack, suffix, *opts):
    name = ID + "-" + suffix
    cid = docker("run", "--rm", "--pull=never", "--platform=linux/amd64", "-d",
                 "--name", name, "--network", ID, "--memory=768m", "--cpus=1", *opts)
    require(len(cid) == 64, "unknown temporary container")
    stack.callback(docker, "stop", "--time", "8", cid)
    return cid


def main(archive):
    require(hashlib.sha256(archive.read_bytes()).hexdigest() == SHA, "wrong accepted package")
    with tarfile.open(archive) as src:
        control = src.extractfile("app/sqlconsole/migrations/control.sql").read().decode()
        target = src.extractfile("app/sqlconsole/migrations/target.sql").read().decode()
        grants = src.extractfile("deploy/production/sql-console/control-grants.sql").read().decode()
        policy = src.extractfile("deploy/production/sql-console/role-policy.sql").read().decode()

    endpoint = os.getenv("DOCKER_HOST") or docker("context", "inspect", "--format",
                                                 "{{.Endpoints.docker.Host}}")
    require(endpoint.startswith("unix://"), "requires local Docker")
    require(docker("image", "inspect", "quantlab-postgres-monitor:e8a86ea",
                   "--format", "{{.Id}}") == PG, "PG image mismatch")
    with contextlib.ExitStack() as stack:
        network = docker("network", "create", "--internal", ID)
        stack.callback(docker, "network", "rm", network)
        require(docker("network", "inspect", ID, "--format", "{{.Internal}}") == "true",
                "non-isolated network")
        pg = start(stack, "pg", "--network-alias", "primary.test",
                   "--tmpfs", "/var/lib/postgresql/data:rw,size=256m",
                   "--tmpfs", "/lab:rw,size=384m", "-e", "POSTGRES_PASSWORD=" + secrets.token_hex(32),
                   PG, "-c", "shared_preload_libraries=monitor", "-c", "compute_query_id=on",
                   "-c", "max_connections=80")
        client = start(stack, "client", "--tmpfs", "/lab:rw,size=4m", "--entrypoint", "sleep",
                       PG, "900")
        for _ in range(100):
            if shell(pg, "pg_isready -h 127.0.0.1 -U postgres >/dev/null && echo ready || :") == "ready":
                break
            time.sleep(0.4)
        else:
            raise RuntimeError("PG not ready")

        def sql(db, statement, port=5432, reject=None):
            return docker("exec", "-i", "-u", "postgres", pg, "psql", "-XAtq", "-v",
                          "ON_ERROR_STOP=1", "-p", str(port), "-d", db, data=statement,
                          reject=reject)

        before = sql("postgres", "SELECT pg_postmaster_start_time()")
        require(sql("postgres", "SHOW ssl; SHOW shared_preload_libraries;") == "off\nmonitor",
                "initial PG configuration")
        print("PG", sql("postgres", "SHOW server_version;"), "monitor preloaded, ssl initially off")
        shell(pg, "chown postgres /lab; chmod 700 /lab", user="root")
        shell(pg, "mkdir /lab/market; chmod 700 /lab/market")
        sql("postgres", "CREATE TABLESPACE ql_market LOCATION '/lab/market';\nCREATE DATABASE synthetic;")
        sql(BUS, """CREATE TABLE sample(id int PRIMARY KEY, note text) TABLESPACE ql_market;
            INSERT INTO sample SELECT i,repeat('synthetic',8) FROM generate_series(1,5000) i;""")

        def restore(label, check):
            # Online PG physical copy with streamed WAL. Never start the copy on the source path.
            dest = "/lab/" + label
            space = dest + "-market"
            shell(pg, f"""
                pg_basebackup -U postgres -D {dest} -X stream -c fast --manifest-checksums=SHA256 \
                  -T /lab/market={space}
                pg_verifybackup {dest}
                test "$(readlink {dest}/pg_tblspc/*)" = {space}
                pg_ctl -D {dest} -l /lab/clone.log -o "-p 5544 -k /lab -c listen_addresses='' \
                  -c shared_preload_libraries=monitor" -w start
            """)

            def clone(db, statement):
                return docker("exec", "-i", "-u", "postgres", pg, "psql", "-XAtq", "-h", "/lab",
                              "-p", "5544", "-v", "ON_ERROR_STOP=1", "-d", db, data=statement)

            try:
                require(clone("postgres", "SHOW listen_addresses;") == "", "clone has a listener")
                require(clone("postgres", "SHOW data_directory;") == dest, "not isolated")
                require(clone(BUS, "SELECT count(*),sum(id) FROM sample;") == "5000|12502500",
                        "data mismatch")
                require(clone("postgres", "SELECT pg_tablespace_location(oid) FROM pg_tablespace "
                              "WHERE spcname='ql_market';") == space, "tablespace mismatch")
                check(clone)
                print(label, "pg_verifybackup and isolated recovery OK; 5000 rows, remapped tablespace")
            finally:
                shell(pg, f"pg_ctl -D {dest} -m fast -w stop")

        def original(clone):
            require(clone("postgres", "SELECT count(*) FROM pg_database WHERE datname='ql_console_control'")
                    == "0", "pre-change backup incorrect")
            require(clone("postgres", "SHOW ssl;") == "off", "old TLS state")

        restore("previous", original)

        # Generate a one-day synthetic certificate. Never read any operator CA or host key.
        with tempfile.TemporaryDirectory() as td:
            tmp = Path(td)
            cfg = tmp / "req"
            cfg.write_text("[req]\ndistinguished_name=dn\nprompt=no\nx509_extensions=v3\n"
                           "[dn]\nCN=primary.test\n[v3]\nsubjectAltName=DNS:primary.test\n"
                           "basicConstraints=CA:true\n")
            run("openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "1",
                "-config", cfg, "-keyout", tmp / "key", "-out", tmp / "crt")
            for name, to in [("key", "tls.key"), ("crt", "tls.crt")]:
                shell(pg, "umask 077; cat > \"$PGDATA/" + to + "\"", (tmp / name).read_text())
            shell(client, "umask 077; cat >/lab/ca.pem", (tmp / "crt").read_text(), "root")

        password = secrets.token_hex(24)
        shell(client, "umask 077; cat >/lab/pgpass", "*:*:*:sql_ctl:" + password + "\n", "root")
        # The client can connect only by verified TLS from this one isolated node.
        addr = docker("inspect", "-f", "{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}", client)
        require(len(addr.split(".")) == 4 and addr.replace(".", "").isdigit(), "missing client address")
        hba = ("local all sql_ctl reject\n"
               f"hostssl ql_console_control sql_ctl {addr}/32 scram-sha-256\n"
               "host all sql_ctl all reject\n")
        shell(pg, """cd "$PGDATA"; umask 077
            cp -p pg_hba.conf /lab/original.hba
            cp -p postgresql.conf /lab/original.conf
            cat - /lab/original.hba >pg_hba.conf
            printf "\\nssl=on\\nssl_cert_file='tls.crt'\\nssl_key_file='tls.key'\\n" >>postgresql.conf
            """, hba)

        def reload(expect):
            require(sql("postgres", "SELECT pg_reload_conf()") == "t", "reload rejected")
            for _ in range(20):
                if sql("postgres", "SHOW ssl") == expect:
                    break
                time.sleep(0.2)
            require(sql("postgres", "SHOW ssl") == expect, "incorrect TLS status")
            require(sql("postgres", "SELECT pg_postmaster_start_time()") == before,
                    "postmaster changed")
            require(sql("postgres", "SELECT count(*) FROM pg_hba_file_rules WHERE error IS NOT NULL")
                    == "0", "invalid HBA")
            require(sql(BUS, "SELECT count(*) FROM sample;") == "5000", "fixture unavailable")

        reload("on")
        sql("postgres", f"""CREATE ROLE {OWNER} NOLOGIN NOINHERIT;
            CREATE ROLE {ROLE} NOLOGIN NOINHERIT;
            CREATE DATABASE ql_console_control OWNER {OWNER} ALLOW_CONNECTIONS false;
            REVOKE ALL ON DATABASE ql_console_control FROM PUBLIC;
            GRANT CONNECT ON DATABASE ql_console_control TO {ROLE};
            ALTER DATABASE ql_console_control ALLOW_CONNECTIONS true;
            """)
        sql(CTL, f"SET ROLE {OWNER};\n" + control + "\n" + grants)
        sql("postgres", "\\set role sql_ctl\n" + policy)
        sql("postgres", f"SET password_encryption='scram-sha-256'; ALTER ROLE {ROLE} LOGIN PASSWORD '{password}';")

        def connect(statement, db=CTL, tls="verify-full", host="primary.test", reject=None):
            return docker("exec", "-i", "-e", "PGPASSFILE=/lab/pgpass", "-e", "PGSSLMODE="+tls,
                          "-e", "PGSSLROOTCERT=/lab/ca.pem", client, "psql", "-XAtq",
                          "-v", "ON_ERROR_STOP=1", "-h", host, "-U", ROLE, "-d", db, data=statement,
                          reject=reject)

        require(connect("SELECT ssl FROM pg_stat_ssl WHERE pid=pg_backend_pid();") == "t", "TLS missing")
        require(connect("SELECT count(*) FROM ql_console.event;") == "0", "audit read")
        connect("SELECT 1;", tls="disable", reject="rejects connection")
        connect("SELECT 1;", db=BUS, reject="rejects connection")
        connect("DELETE FROM ql_console.event;", reject="permission denied")
        connect("UPDATE ql_console.event SET state='FAILED';", reject="permission denied")
        connect("CREATE TEMP TABLE bad(n int);", reject="permission denied")
        server_ip = docker("inspect", "-f", "{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}", pg)
        connect("SELECT 1;", host=server_ip, reject="does not match host name")
        print("reload without restart; verified TLS, DNS; refused wrong host, plaintext, business DB, audit UPDATE/DELETE and TEMP")
        # Only this synthetic target gets an APPLIED receipt.
        sql(BUS, target)
        token = "11111111-2222-3333-4444-555555555555"
        sql(BUS, f"""BEGIN;
            INSERT INTO ql_console.instance(target,generation) VALUES('synthetic',1);
            UPDATE sample SET note='after' WHERE id=1;
            INSERT INTO ql_console.receipt(id,actor,target,generation,schema_name,table_name,
                relation_oid,action,expected,state) VALUES('{token}','lab','synthetic',1,'public',
                'sample','sample'::regclass,'UPDATE',1,'APPLIED'); COMMIT;""")
        connect(f"""INSERT INTO ql_console.event(id,actor,target,policy,schema_name,table_name,
            action,state,affected,grants,request_id,elapsed_ms) VALUES('{token}','lab','synthetic',
            'v1','public','sample','UPDATE','COMMITTED',1,'{{}}','{token}',8);""")

        def updated(clone):
            require(clone(BUS, "SELECT count(*) FROM sample WHERE note='after'") == "1", "changed row")
            require(clone(BUS, "SELECT id,state FROM ql_console.receipt") == token+"|APPLIED",
                    "receipt mismatch")
            require(clone(CTL, "SELECT id,state FROM ql_console.event") == token+"|COMMITTED",
                    "audit mismatch")
            require(clone(CTL, "SELECT has_table_privilege('sql_ctl','ql_console.event','INSERT'),"
                          "has_table_privilege('sql_ctl','ql_console.event','UPDATE'),"
                          "has_database_privilege('sql_ctl','ql_console_control','TEMP')")
                    == "t|f|f", "role mismatch")

        restore("postchange", updated)
        print("control permissions, event COMMITTED, APPLIED receipt and changed row match")
        sql("postgres", "ALTER ROLE sql_ctl NOLOGIN;")
        shell(pg, 'cd "$PGDATA"; cp -p /lab/original.hba pg_hba.conf; cp -p /lab/original.conf postgresql.conf')
        reload("off")
        print("TLS/HBA settings restored; role inactive; no postmaster restart")


if __name__ == "__main__":
    main(Path(sys.argv[1]))
    print("PASS disposable lab only; production backup, accounts and TLS not changed")

