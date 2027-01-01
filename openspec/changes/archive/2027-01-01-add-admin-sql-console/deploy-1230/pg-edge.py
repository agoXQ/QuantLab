#!/usr/bin/env python3
"""Review-only commissioning tool. No effect when invoked locally.

Local: python3 -IB pg-edge.py assemble PLAN.json PRIMARY_SYSTEM_ID > reviewed-payload
Remote, only in the separately authorized, locked controller:
  python3 -IB - preflight|apply|check|rollback sql-...-NN --lock-fds 7 8 9 [--executor-id FULL_ID]
The controller must compare the fresh host backup before creating the empty
secrets directory. Run apply before creating roles. Never retry uncertain apply.
Check optionally admits one explicitly named executor ID. Rollback requires the
executor detached, console roles NOLOGIN and operations independently reconciled.
A new CA is needed at renewal. No private signing key is retained.
"""
import base64
import hashlib
import ipaddress
import json
import os
from pathlib import Path
import re
import resource
import socket
import stat
import subprocess
import sys
import time
import types

PIN = "904c19f7ebf3915a8f1e44884301476c7650907774c0b51f422c9e1b16d9ee60"
NETWORK, DNS = "quantlab-sql-pg", "ql-sql-primary"
SUBNET, GW, PGIP, CLIENT = "172.31.253.0/29", "172.31.253.1", "172.31.253.2", "172.31.253.3"
CA = Path("/etc/quantlab/sql-console/secrets/ca.pem")
CONTROL = "ql_console_control"
LABEL = "wang.quantlab.sql.batch"
FILES = ("postgresql.conf", "pg_hba.conf")
LOCKS = [7, 8, 9]


def sha(raw):
    return hashlib.sha256(raw).hexdigest()


def ensure(ok, reason):
    if not ok:
        raise ValueError(reason)


def load(raw):
    ensure(sha(raw) == PIN, "source mismatch")
    module = types.ModuleType("backup_console")
    exec(compile(raw, "backup-console.py", "exec"), module.__dict__)
    return module


def profile(b, plans, system):
    ensure(re.fullmatch("[1-9][0-9]{15,19}", system) and set(plans) == set(b.DBS), "invalid plan scope")
    writes = []
    for db in b.DBS:
        rows = plans[db]
        ensure(rows and rows[0]["kind"] == "database" and not rows[0]["delete"] and
               rows[0]["publicDatabase"] in ([], ["CONNECT", "TEMPORARY"]) and
               all(x["database"] == db and type(x["delete"]) is bool for x in rows), "bad database plan")
        if any(x["delete"] for x in rows):
            writes.append(db)
    return dict(system=system, writes=writes, scope=b.stable_digest(plans))


def delta(b, batch, writes):
    b.valid_batch(batch)
    ensure(writes == [x for x in b.DBS if x in writes], "unexpected write scope")
    pairs = [(CONTROL, "sql_ctl")]
    for db in b.DBS:
        suffix = db[9:]
        pairs.append((db, "sql_ro_" + suffix + (",sql_rw_" + suffix if db in writes else "")))
    users = ",".join(u for _, u in pairs)
    lines = [f"local all {users} reject", f"local replication {users} reject"]
    lines.extend(f"hostssl {db} {roles} {CLIENT}/32 scram-sha-256" for db, roles in pairs)
    lines.extend((f"host all {users} all reject", f"host replication {users} all reject",
                  f"host all all {SUBNET} reject", f"host replication all {SUBNET} reject"))
    prefix = f"# quantlab {batch}\n" + "\n".join(lines) + "\n"
    suffix = (f"\n# quantlab {batch}\nssl = on\nssl_min_protocol_version = 'TLSv1.2'\n"
              f"ssl_cert_file = 'edge-{batch}/server.crt'\nssl_key_file = 'edge-{batch}/server.key'\n")
    return suffix.encode(), prefix.encode()


def versions(current, original, changes):
    # Never restore an approximate file. Recover original bytes from an exact,
    # reversible prefix/suffix and prove them against the authenticated backup.
    old, new = {}, {}
    for i, name in enumerate(FILES):
        raw, extra = current[name], changes[i]
        if sha(raw) != original[name]:
            ensure(raw.startswith(extra) if i else raw.endswith(extra), "unrecognized file change")
            raw = raw[len(extra):] if i else raw[:-len(extra)]
        ensure(sha(raw) == original[name], "third-party drift")
        old[name], new[name] = raw, extra + raw if i else raw + extra
    return old, new


def openssl(b, *args, **inputs):
    # No key in arguments, environment, logs or host files. Keep even CA
    # private material in anonymous memory and pass only the required fds.
    ensure(all(name in args for name in inputs), "unused certificate input")
    fds = {}
    try:
        for name, value in inputs.items():
            fd = fds[name] = os.memfd_create("pg-cert")
            ensure(os.write(fd, value) == len(value), "short certificate input")
            os.lseek(fd, 0, os.SEEK_SET)
        command = [b.OPENSSL] + [f"/proc/self/fd/{fds[x]}" if x in fds else x for x in args]
        result = subprocess.run(command, input=b"", pass_fds=tuple(fds.values()), timeout=15,
                                env=b.ENV, capture_output=True)
        ensure(result.returncode == 0, "certificate operation failed")
        return result.stdout
    finally:
        for fd in fds.values():
            os.close(fd)


def certificates(b):
    alg = ("genpkey", "-algorithm", "EC", "-pkeyopt", "ec_paramgen_curve:P-256")
    signer, key = openssl(b, *alg), openssl(b, *alg)
    ca = openssl(b, "req", "-new", "-x509", "-sha256", "-key", "signer", "-days", "400",
                 "-subj", "/CN=QuantLab SQL private issuer", "-addext", "basicConstraints=critical,CA:TRUE,pathlen:0",
                 "-addext", "keyUsage=critical,keyCertSign,cRLSign", signer=signer)
    csr = openssl(b, "req", "-new", "-key", "leaf", "-subj", "/CN=" + DNS, leaf=key)
    extensions = ("basicConstraints=critical,CA:FALSE\nkeyUsage=critical,digitalSignature\n"
                  f"extendedKeyUsage=serverAuth\nsubjectAltName=DNS:{DNS}\n").encode()
    crt = openssl(b, "x509", "-req", "-in", "csr", "-CA", "issuer", "-CAkey", "signer",
                  "-set_serial", "0x" + os.urandom(16).hex(), "-days", "365", "-sha256", "-extfile", "ext",
                  csr=csr, issuer=ca, signer=signer, ext=extensions)
    openssl(b, "verify", "-purpose", "sslserver", "-verify_hostname", DNS, "-CAfile", "issuer", "leaf",
            issuer=ca, leaf=crt)
    return ca, crt, key


def publish_ca(b, ca):
    fd = os.open(CA, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600)
    with os.fdopen(fd, "wb") as f:
        f.write(ca)
        f.flush()
        os.fchown(fd, 10003, 10010)
        os.fsync(fd)
    b.sync_dir(CA.parent)


def network_info(net, batch, network_id, endpoints):
    ensure(net["Id"] == network_id and net["Name"] == NETWORK and net["Driver"] == "bridge" and
           net["Internal"] and not net["EnableIPv6"] and net["Labels"][LABEL] == batch and
           net["IPAM"]["Config"] == [{"Subnet": SUBNET, "Gateway": GW}], "network drift")
    ensure({k: v["IPv4Address"] for k, v in (net["Containers"] or {}).items()} ==
           {k: v + "/29" for k, v in endpoints.items()}, "unexpected endpoint")


def alias_ok(nets, executor):
    ep = nets[NETWORK]
    names, aliases = ep.get("DNSNames"), ep.get("Aliases") or []
    if executor:
        ensure(list(nets) == [NETWORK] and DNS not in aliases and DNS not in (names or []),
               "executor network or alias drift")
    else:
        ensure(DNS in aliases and (not names or DNS in names), "missing PG alias")


def check_routes(b):
    target = ipaddress.ip_network(SUBNET)
    for row in Path("/proc/net/route").read_text().splitlines()[1:]:
        _, dst, *tail = row.split()
        if dst != "00000000":
            net = ipaddress.ip_network("/".join(socket.inet_ntoa(bytes.fromhex(x)[::-1]) for x in (dst, tail[5])))
            ensure(not target.overlaps(net), "route overlap")
    for name in b.docker("network", "ls", "--format", "{{.Name}}").decode().splitlines():
        ensure(name != NETWORK, "network already exists")
        info = json.loads(b.docker("network", "inspect", "--format", "{{json .IPAM.Config}}", name))
        for cfg in info or []:
            if cfg.get("Subnet"):
                ensure(not target.overlaps(ipaddress.ip_network(cfg["Subnet"])), "network overlap")


STATUS = """
SELECT json_build_object('id',(SELECT system_identifier::text FROM pg_control_system()),
 'listen',current_setting('listen_addresses'),'port',current_setting('port'),
 'cert',current_setting('ssl_cert_file'),'key',current_setting('ssl_key_file'),
 'loaded',pg_conf_load_time(),'tls',current_setting('ssl_min_protocol_version'),
 'tls_errors',(SELECT count(*) FROM pg_file_settings WHERE error IS NOT NULL AND
               sourcefile=current_setting('config_file') AND
               name IN ('ssl','ssl_min_protocol_version','ssl_cert_file','ssl_key_file')),
 'open',EXISTS (SELECT FROM pg_roles r WHERE rolname ~ '^(sql_(ctl$|ro_|rw_)|ql_console_owner$)'
      AND (rolcanlogin OR EXISTS (SELECT FROM pg_stat_activity WHERE usesysid=r.oid)
           OR EXISTS (SELECT FROM pg_auth_members WHERE roleid=r.oid OR member=r.oid)
           OR EXISTS (SELECT FROM pg_prepared_xacts WHERE owner=r.rolname))),
 'override',EXISTS (SELECT FROM pg_file_settings WHERE name LIKE 'ssl%' AND sourcefile<>current_setting('config_file')))
"""


class Edge:
    def __init__(self, b, batch, plan):
        self.b, self.batch, self.plan = b, batch, plan
        self.changes = delta(b, batch, plan["writes"])
        self.state = Path("/etc/quantlab") / ("pg-edge-" + batch)
        self.sub = "edge-" + batch
        b.verify_locks(LOCKS)
        for path in (self.state.parent, CA.parent.parent):
            b.directory(path)
        s = CA.parent.lstat()
        ensure(CA.parent.resolve(strict=True) == CA.parent and stat.S_ISDIR(s.st_mode) and
               (s.st_uid, s.st_gid, stat.S_IMODE(s.st_mode)) == (10003, 10010, 0o700), "CA directory")
        b.directory(b.ROOT)
        b.directory(b.KEYS, private=True)
        key = b.valid_material(b.read_file(b.KEYS / (batch + ".key"), private=True, limit=129)[0])
        self.backup = b.readback(batch, b.ROOT / ("sql-console-" + batch), key, complete=True)
        self.original = {name: self.backup["pg/" + name]["sha256"] for name in FILES}
        self.cid = self.inspect("Id")
        ensure(re.fullmatch("[a-f0-9]{64}", self.cid) and self.inspect("Image") == b.PG_IMAGE and
               self.inspect("State.Running"), "wrong PG container")

    def inspect(self, field):
        return json.loads(self.b.docker("inspect", "--type=container", "-f", "{{json ." + field + "}}", self.b.PG))

    def status(self, closed, reverting=False):
        b = self.b
        b.verify_locks(LOCKS)
        ensure(self.inspect("Id") == self.cid, "PG identity changed")
        s, info = b.catalog("postgres", b.SETTINGS + ";\n" + STATUS)
        # An exact staged HBA/TLS delta may itself be invalid. Only rollback
        # of those proven bytes may proceed in that case. Revalidate the full
        # settings and all parsing errors before and after restoring the reload.
        if reverting:
            ensure(closed, "unsafe recovery")
            b.validate_settings(dict(s, hba_errors=0, file_errors=s["file_errors"] - info["tls_errors"]))
        else:
            b.validate_settings(s)
        ensure(s["primary"] and s["preload"] == "monitor" and s["data"] == b.PGDATA
               and s["config"] == b.PGDATA + "/postgresql.conf" and s["hba"] == b.PGDATA + "/pg_hba.conf"
               and info["id"] == self.plan["system"] and info["listen"] == "*" and info["port"] == "5432"
               and not info["override"] and not (closed and info["open"]), "PG status mismatch")
        return dict(info, ssl=s["ssl"], start=s["start"])

    def shell(self, code, *args, data=b""):
        return self.b.docker("exec", "-i", "-u", "postgres", self.cid, "sh", "-ec",
              'umask 077; set -C; test "$PGDATA" = /var/lib/postgresql/data; cd "$PGDATA"; '
              'test "$(id -u):$(id -g)" = 70:70; dir=$1; shift; ' + code, "edge", self.sub, *args, data=data)

    def current(self):
        return {n: self.shell('test ! -L "$1"; test "$(stat -c "%u:%g:%a:%h" "$1")" = 70:70:600:1; '
                              'cat "$1"', n) for n in FILES}

    def replace(self, name, old, new, phase):
        self.b.verify_locks(LOCKS)
        self.shell('test ! -L "$dir"; test -d "$dir"; temp="$dir/$2-$1"; cat > "$temp"; '
                   'test "$(sha256sum "$temp" | cut -d " " -f1)" = "$4"; sync "$temp"; '
                   'test ! -L "$1"; test "$(stat -c "%u:%g:%a:%h" "$1")" = 70:70:600:1; '
                   'test "$(sha256sum "$1" | cut -d " " -f1)" = "$3"; mv -f "$temp" "$1"; sync .',
                   name, phase, sha(old), sha(new), data=new)

    def reload(self, state, enabled):
        before = self.status(True)
        ensure(before["start"] == state["start"], "postmaster changed")
        result = self.b.docker("exec", "-i", self.cid, "psql", "-XAtqw", "-v", "ON_ERROR_STOP=1",
                               "-U", "quantlab", "-d", "postgres", data=b"SELECT pg_reload_conf();\n")
        ensure(result.strip() == b"t", "reload refused")
        for _ in range(20):
            time.sleep(.25)
            after = self.status(True)
            if after["loaded"] != before["loaded"]:
                ensure(after["start"] == state["start"] and self.tls(after, enabled), "reload mismatch")
                return
        raise ValueError("reload timeout")

    def tls(self, info, enabled):
        prefix = self.sub + "/" if enabled else ""
        return (info["ssl"], info["cert"], info["key"], info["tls"]) == (
            "on" if enabled else "off", prefix + "server.crt", prefix + "server.key", "TLSv1.2")

    def mark(self, name, data):
        self.b.write_once(self.state / name, self.b.enc(data))
        self.b.sync_dir(self.state)

    def read(self, name):
        return json.loads(self.b.read_file(self.state / name, private=True, limit=16384)[0])

    def network(self, nid, endpoints):
        net, = json.loads(self.b.docker("network", "inspect", NETWORK))
        network_info(net, self.batch, nid, endpoints)

    def snapshot(self):
        return {k: v for k, v in self.inspect("NetworkSettings.Networks").items() if k != NETWORK}

    def preflight(self):
        b = self.b
        ensure(hasattr(os, "memfd_create") and b.command(b.OPENSSL, "version").startswith(b"OpenSSL 3."),
               "missing crypto support")
        ensure(not os.path.lexists(CA) and not os.path.lexists(self.state), "batch occupied")
        self.shell('test ! -L "$dir"; test ! -e "$dir"; '
                   'for c in mv sha256sum cut sync; do command -v "$c" >/dev/null; done')
        check_routes(b)
        info = self.status(True)
        ensure(self.tls(info, False), "unexpected initial TLS")
        snapshot = b.inventory()
        for name, value in snapshot.items():
            ensure(self.backup["meta/" + name + ".json"]["sha256"] == b.stable_digest(value),
                   "PG backup drift")
        probe = b.Writer(self.batch, manifest_only=True)
        b.pg_configuration(probe, snapshot["settings"])
        ensure(all(self.backup.get(k) == v for k, v in probe.entries.items()), "PG configuration drift")
        original = self.current()
        ensure({k: sha(v) for k, v in original.items()} == self.original, "PG file drift")
        return info, original

    def apply(self):
        b = self.b
        info, old = self.preflight()
        _, new = versions(old, self.original, self.changes)
        ca, leaf, key = certificates(b)
        b.verify_locks(LOCKS)
        self.state.mkdir(mode=0o700)
        b.directory(self.state, private=True)
        b.sync_dir(self.state.parent)
        state = dict(plan=self.plan, cid=self.cid, start=info["start"], original=self.original,
                     ca=sha(ca), leaf=sha(leaf), key=sha(key), network=self.snapshot())
        self.mark("prepared", state)
        publish_ca(b, ca)
        self.shell('mkdir -m700 "$dir"')
        for name, data in (("server.key", key), ("server.crt", leaf)):
            self.shell('test ! -L "$dir"; cat > "$dir/$1"; sync "$dir/$1"; '
                       'test "$(sha256sum "$dir/$1" | cut -d " " -f1)" = "$2"', name, sha(data), data=data)
        del key
        # No console roles, no new network peers. Load TLS before parsing hostssl.
        for name in FILES:
            self.replace(name, old[name], new[name], "apply")
            self.reload(state, True)
        check_routes(b)
        nid = b.docker("network", "create", "--driver", "bridge", "--internal", "--subnet", SUBNET,
                       "--gateway", GW, "--label", LABEL + "=" + self.batch, NETWORK).decode().strip()
        ensure(re.fullmatch("[0-9a-f]{64}", nid), "network id unknown")
        self.mark("network", nid)
        self.network(nid, {})
        b.docker("network", "connect", "--alias", DNS, "--ip", PGIP, nid, self.cid)
        self.check()
        self.mark("ready", True)

    def prior(self, closed):
        self.b.directory(self.state, private=True)
        state = self.read("prepared")
        raw = self.current()
        old, new = versions(raw, self.original, self.changes)
        info = self.status(closed, reverting=closed)
        ensure(state["cid"] == self.cid and state["start"] == info["start"] and state["plan"] == self.plan
               and state["original"] == self.original and state["network"] == self.snapshot(),
               "batch or source drift")
        return state, info, raw, old, new

    def check(self, executor=None):
        state, info, raw, _, new = self.prior(False)
        ensure(raw == new and self.tls(info, True), "edge configuration mismatch")
        ends = {self.cid: PGIP}
        if executor:
            ensure(re.fullmatch("[a-f0-9]{64}", executor) and executor != self.cid, "executor identity")
            ends[executor] = CLIENT
            nets = json.loads(self.b.docker("inspect", "--type=container", "-f",
                                          "{{json .NetworkSettings.Networks}}", executor))
            alias_ok(nets, True)
        self.network(self.read("network"), ends)
        alias_ok(self.inspect("NetworkSettings.Networks"), False)
        for name, digest in (("server.crt", state["leaf"]), ("server.key", state["key"])):
            self.shell('test ! -L "$dir"; test ! -L "$dir/$1"; '
                       'test "$(stat -c "%u:%g:%a:%h" "$dir/$1")" = 70:70:600:1; '
                       'test "$(sha256sum "$dir/$1" | cut -d " " -f1)" = "$2"', name, digest)
        public, s = self.b.read_file(CA, limit=8192)
        ensure((s.st_uid, s.st_gid, stat.S_IMODE(s.st_mode), s.st_nlink) == (10003, 10010, 0o600, 1)
               and sha(public) == state["ca"], "CA drift")
        out = openssl(self.b, "s_client", "-connect", PGIP + ":5432", "-starttls", "postgres",
                      "-showcerts", "-verify_return_error", "-verify_hostname", DNS, "-servername", DNS,
                      "-CAfile", "issuer", issuer=public)
        cert = re.search(rb"-----BEGIN CERTIFICATE-----.*?-----END CERTIFICATE-----\n", out, re.S)
        ensure(cert and sha(cert[0]) == state["leaf"], "unexpected active certificate")

    def rollback(self):
        b = self.b
        state, _, raw, old, _ = self.prior(True)
        ensure(not os.path.lexists(self.state / "rolled-back"), "already rolled back")
        nid = self.read("network") if os.path.lexists(self.state / "network") else None
        if nid:
            attached = NETWORK in self.inspect("NetworkSettings.Networks")
            self.network(nid, {self.cid: PGIP} if attached else {})
            if attached:
                b.docker("network", "disconnect", nid, self.cid)
        else:
            ensure(NETWORK not in b.docker("network", "ls", "--format", "{{.Name}}").decode().split(),
                   "unconfirmed network")
        for name in reversed(FILES):
            if raw[name] != old[name]:
                self.replace(name, raw[name], old[name], "revert")
        self.reload(state, False)
        ensure(self.current() == old and self.snapshot() == state["network"], "rollback drift")
        if nid:
            self.network(nid, {})
            b.docker("network", "rm", nid)
        # Keep the protected certificate material and recovery record for review.
        # No DROP, role change, key deletion or automatic retry.
        self.mark("rolled-back", True)


def run(b, plan, argv):
    ensure(sys.argv[0] == "-" and sys.platform == "linux" and sys.flags.isolated and sys.dont_write_bytecode and
           socket.gethostname().split(".")[0] == b.HOST and os.geteuid() == os.getegid() == 0, "wrong host")
    ensure(len(argv) in (6, 8) and argv[0] in ("preflight", "apply", "check", "rollback")
           and argv[2:6] == ["--lock-fds", "7", "8", "9"] and
           (len(argv) == 6 or argv[0] == "check" and argv[6] == "--executor-id"), "invalid arguments")
    action, batch = argv[:2]
    edge = Edge(b, batch, plan)
    if action == "check":
        edge.check(argv[7] if len(argv) == 8 else None)
    else:
        getattr(edge, action)()
    b.verify_locks(LOCKS)
    print(json.dumps(dict(action=action, batch=batch, scope=plan["scope"], ok=True,
                          write_databases=len(plan["writes"]), endpoint=DNS, executor=CLIENT)))


if __name__ == "__main__":
    try:
        os.umask(0o077)
        resource.setrlimit(resource.RLIMIT_CORE, (0, 0))
        if "_EDGE" not in globals():
            ensure(len(sys.argv) == 4 and sys.argv[1] == "assemble" and sys.argv[0] != "-", "assemble only")
            script = Path(__file__).resolve()
            source = script.with_name("backup-console.py").read_bytes()
            plan = profile(load(source), json.loads(Path(sys.argv[2]).read_bytes()), sys.argv[3])
            output = ("_EDGE=" + repr((plan, base64.b64encode(source))) + "\n").encode() + script.read_bytes()
            compile(output, "<stdin>", "exec")
            sys.stdout.buffer.write(output)
        else:
            run(load(base64.b64decode(_EDGE[1], validate=True)), _EDGE[0], sys.argv[1:])
    except BaseException as exc:
        # Fixed stage names only. Do not print external command text or output.
        trail = []
        tb = exc.__traceback__
        while tb:
            if tb.tb_frame.f_code.co_filename in ("<stdin>", "backup-console.py", __file__):
                trail.append(tb.tb_frame.f_code.co_name + "@" + str(tb.tb_lineno))
            tb = tb.tb_next
        print(json.dumps(dict(ok=False, error=type(exc).__name__, stages=trail)), file=sys.stderr)
        sys.exit(1)

