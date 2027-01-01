#!/usr/bin/env python3
"""Read-only comparison for the stopped third SQL commissioning attempt only.
The controller must separately run the original pg-edge check and the twelve
committed databases' exact verify scripts. No writes, key provisioning or repair.
"""
import hashlib
import io
import json
import os
from pathlib import Path
import re
import resource
import socket
import stat
import sys
import tarfile
import types

H = Path(__file__).resolve().parent
BATCH = "sql-b95e7d9-dd67624-01"
FD = [7, 8, 9]
CTL = "ql_console_control"
OWNER = "ql_console_owner"
DONE = ('quantlab_backtest', 'quantlab_community', 'quantlab_formula', 'quantlab_market_data', 'quantlab_mcp', 'quantlab_notification', 'quantlab_platform', 'quantlab_portfolio', 'quantlab_strategy', 'quantlab_training', 'quantlab_user')
ARCHIVE = "b47977a991d3998f0d8a3e481176cce8dbe172932f3f1db3aca0e9501bc103fc"
MEMBERS = "a359327ccb46f6b90b04afe286e5af06f65baa1cb3963d995595c6a02f257826"
PIN = {
    "backup-console.py": "904c19f7ebf3915a8f1e44884301476c7650907774c0b51f422c9e1b16d9ee60",
    "plan.json": "fe00c5539c2730528942ddfedc56abecb89f17d51beffa5272426f2c7fe6f8dd",
    "manifest.json": "26845c99bf48ec93711aa91a820c238ffe9c47aa55006a69d7bcd6e9f5c34c5d",
    "pg-edge.src": "ba79f528043863c328a38d514eb68836d371877998b1a8ff8cc6e8fb93f0d5ae",
}
PHASE = "identity"


class Drift(Exception):
    pass


def check(ok, label):
    if not ok:
        raise Drift(label)


def pinned(name):
    path = H / name
    s = path.lstat()
    check(stat.S_ISREG(s.st_mode) and s.st_uid == s.st_gid == 0 and s.st_nlink == 1 and
          not s.st_mode & 0o022 and s.st_size <= 2**20, "invalid stage file")
    raw = path.read_bytes()
    check(hashlib.sha256(raw).hexdigest() == PIN[name], "changed evidence")
    return raw


def module(name):
    # Neither pinned module runs its command-line entry point.
    source = pinned(name)
    obj = types.ModuleType("read_only_support")
    exec(compile(source, name, "exec"), obj.__dict__)
    return obj


def archive(b):
    b.directory(b.ROOT)
    b.directory(b.KEYS, private=True)
    key = b.valid_material(b.read_file(b.KEYS / (BATCH + ".key"), private=True, limit=129)[0])
    dest = b.ROOT / ("sql-console-" + BATCH)
    entries = b.readback(BATCH, dest, key, complete=True)
    check(b.stable_digest(entries) == MEMBERS, "wrong recovery manifest")
    ciphertext = b.read_file(dest / "config.tar.gz.enc", private=True, limit=b.MAX_TOTAL)[0]
    check(b.sha(ciphertext) == ARCHIVE, "wrong authenticated ciphertext")
    raw = b.cipher(ciphertext, key, decrypt=True)
    # Only these metadata records are needed to compare pre-existing grants.
    names = {"global", "settings", "containers", "networks", *("acl-" + db for db in b.DBS)}
    info = {}
    with tarfile.open(fileobj=io.BytesIO(raw), mode="r:gz") as tar:
        for name in names | {"timers"}:
            path = "meta/" + name + ("" if name == "timers" else ".json")
            with tar.extractfile(path) as f:
                data = f.read(b.MAX_FILE + 1)
            check(b.sha(data) == entries[path]["sha256"], "metadata drift")
            info[name] = data if name == "timers" else json.loads(data)
    return entries, info


def host(b, entries, old_timers):
    # The initial archive predates commissioning. The only expected new paths
    # under the original absence checks are the private files and empty run dir.
    sql = Path("/etc/quantlab/sql-console")
    runtime = Path("/run/quantlab-sql")
    b.directory(sql, private=True)
    check(not os.path.lexists("/etc/quantlab/gateway.env") and set(os.listdir(sql)) == {"secrets","config-cold.json"},
          "unexpected gateway or executor config")
    for path, mode, names in ((sql / "secrets", 0o700, {"ca.pem", "hmac"}), (runtime, 0o750, set())):
        s = path.lstat()
        check(stat.S_ISDIR(s.st_mode) and (s.st_uid, s.st_gid, stat.S_IMODE(s.st_mode)) ==
              (10003, 10010, mode) and set(os.listdir(path)) == names, "unexpected prepared paths")
        for name in names:
            obj = (path / name).lstat()
            check(stat.S_ISREG(obj.st_mode) and obj.st_nlink == 1 and
                  (obj.st_uid, obj.st_gid, stat.S_IMODE(obj.st_mode)) == (10003, 10010, 0o600),
                  "new file permissions")
    cold, s = b.read_file(sql/"config-cold.json")
    check((s.st_uid,s.st_gid,stat.S_IMODE(s.st_mode),s.st_nlink)==(10003,10010,0o600,1) and
          b.sha(cold)=="335e011285a381cd34f996c72a042fdec91d72ad39ef13107277c39a9ec79694","cold config drift")
    w = b.Writer(BATCH, manifest_only=True)
    files = {Path(x) for x in b.FIXED_FILES}
    for service in ("gateway", "user"):
        unit = "quantlab@" + service + ".service"
        raw = b.command("/usr/bin/systemctl", "show", unit, "--all",
                        "--property=FragmentPath,DropInPaths,User,Group,SupplementaryGroups,"
                        "EnvironmentFiles,ActiveState,MainPID,NRestarts")
        check(b.sha(raw) == entries["meta/" + service + ".properties"]["sha256"], "running service drift")
        props = dict(line.split("=", 1) for line in raw.decode().splitlines())
        binary = Path("/opt/quantlab/bin") / service
        check(props["ActiveState"] == "active" and binary.samefile("/proc/" + props["MainPID"] + "/exe"),
              "running binary drift")
        files.update((binary, Path("/opt/quantlab/config") / (service + ".yaml")))
        files.update(Path(p) for p in [props["FragmentPath"]] + props["DropInPaths"].split())
        w.record("meta/" + service + ".unit", b.command("/usr/bin/systemctl", "cat", unit))
        w.record("meta/" + service + ".properties", raw)
        w.record("meta/" + service + ".identity", b.command("/usr/bin/id", props["User"]))
    for path in sorted(files):
        w.file(path, "host/" + path.relative_to("/").as_posix())
    w.record("meta/environment.json", b.enc(b.environment_metadata()))
    timers = b.command("/usr/bin/systemctl", "list-timers", "--all", "--no-legend", "--no-pager", "quantlab-*")
    def units(data):
        return sorted(re.findall(rb"quantlab-\S+\.(?:timer|service)\b", data))
    check(units(timers) == units(old_timers), "maintenance unit drift")
    web = b.WEB.resolve(strict=True)
    w.record("meta/web.json", b.enc(dict(link=os.readlink(b.WEB), resolved=str(web))))
    check(w.entries["meta/web.json"] == entries["meta/web.json"], "web link drift")
    for path in sorted(web.rglob("*")):
        check(not path.is_symlink(), "web alias")
        if not path.is_dir():
            w.file(path, "web/" + path.relative_to(web).as_posix())
    check(web == b.WEB.resolve(strict=True) and w.entries == {k: v for k, v in entries.items()
          if k.startswith(("web/", "host/", "meta/gateway.", "meta/user.")) or
          k in ("meta/environment.json", "meta/web.json")}, "host or web content drift")


def networks(b, e, info, state, network_id):
    for name, archived in info["containers"].items():
        def inspect(field):
            return json.loads(b.docker("inspect", "--type=container", "-f", "{{json ." + field + "}}", name))
        now = {f: inspect(f) for f in ("Id", "Image", "Mounts", "NetworkSettings.Networks", "State.Running")}
        if name == b.PG:
            now["startup"] = b.startup_metadata(inspect("Args"))
            now["volume"] = b.pg_volume(now["Mounts"])
            nets = now["NetworkSettings.Networks"]
            e.alias_ok(nets, False)
            extra = nets.pop(e.NETWORK)
            check(extra["NetworkID"] == network_id and extra["IPAddress"] == e.PGIP and
                  state["cid"] == now["Id"] and state["network"] == nets, "wrong new endpoint")
        check(now == archived, "preexisting container or endpoint drift")
    for name, wanted in info["networks"].items():
        cur, = json.loads(b.docker("network", "inspect", name))
        check({k: cur[k] for k in wanted} == wanted, "monitor network drift")
    net, = json.loads(b.docker("network", "inspect", e.NETWORK))
    e.network_info(net, BATCH, network_id, {state["cid"]: e.PGIP})


def pg_files(b, e, entries, info, state):
    settings, pg = b.catalog("postgres", b.SETTINGS + ";\n" + e.STATUS)
    b.validate_settings(settings)
    check(settings == dict(info["settings"], ssl="on", roles=19, control=1) and
          pg["id"] == state["plan"]["system"] and not pg["open"] and not pg["override"] and
          pg["listen"] == "*" and pg["port"] == "5432" and settings["start"] == state["start"],
          "unexpected PG identity or active SQL role")
    changes = e.delta(b, BATCH, state["plan"]["writes"])
    class Probe(b.Writer):
        def record(self, name, data, source=None):
            if name in {"pg/" + x for x in e.FILES}:
                self.current[name[3:]] = data
            if name in {"meta/" + x + ".json" for x in e.FILES}:
                attrs = json.loads(data)
                check((attrs["uid"], attrs["gid"], attrs["mode"]) == ("70", "70", "600"),
                      "PG file ownership drift")
            super().record(name, data, source)
    probe = Probe(BATCH, manifest_only=True)
    probe.current = {}
    b.pg_configuration(probe, settings)
    original = {name: entries["pg/" + name]["sha256"] for name in e.FILES}
    _, expected = e.versions(probe.current, original, changes)
    check(probe.current == expected and original == state["original"], "unexpected TLS or HBA")
    allowed = {"pg/" + n for n in e.FILES} | {"meta/" + n + ".json" for n in e.FILES}
    check(all(entries.get(name) == value for name, value in probe.entries.items() if name not in allowed),
          "PG auxiliary file drift")


# A first GRANT can materialize an object's implicit default ACL. Compare the
# effective original entries using this same server's acldefault, ignoring
# only the dedicated grantees checked by the separate per-database verifiers.
DEFAULTS = """
SELECT json_build_array(k,oid::text,acldefault(k::"char",oid))
 FROM pg_roles CROSS JOIN unnest(ARRAY['n','s','r','d']) k
"""
KINDS = {"datacl": ("d", "datdba"), "nspacl": ("n", "nspowner"), "relacl": ("r", "relowner")}
BITS = {"datacl": "c", "nspacl": "U", "relacl": "dU", "attacl": "raw"}


def allowed(db, writable):
    if db not in DONE:
        return set()
    return {"sql_ro_" + db[9:]} | ({"sql_rw_" + db[9:]} if db in writable else set())


def normalize(rows, defaults, writable, db=None, live=False):
    normalized = []
    for value in rows:
        row = dict(value)
        if live and db in DONE and db in writable and row.get("nspname") == "ql_console":
            continue
        dedicated = allowed(db or row.get("datname"), writable) if live else set()
        for field in row.keys() & BITS.keys():
            acl = row[field]
            if acl is None:
                kind, owner = KINDS[field]
                if field == "relacl" and row["relkind"] == "S":
                    kind = "s"
                acl = defaults[kind, str(row[owner])]
            old = []
            for entry in acl:
                actor, _, spec = entry.partition("=")
                if actor in dedicated:
                    check(spec.partition("/")[0] and set(spec.partition("/")[0]) <= set(BITS[field]),
                          "unexpected dedicated rights")
                else:
                    old.append(entry)
            row[field] = sorted(old)
        if row.get("attacl") == []:
            continue
        normalized.append(json.dumps(row, sort_keys=True, separators=(",", ":")))
    return sorted(normalized)


def globals_check(b, info, manifest, defaults):
    live = b.catalog("postgres", b.GLOBAL)
    roles = set(manifest["roles"] + [OWNER])
    found = {r["rolname"]: r for r in live if r.get("rolname") in roles}
    check(set(found) == roles and all(not any(r[k] for k in ("rolcanlogin", "rolsuper", "rolinherit",
          "rolcreatedb", "rolcreaterole", "rolreplication", "rolbypassrls")) for r in found.values()),
          "dedicated roles not isolated NOLOGIN")
    ids = {str(r["oid"]) for r in found.values()}
    tls = {"ssl": "on", "ssl_cert_file": "edge-" + BATCH + "/server.crt",
           "ssl_key_file": "edge-" + BATCH + "/server.key", "ssl_min_protocol_version": "TLSv1.2"}
    other = []
    for row in live:
        if row.get("rolname") in roles:
            continue
        if str(row.get("setrole")) in ids:
            check(str(row["setdatabase"]) == "0", "per-database role override")
            continue
        if row.get("datname") == CTL:
            check(row["datdba"] == found[OWNER]["oid"], "unexpected control owner")
            continue
        if row.get("name") in tls:
            check(row["setting"] == tls[row["name"]] and row["source"] == "configuration file"
                  and row["sourcefile"] == b.PGDATA + "/postgresql.conf" and row["context"] == "sighup"
                  and not row["pending_restart"], "unexpected TLS setting source")
            continue
        other.append(row)
    previous = [r for r in info["global"] if r.get("name") not in tls]
    check(normalize(other, defaults, manifest["writable"], live=True) ==
          normalize(previous, defaults, manifest["writable"]), "original global privileges drift")


def control(b):
    sql = b"""BEGIN READ ONLY;
SET LOCAL search_path=pg_catalog;
SELECT NOT EXISTS(SELECT FROM ql_console.event)
 AND NOT EXISTS(SELECT FROM ql_console.workspace)
 AND NOT EXISTS(SELECT FROM ql_console.intent)
 AND NOT EXISTS(SELECT FROM ql_console.policy_epoch)
 AND NOT EXISTS(SELECT FROM pg_stat_activity WHERE datname=current_database() AND pid<>pg_backend_pid())
 AND NOT EXISTS(SELECT FROM pg_prepared_xacts WHERE database=current_database());
ROLLBACK;
"""
    result = b.docker("exec", "-i", "-e",
                      "PGOPTIONS=-c default_transaction_read_only=on -c statement_timeout=5000 -c lock_timeout=300",
                      b.PG, "psql", "-XAtqw", "-U", "quantlab", "-d", CTL, "-v", "ON_ERROR_STOP=1", data=sql)
    check(result.strip() == b"t", "control database active")


def access(b, info, manifest):
    global PHASE
    writable = manifest["writable"]
    defaults = {(k, str(owner)): acl for k, owner, acl in b.catalog("postgres", DEFAULTS)}
    globals_check(b, info, manifest, defaults)
    for db in b.DBS:
        PHASE = "permissions-" + db
        rows = b.catalog(db, b.OBJECTS)
        schema = any(r.get("nspname") == "ql_console" for r in rows)
        check(schema == (db in DONE and db in writable), "unexpected migration state")
        if schema:
            check(b.catalog(db, """SELECT to_json(NOT EXISTS (SELECT FROM ql_console.receipt)
              AND (SELECT count(*)=1 AND bool_and(singleton AND target=current_database() AND generation=1)
              FROM ql_console.instance))""") == [True], "unexpected receipt activity")
        check(normalize(rows, defaults, writable, db, True) ==
              normalize(info["acl-" + db], defaults, writable, db), "original object privileges drift")


def main():
    global PHASE
    os.umask(0o077)
    resource.setrlimit(resource.RLIMIT_CORE, (0, 0))
    check(sys.argv[1:] == [BATCH, "--lock-fds", "7", "8", "9"] and sys.platform == "linux"
          and os.geteuid() == os.getegid() == 0 and sys.flags.isolated and sys.dont_write_bytecode
          and socket.gethostname().split(".")[0] == "VM-0-11-ubuntu" and H == Path("/opt/quantlab") / BATCH,
          "wrong host or arguments")
    b = module("backup-console.py")
    b.directory(H, private=True)
    b.verify_locks(FD)
    PHASE = "scope"
    e = module("pg-edge.src")
    manifest = json.loads(pinned("manifest.json"))
    plan = json.loads(pinned("plan.json"))
    profile = e.profile(b, plan, manifest["system"])
    check(profile["scope"] == manifest["plan"] and profile["writes"] == manifest["writable"]
          and len(profile["writes"]) == 6, "plan mismatch")
    edge = Path("/etc/quantlab") / ("pg-edge-" + BATCH)
    b.directory(edge, private=True)
    def marker(name):
        return json.loads(b.read_file(edge / name, private=True, limit=16384)[0])
    state, nid = marker("prepared"), marker("network")
    check(marker("ready") is True and not os.path.lexists(edge / "rolled-back") and state["plan"] == profile,
          "edge stage drift")
    PHASE = "archive"
    entries, info = archive(b)
    PHASE = "host"
    host(b, entries, info["timers"])
    PHASE = "networks"
    networks(b, e, info, state, nid)
    PHASE = "postgres"
    pg_files(b, e, entries, info, state)
    control(b)
    access(b, info, manifest)
    PHASE = "final"
    b.verify_locks(FD)
    control(b)
    pg_files(b, e, entries, info, state)
    networks(b, e, info, state, nid)
    b.verify_locks(FD)
    print(json.dumps(dict(batch=BATCH, archive=ARCHIVE, manifest=MEMBERS, verified=True,
                          initialized=[CTL, *DONE], unchanged_business_databases=0, no_login_roles=19,
                          separate_edge_and_twelve_grant_checks_required=True)))


if __name__ == "__main__":
    try:
        main()
    except Exception as exc:
        print(json.dumps(dict(verified=False, phase=PHASE, reason=str(exc) if isinstance(exc, Drift)
                              else type(exc).__name__)), file=sys.stderr)
        sys.exit(1)

