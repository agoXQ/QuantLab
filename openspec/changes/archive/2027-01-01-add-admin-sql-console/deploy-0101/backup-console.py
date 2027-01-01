#!/usr/bin/env python3
"""Restricted pre-change rollback archive for the QuantLab SQL console.

Run from an approved Linux release controller with python3 -I -B:
 create sql-<backend>-<web>-<nn> --lock-fds FD1 FD2 FD3
 verify sql-<backend>-<web>-<nn>
 compare sql-<backend>-<web>-<nn> [--lock-fds FD1 FD2 FD3]
Create and compare inspect live services through read-only queries. Pass
three already exclusively flocked file descriptions via subprocess pass_fds
for creation and deployment checks. Without locks compare is advisory only.
The controller must separately check approvals, versions, workload and rollback
authority. Use a new batch for every attempt. No fallback to plaintext.

Provision two independent 32-byte random keys as one 128-character lowercase
hex line in /etc/quantlab-backup-keys/<batch>.key (root:root, 0700/0600)
through the operator's secure key lifecycle, separately from ciphertext.
The program does not provision keys. Escrow/recovery is an operator check.

verify authenticates before decrypting, then reads every member in memory.
compare verifies first, then tests the original pre-change state for drift.
No mode extracts or executes archive contents or restores data.
This is a configuration and metadata recovery point, not a business database
backup, a live rollback, a snapshot across databases or a write-enable check.
The first-install guard accepts only the verified PG16.16 startup/config
max_connections discrepancy. Never change or reload PostgreSQL from here.
Original shared environment/MCP secrets must remain in place. Only file
metadata and digests for the three environment files enter the ciphertext.
"""
import argparse
import datetime
import hashlib
import hmac
import io
import json
import os
from pathlib import Path, PurePosixPath
import re
import resource
import socket
import stat
import subprocess
import sys
import tarfile


HOST = "VM-0-11-ubuntu"
PG = "quantlab-production-postgresql-1"
PG_IMAGE = "sha256:f51ef2d1f65ca79c1226b226a86cc91768d1782dafbd825cb9478bd173f2f8b5"
DBS = tuple("quantlab_" + x for x in (
    "backtest", "community", "formula", "market_data", "mcp", "notification",
    "platform", "portfolio", "strategy", "training", "user"))
LOCKS = ("/run/quantlab-install.lock", "/run/quantlab-release.lock",
         "/run/lock/quantlab-formula-release.lock")
ROOT = Path("/opt/quantlab/backups")
KEYS = Path("/etc/quantlab-backup-keys")
WEB = Path("/var/www/quantlab/current")
PGDATA = "/var/lib/postgresql/data"
PG_VOLUME = "quantlab-production_postgres-data"
GATEWAY_ENV = ("/opt/quantlab/.env", "/etc/quantlab-forward/common.env",
               "/etc/quantlab-mcp/gateway.env")
FIXED_FILES = (
    "/opt/quantlab/deploy/production/compose.yml",
    "/opt/quantlab/deploy/production/compose.db-monitor.yaml",
    "/opt/quantlab/logging/compose.db-monitor.yaml",
    "/etc/nginx/nginx.conf", "/etc/nginx/conf.d/quantlab.conf",
    "/etc/nginx/conf.d/quantlab-mcp.conf", "/etc/quantlab-mcp/public.inc",
    "/etc/nginx/conf.d/quantlab-grafana.conf", "/etc/nginx/conf.d/quantlab-grafana-acme.conf")
PG_FILES = ("postgresql.conf", "pg_hba.conf", "pg_ident.conf", "postgresql.auto.conf")
OPENSSL = "/usr/bin/openssl"
MAX_FILE = 128 * 1024 * 1024
MAX_TOTAL = 256 * 1024 * 1024
MAX_RECORDS = 6000
FORMAT = "quantlab-sql-config-v2"
ENV = {"PATH": "/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL": "C", "HOME": "/nonexistent"}


class Refused(Exception):
    pass


def require(condition, reason):
    if not condition:
        raise Refused(reason)


def valid_batch(batch):
    require(re.fullmatch(r"sql-[0-9a-f]{7,40}-[0-9a-f]{7,40}-[0-9]{2}", batch),
            "invalid batch")


def valid_name(name):
    p = PurePosixPath(name)
    require(p.parts and not p.is_absolute() and ".." not in p.parts and str(p) == name
            and "\\" not in name and name.isprintable(), "invalid archive path")


def enc(value):
    return (json.dumps(value, sort_keys=True, ensure_ascii=True, separators=(",", ":")) + "\n").encode()


def sha(data):
    return hashlib.sha256(data).hexdigest()


def stable_digest(value):
    return sha(enc(value))


def match_state(before, after):
    require(stable_digest(before) == stable_digest(after), "source metadata drift")


def verify_locks(fds):
    require(len(fds) == 3 and len(set(fds)) == 3 and min(fds) > 2, "invalid lock descriptors")
    for fd, name in zip(fds, LOCKS):
        a, b = os.fstat(fd), os.lstat(name)
        require(stat.S_ISREG(b.st_mode) and os.path.samestat(a, b), "wrong lock identity")
        # Inspect the actual open file description. Never take or release the lock ourselves.
        info = Path(f"/proc/self/fdinfo/{fd}").read_text()
        require(re.search(r"^lock:\s+\d+:\s+FLOCK\s+ADVISORY\s+WRITE\s+\d+\s+", info, re.M),
                "missing exclusive lock")


def directory(path, private=False):
    require(path.is_absolute() and path.resolve(strict=True) == path, "directory alias")
    s = path.lstat()
    require(stat.S_ISDIR(s.st_mode) and s.st_uid == 0 and not s.st_mode & 0o022,
            "unsafe directory")
    if private:
        require(s.st_gid == 0 and stat.S_IMODE(s.st_mode) == 0o700, "private directory mode")


def read_file(path, *, private=False, limit=MAX_FILE):
    require(path.is_absolute() and path.resolve(strict=True) == path, "file alias")
    fd = os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    with os.fdopen(fd, "rb") as f:
        s = os.fstat(fd)
        require(stat.S_ISREG(s.st_mode) and s.st_size <= limit, "invalid file size or type")
        if private:
            require(s.st_nlink == 1 and s.st_uid == s.st_gid == 0 and
                    stat.S_IMODE(s.st_mode) == 0o600, "private file permissions")
        data = f.read(s.st_size + 1)
        t = os.fstat(fd)
        require(len(data) == s.st_size and (s.st_ctime_ns, s.st_mtime_ns) ==
                (t.st_ctime_ns, t.st_mtime_ns) and os.path.samestat(s, path.lstat()), "file drift")
        return data, s


def write_once(path, data):
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600)
    with os.fdopen(fd, "wb") as f:
        f.write(data)
        f.flush()
        os.fsync(fd)


def sync_dir(path):
    fd = os.open(path, os.O_DIRECTORY | os.O_RDONLY | os.O_NOFOLLOW)
    try:
        os.fsync(fd)
    finally:
        os.close(fd)


def valid_material(data):
    require(re.fullmatch(rb"[a-f0-9]{128}\n?", data) and data[:64] != data[64:128],
            "invalid material")
    return data[:128]


def cipher(body, key, decrypt=False):
    reader, writer = os.pipe()
    try:
        with os.fdopen(writer, "wb") as w:
            w.write(key[:64] + b"\n")
        result = subprocess.run(
            [OPENSSL, "enc", "-aes-256-cbc", "-d" if decrypt else "-e", "-salt", "-pbkdf2",
             "-iter", "600000", "-md", "sha256", "-pass", f"fd:{reader}"],
            pass_fds=(reader,), input=body, capture_output=True, env=ENV, timeout=120)
        require(result.returncode == 0 and result.stdout, "cipher operation failed")
        return result.stdout
    finally:
        os.close(reader)


def receipt_for(batch, key, archive):
    signed = {"format": FORMAT, "batch": batch, "host": HOST,
              "bytes": len(archive), "sha256": sha(archive)}
    signed["mac"] = hmac.digest(bytes.fromhex(key[64:].decode("ascii")), enc(signed), "sha256").hex()
    return enc(signed)


def seal(batch, key, plain):
    valid_batch(batch)
    key = valid_material(key)
    archive = cipher(plain, key)
    require(len(archive) <= MAX_TOTAL, "ciphertext too large")
    return archive, receipt_for(batch, key, archive)


def unseal(batch, key, archive, receipt):
    valid_batch(batch)
    key = valid_material(key)
    require(hmac.compare_digest(receipt, receipt_for(batch, key, archive)),
            "authentication failed")
    return verify_manifest(batch, cipher(archive, key, decrypt=True))


def description(m, data):
    return dict(uid=m.uid, gid=m.gid, mode=m.mode, mtime=m.mtime, size=m.size, sha256=sha(data))


class Writer:
    def __init__(self, batch, *, manifest_only=False):
        valid_batch(batch)
        self.batch = batch
        self.entries = {}
        self.total = 0
        self.buf = None if manifest_only else io.BytesIO()
        self.tar = None if manifest_only else tarfile.open(fileobj=self.buf, mode="w:gz", compresslevel=1)

    def record(self, name, data, source=None):
        valid_name(name)
        self.total += len(data)
        require(name not in self.entries and len(self.entries) < MAX_RECORDS
                and self.total <= MAX_TOTAL and len(data) <= MAX_FILE, "archive duplicate or size")
        m = tarfile.TarInfo(name)
        m.mode = 0o600
        if source is not None:
            m.uid, m.gid = source.st_uid, source.st_gid
            m.mode, m.mtime = stat.S_IMODE(source.st_mode), int(source.st_mtime)
        m.size = len(data)
        if self.tar is not None:
            self.tar.addfile(m, io.BytesIO(data))
        self.entries[name] = description(m, data)

    def file(self, path, name):
        self.record(name, *read_file(path))

    def finish(self):
        require(self.tar is not None, "read-only manifest")
        meta = enc(dict(format=FORMAT, host=HOST, batch=self.batch, entries=self.entries,
                        utc=datetime.datetime.now(datetime.timezone.utc).isoformat()))
        self.record("manifest.json", meta)
        self.tar.close()
        return self.buf.getvalue()


def verify_manifest(batch, plain):
    seen, expected, total = {}, None, 0
    with tarfile.open(fileobj=io.BytesIO(plain), mode="r:gz") as tf:
        for m in tf:
            valid_name(m.name)
            total += m.size
            require(m.type in (tarfile.REGTYPE, tarfile.AREGTYPE) and not m.sparse
                    and m.name not in seen and expected is None and 0 <= m.size <= MAX_FILE
                    and total <= MAX_TOTAL and len(seen) < MAX_RECORDS, "archive member refused")
            with tf.extractfile(m) as stream:
                data = stream.read(m.size + 1)
            require(len(data) == m.size, "incomplete member")
            if m.name == "manifest.json":
                obj = json.loads(data)
                require(obj["format"] == FORMAT and obj["host"] == HOST
                        and obj["batch"] == batch, "invalid manifest")
                expected = obj["entries"]
            else:
                seen[m.name] = description(m, data)
    require(seen and seen == expected, "archive manifest mismatch")
    return seen


def command(*args, data=b""):
    p = subprocess.run(args, input=data, capture_output=True, env=ENV, timeout=30)
    require(p.returncode == 0, "read-only inventory command failed")
    return p.stdout


def docker(*cmd, data=b""):
    return command("/usr/bin/docker", "--host", "unix:///var/run/docker.sock", *cmd, data=data)


def catalog(db, query):
    require(db in DBS or db == "postgres", "unexpected database")
    statement = ("BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY; "
                 "SET LOCAL search_path=pg_catalog; " + query + ";\nROLLBACK;\n")
    result = docker("exec", "-i", "-e", "PGOPTIONS=-c default_transaction_read_only=on "
                    "-c statement_timeout=5000 -c lock_timeout=300 -c idle_in_transaction_session_timeout=5000",
                    PG, "psql", "-qXAtw", "-v", "ON_ERROR_STOP=1", "-U", "quantlab", "-d", db,
                    data=statement.encode())
    return [json.loads(line) for line in result.splitlines()]


# No pg_authid, password verifiers, database rows or query text.
SETTINGS = """
SELECT json_build_object('primary',NOT pg_is_in_recovery(),'start',pg_postmaster_start_time(),
 'data',current_setting('data_directory'),'config',current_setting('config_file'),
 'hba',current_setting('hba_file'),'ident',current_setting('ident_file'),
 'ssl',current_setting('ssl'),'preload',current_setting('shared_preload_libraries'),
 'dbs',(SELECT array_agg(datname ORDER BY datname COLLATE "C") FROM pg_database
         WHERE left(datname,9)='quantlab_'),
 'control',(SELECT count(*) FROM pg_database WHERE datname='ql_console_control'),
 'roles',(SELECT count(*) FROM pg_roles WHERE rolname ~ '^(ql_)?sql_|^ql_console'),
 'sources',(SELECT array_agg(f ORDER BY f) FROM (SELECT DISTINCT sourcefile f
            FROM pg_file_settings WHERE sourcefile IS NOT NULL) a),
 'server_version_num',current_setting('server_version_num'),
 'hba_errors',(SELECT count(*) FROM pg_hba_file_rules WHERE error IS NOT NULL),
 'file_errors',(SELECT count(*) FROM pg_file_settings WHERE error IS NOT NULL),
 'max_file',(SELECT json_agg(row_to_json(f)) FROM
             (SELECT sourcefile,sourceline,name,setting,applied,error
              FROM pg_file_settings WHERE name='max_connections' ORDER BY seqno) f),
 'max_live',(SELECT row_to_json(l) FROM
             (SELECT name,setting,source,context,pending_restart
              FROM pg_settings WHERE name='max_connections') l),
 'pending',(SELECT array_agg(name ORDER BY name) FROM pg_settings WHERE pending_restart))
"""

GLOBAL = """
SELECT row_to_json(r) FROM (
 SELECT oid,rolname,rolsuper,rolinherit,rolcreaterole,rolcreatedb,rolcanlogin,
        rolreplication,rolconnlimit,rolvaliduntil,rolbypassrls,rolconfig
 FROM pg_roles ORDER BY oid) r;
SELECT row_to_json(r) FROM (SELECT * FROM pg_auth_members ORDER BY roleid,member,grantor) r;
SELECT row_to_json(r) FROM (SELECT * FROM pg_db_role_setting ORDER BY setdatabase,setrole) r;
SELECT row_to_json(r) FROM (SELECT oid,datname,datdba,datacl FROM pg_database ORDER BY oid) r;
SELECT row_to_json(r) FROM (SELECT oid,spcname,spcowner,spcacl,pg_tablespace_location(oid) AS location
 FROM pg_tablespace ORDER BY oid) r;
SELECT row_to_json(r) FROM (SELECT name,setting,source,sourcefile,sourceline,context,pending_restart
 FROM pg_settings WHERE name IN ('ssl','ssl_cert_file','ssl_key_file','ssl_ca_file',
 'ssl_min_protocol_version','hba_file','ident_file','config_file','shared_preload_libraries')
 ORDER BY name) r
"""

OBJECTS = """
SELECT row_to_json(r) FROM (SELECT oid,nspname,nspowner,nspacl FROM pg_namespace
 WHERE nspname !~ '^pg_(temp|toast)' ORDER BY oid) r;
SELECT row_to_json(r) FROM (SELECT * FROM pg_default_acl ORDER BY oid) r;
SELECT row_to_json(r) FROM (SELECT c.oid,n.nspname,c.relname,c.relkind,c.relowner,c.relacl
 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
 WHERE c.relpersistence<>'t' AND n.nspname !~ '^pg_(temp|toast)'
 AND (c.relkind IN ('r','p','S','v','m','f') OR c.relacl IS NOT NULL) ORDER BY c.oid) r;
SELECT row_to_json(r) FROM (SELECT a.attrelid,a.attnum,a.attname,a.attacl
 FROM pg_attribute a JOIN pg_class c ON c.oid=a.attrelid
 WHERE a.attacl IS NOT NULL AND c.relpersistence<>'t' ORDER BY a.attrelid,a.attnum) r;
SELECT row_to_json(r) FROM (SELECT oid,pronamespace,proname,proargtypes,proowner,proacl
 FROM pg_proc WHERE proacl IS NOT NULL ORDER BY oid) r;
SELECT row_to_json(r) FROM (SELECT oid,typnamespace,typname,typowner,typacl
 FROM pg_type WHERE typacl IS NOT NULL ORDER BY oid) r
"""


def validate_settings(s):
    require(s["server_version_num"] == "160016" and s["hba_errors"] == 0 and
            s["file_errors"] == 1 and s["pending"] == ["max_connections"] and
            s["max_file"] == [dict(sourcefile=PGDATA + "/postgresql.conf", sourceline=65,
                                   name="max_connections", setting="100", applied=False,
                                   error="setting could not be applied")] and
            s["max_live"] == dict(name="max_connections", setting="80", source="command line",
                                  context="postmaster", pending_restart=True),
            "unexpected PG configuration condition")


def startup_metadata(args):
    require(isinstance(args, list) and all(isinstance(x, str) for x in args), "bad PG arguments")
    matches = [i for i, arg in enumerate(args) if re.search(r"max[_-]connections|^-N", arg, re.I)]
    require(len(matches) == 1 and matches[0] > 0 and
            args[matches[0] - 1:matches[0] + 1] == ["-c", "max_connections=80"],
            "unexpected PG startup override")
    return dict(index=matches[0], value=args[matches[0]], args_sha256=stable_digest(args))


def pg_volume(mounts):
    pgdata = [m for m in mounts if m["Destination"] == PGDATA]
    require(len(pgdata) == 1 and pgdata[0].get("Type") == "volume" and
            pgdata[0].get("Name") == PG_VOLUME and pgdata[0]["RW"] is True,
            "unexpected PG data volume")
    mountpoint = json.loads(docker("volume", "inspect", "-f", "{{json .Mountpoint}}", PG_VOLUME))
    require(isinstance(mountpoint, str) and mountpoint.startswith("/") and
            pgdata[0]["Source"] == mountpoint, "unexpected PG volume mountpoint")
    valid_name(mountpoint[1:])
    return dict(name=PG_VOLUME, mountpoint=mountpoint)


def inventory():
    s, = catalog("postgres", SETTINGS)
    validate_settings(s)
    require(s["primary"] and s["data"] == PGDATA and s["ssl"] == "on"
            and s["control"] == 1 and s["roles"] == 19
            and tuple(s["dbs"]) == DBS and s["preload"] == "monitor",
            "not the prepared state")
    data = {"settings": s, "global": catalog("postgres", GLOBAL)}
    require(data["global"], "missing global metadata")
    require(catalog("postgres","SELECT to_json(count(*)=19 AND bool_and(NOT rolcanlogin)) FROM pg_roles WHERE rolname ~ '^(sql_(ctl$|ro_|rw_)|ql_console_owner$)'")==[True],"live roles")
    for db in DBS:
        writable = db in ('quantlab_backtest', 'quantlab_formula', 'quantlab_market_data', 'quantlab_notification', 'quantlab_strategy', 'quantlab_user')
        require(catalog(db, "SELECT to_json(to_regnamespace('ql_console') IS NOT NULL)") == [writable],
                "unexpected namespace")
        data["acl-" + db] = catalog(db, OBJECTS)
        require(data["acl-" + db], "missing object metadata")
    containers, nets = {}, set()
    for name in (PG, "quantlab-logging-db-monitor-1", "quantlab-logging-db-collector-1",
                 "quantlab-logging-ops-query-1"):
        obj = {}
        for field in ("Id", "Image", "Mounts", "NetworkSettings.Networks", "State.Running"):
            raw = docker("inspect", "--type=container", "-f", "{{json ." + field + "}}", name)
            obj[field] = json.loads(raw)
        require(obj["State.Running"], "expected container stopped")
        containers[name] = obj
        nets.update(obj["NetworkSettings.Networks"])
    pg = containers[PG]
    pg["startup"] = startup_metadata(json.loads(
        docker("inspect", "--type=container", "-f", "{{json .Args}}", PG)))
    require(pg["Image"] == PG_IMAGE and {"quantlab-production_default", "quantlab-pg-monitor", "quantlab-sql-pg"}
            == set(pg["NetworkSettings.Networks"]),
            "database or monitor changed")
    pg["volume"] = pg_volume(pg["Mounts"])
    require(any(m["Destination"] == "/ql-market" and m["Source"] == "/srv/quantlab-data/pg-market"
                and m["RW"] for m in pg["Mounts"]), "unexpected PG market mount")
    require(not docker("ps","-aq","--filter","name=^/quantlab-sql-console$").strip() and
            docker("network","inspect","quantlab-sql-pg","-f","{{.Internal}} {{len .Containers}}").strip()==b"true 1",
            "unexpected SQL client")
    data["containers"] = containers
    data["networks"] = {}
    for name in sorted(nets):
        obj = json.loads(docker("network", "inspect", name))[0]
        data["networks"][name] = {k: obj[k] for k in ("Id", "Name", "Driver", "Internal", "IPAM")}
    require(any(x.get("spcname") == "ql_market" and x.get("location") == "/ql-market/space"
                for x in data["global"]), "market tablespace changed")
    return data


def pg_configuration(w, settings):
    # Only ordinary files directly beneath the confirmed PGDATA. A custom or
    # nested include layout needs a reviewed extension of this inventory.
    names = {settings[k] for k in ("config", "hba", "ident")}
    require(names == {PGDATA + "/" + n for n in ("postgresql.conf", "pg_hba.conf", "pg_ident.conf")},
            "unexpected PG configuration layout")
    names.update(settings["sources"] or [])
    names.add(PGDATA + "/postgresql.auto.conf")
    for p in sorted(names):
        require(re.fullmatch(PGDATA + r"/[a-zA-Z0-9_-][a-zA-Z0-9_.-]*\.conf", p),
                "unreviewed PostgreSQL config path")
        check = ('test ! -L "$1" && test -f "$1" && test ! -L "$2" && '
                 'stat -c "%u %g %a %s %Y %i" "$1"')
        args = ("exec", "-u", "postgres", PG, "sh", "-ec", check, "config", p, PGDATA)
        before = docker(*args)
        uid, gid, mode, size, mtime, inode = before.decode().split()
        require(0 < int(size) <= 8 * 1024 * 1024, "PG configuration size")
        body = docker("exec", "-u", "postgres", PG, "cat", p)
        require(len(body) == int(size) and before == docker(*args), "PG configuration drift")
        if p in (settings["hba"], settings["ident"]):
            require(not re.search(rb"(?m)^\s*include(?:_dir|_if_exists)?\s|^[^#\n]*[\s,]@", body),
                    "PG access file has an unreviewed dependency")
        w.record("pg/" + Path(p).name, body)
        w.record("meta/" + Path(p).name + ".json", enc(dict(path=p, mode=mode, uid=uid, gid=gid,
                                                            mtime=mtime, inode=inode)))


def environment_files(unit_properties):
    paths = [line for line in unit_properties.splitlines() if line.startswith("EnvironmentFiles=")]
    require(paths == ["EnvironmentFiles=" + p + " (ignore_errors=no)" for p in GATEWAY_ENV],
            "unexpected gateway environment files")


def environment_metadata():
    result = {}
    for path in GATEWAY_ENV:
        data, s = read_file(Path(path), limit=512 * 1024)
        result[path] = dict(sha256=sha(data), size=s.st_size, uid=s.st_uid, gid=s.st_gid,
                            mode=stat.S_IMODE(s.st_mode), mtime_ns=s.st_mtime_ns,
                            ctime_ns=s.st_ctime_ns, inode=s.st_ino, device=s.st_dev)
        del data
    return result


def host_state(w):
    files = {Path(x) for x in FIXED_FILES}
    sql = Path("/etc/quantlab/sql-console")
    directory(sql,private=True)
    cold,attrs=read_file(sql/"config-cold.json")
    require(set(os.listdir(sql))=={"secrets","config-cold.json"} and set(os.listdir(sql/"secrets"))=={"ca.pem","hmac"}
            and sha(cold)=="335e011285a381cd34f996c72a042fdec91d72ad39ef13107277c39a9ec79694" and
            (attrs.st_uid,attrs.st_gid,stat.S_IMODE(attrs.st_mode),attrs.st_nlink)==(10003,10010,0o600,1)
            and not os.listdir("/run/quantlab-sql"),"prepared state changed")
    w.record("meta/cold.json",cold)
    absent = ["/etc/quantlab/sql-console/config.json","/etc/quantlab/sql-console/gateway.env",
              "/etc/quantlab/gateway.env","/etc/quantlab-gateway","/run/quantlab-sql/console.sock"]
    require(all(not os.path.lexists(p) for p in absent), "existing SQL host configuration")
    w.record("meta/absent.json", enc(absent))
    for service in ("gateway", "user"):
        unit = "quantlab@" + service + ".service"
        args = ("/usr/bin/systemctl", "show", unit, "--all",
                "--property=FragmentPath,DropInPaths,User,Group,SupplementaryGroups,"
                "EnvironmentFiles,ActiveState,MainPID,NRestarts")
        raw = command(*args)
        if service == "gateway":
            environment_files(raw.decode())
            w.record("meta/environment.json", enc(environment_metadata()))
        props = dict(line.split("=", 1) for line in raw.decode().splitlines())
        binary = Path("/opt/quantlab/bin") / service
        require(props["ActiveState"] == "active" and int(props["MainPID"]) > 1 and
                binary.samefile("/proc/" + props["MainPID"] + "/exe"), "service binary drift")
        files.update((binary, Path("/opt/quantlab/config") / (service + ".yaml")))
        for p in [props["FragmentPath"]] + props["DropInPaths"].split():
            require(re.fullmatch(r"/(?:etc|run|usr/lib)/systemd/system/[A-Za-z0-9@._/-]+", p)
                    and ".." not in Path(p).parts, "unexpected unit path")
            files.add(Path(p))
        w.record("meta/" + service + ".unit", command("/usr/bin/systemctl", "cat", unit))
        w.record("meta/" + service + ".properties", raw)
        w.record("meta/" + service + ".identity", command("/usr/bin/id", props["User"]))
    w.record("meta/timers", command("/usr/bin/systemctl", "list-timers", "--all",
                                    "--no-legend", "--no-pager", "quantlab-*"))
    for path in sorted(files):
        w.file(path, "host/" + str(path.relative_to("/")))
    require(WEB.is_symlink(), "missing web link")
    web = WEB.resolve(strict=True)
    require(web.parent == WEB.parent / "releases" and web.is_dir() and
            re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9._-]*", web.name), "unexpected web release")
    w.record("meta/web.json", enc({"link": os.readlink(WEB), "resolved": str(web)}))
    for path in sorted(web.rglob("*")):
        require(not path.is_symlink(), "web symlink")
        if not path.is_dir():
            w.file(path, "web/" + path.relative_to(web).as_posix())
    require(WEB.resolve(strict=True) == web and "web/index.html" in w.entries, "web drift")
    return web


def capture(w):
    initial = inventory()
    for name, value in initial.items():
        w.record("meta/" + name + ".json", enc(value))
    pg_configuration(w, initial["settings"])
    web = host_state(w)
    match_state(initial, inventory())
    require(w.entries["meta/environment.json"]["sha256"] == stable_digest(environment_metadata()),
            "gateway environment drift")
    # The settings view alone would not detect edits to comments or to the HBA.
    for name, meta in w.entries.items():
        if name.startswith("pg/"):
            body = docker("exec", "-u", "postgres", PG, "cat", PGDATA + "/" + name[3:])
            require(meta["sha256"] == sha(body), "PG file drift")
        elif name.startswith(("host/", "web/")):
            path = Path("/") / name[5:] if name.startswith("host/") else web / name[4:]
            body, source = read_file(path)
            require((meta["sha256"], meta["uid"], meta["gid"], meta["mode"]) ==
                    (sha(body), source.st_uid, source.st_gid, stat.S_IMODE(source.st_mode)),
                    "host file drift")
    require(WEB.resolve(strict=True) == web, "web changed")


def first_install(batch, fds, dest, key):
    verify_locks(fds)
    require(not os.path.lexists(dest), "batch path exists")
    require(os.statvfs(ROOT).f_bavail * os.statvfs(ROOT).f_frsize > MAX_TOTAL + 512 * 1024 * 1024,
            "insufficient backup space")
    w = Writer(batch)
    capture(w)
    plain = w.finish()
    expected = dict(w.entries)
    del expected["manifest.json"]
    del w
    archive, receipt = seal(batch, key, plain)
    del plain
    verify_locks(fds)
    dest.mkdir(mode=0o700)
    directory(dest, private=True)
    sync_dir(ROOT)
    write_once(dest / "config.tar.gz.enc", archive)
    write_once(dest / "auth.json", receipt)
    sync_dir(dest)
    del archive
    verified = readback(batch, dest, key)
    require(verified == expected, "readback differs from captured state")
    verify_locks(fds)
    # The completion marker is last. Interrupted attempts cannot be reused.
    write_once(dest / "complete", (sha(receipt) + "\n").encode("ascii"))
    sync_dir(dest)


def required_members():
    required = {"meta/web.json", "meta/settings.json", "meta/global.json", "meta/containers.json",
                "meta/networks.json", "meta/absent.json", "meta/timers", "web/index.html",
                "meta/environment.json"}
    required.update("host" + path for path in FIXED_FILES)
    required.update("meta/acl-" + db + ".json" for db in DBS)
    for service in ("gateway", "user"):
        required.add("host/opt/quantlab/bin/" + service)
        required.add("host/opt/quantlab/config/" + service + ".yaml")
        required.update("meta/" + service + ext for ext in (".unit", ".properties", ".identity"))
    for name in PG_FILES:
        required.update(("pg/" + name, "meta/" + name + ".json"))
    return required


def readback(batch, dest, key, complete=False):
    directory(dest, private=True)
    receipt = read_file(dest / "auth.json", private=True, limit=1024)[0]
    if complete:
        marker = read_file(dest / "complete", private=True, limit=96)[0]
        require(marker == (sha(receipt) + "\n").encode("ascii"), "incomplete batch")
    body = read_file(dest / "config.tar.gz.enc", private=True, limit=MAX_TOTAL)[0]
    members = unseal(batch, key, body, receipt)
    require(required_members().issubset(members), "incomplete recovery inventory")
    return members


def compare(batch, dest, key, fds=None):
    if fds is not None:
        verify_locks(fds)
    verified = readback(batch, dest, key, complete=True)
    live = Writer(batch, manifest_only=True)
    capture(live)
    # Relative timer countdowns change naturally. Keep the original listing in
    # the archive but compare every other entry, including the full path set.
    def stable(entries):
        return {k: v for k, v in entries.items() if k != "meta/timers"}
    match_state(stable(verified), stable(live.entries))
    if fds is not None:
        verify_locks(fds)
    return verified


def main():
    os.umask(0o077)
    resource.setrlimit(resource.RLIMIT_CORE, (0, 0))
    parser = argparse.ArgumentParser(description="Restricted pre-change recovery point")
    parser.add_argument("action", choices=("create", "verify", "compare"))
    parser.add_argument("batch")
    parser.add_argument("--lock-fds", type=int, nargs=3)
    args = parser.parse_args()
    require(sys.platform == "linux" and os.geteuid() == 0 and
            socket.gethostname().split(".")[0] == HOST, "wrong host or identity")
    valid_batch(args.batch)
    directory(ROOT)
    directory(KEYS, private=True)
    key = valid_material(read_file(KEYS / (args.batch + ".key"), private=True, limit=129)[0])
    dest = ROOT / ("sql-console-" + args.batch)
    if args.action == "create":
        first_install(args.batch, args.lock_fds or [], dest, key)
    if args.action == "compare":
        verified = compare(args.batch, dest, key, args.lock_fds)
    else:
        verified = readback(args.batch, dest, key, complete=True)
    if args.action == "create":
        verify_locks(args.lock_fds)
    # Never print a decrypted manifest, credentials, SQL, configuration or file contents.
    print(enc(dict(batch=args.batch, action=args.action, members=len(verified),
                   manifest_digest=stable_digest(verified),
                   archive_digest=json.loads(read_file(dest / "auth.json", private=True, limit=1024)[0])["sha256"],
                   live_comparison=args.action == "compare",
                   checked_locks=args.action in ("create", "compare") and bool(args.lock_fds),
                   authenticated_readback=True, business_data=False, restore_performed=False)).decode().strip())


if __name__ == "__main__":
    try:
        main()
    except Exception as exc:
        # Only fixed local diagnostics are safe. Leave incomplete evidence in place.
        reason = str(exc) if isinstance(exc, Refused) else type(exc).__name__
        print("Backup refused:", reason, file=sys.stderr)
        sys.exit(1)
