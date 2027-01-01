#!/usr/bin/env python3
"""Single-host Gateway change. No account, database, Web, User or executor changes.

Review only until a release controller authorizes the exact pair and phase.
Run from a root-owned 0700 directory with the two pinned sibling sources.
python3 -IB edge-host.py ACTION BATCH --backend COMMIT --frontend COMMIT
    --sha256 BACKEND_TAR_SHA256 [--package ABS_PRIVATE_TAR] --lock-fds 7 8 9

preflight and stage need the package. Stage installs with the gate closed.
After independent business, Web, executor, read-only policy and logging checks,
enable opens only the Gateway gate. Close and drain before rollback. Confirm
the Web has been reverted and pending operations reconciled externally.
Use status to investigate interruption. Do not replay a failed action.
All original identities, secrets, release locks and recovery material must
remain intact. A successful command is not an end-to-end service check.
"""
import argparse
import grp
import hashlib
import hmac
import io
import json
import os
from pathlib import Path
import pwd
import re
import resource
import socket
import stat
import sys
import tarfile
import time
import types

HERE = Path(__file__).resolve().parent
PINS = {"backup-console.py": "ab76e5640b21a3111d452e5a8f6ceec93590b1c2bc4a00565a46cbb822c3d248",
        "render-edge.py": "a1d3f60de49791d951e01d8bf9102a0a3b4ae2bdf86a398fef1dab1dd5540753"}
GATEWAY = Path("/opt/quantlab/bin/gateway")
USER = GATEWAY.with_name("user")
SITE = Path("/etc/nginx/conf.d/quantlab.conf")
UNIT = "quantlab@gateway.service"
DROP = Path("/etc/systemd/system") / (UNIT + ".d") / "zz-sql.conf"
ORIGINAL = Path("/opt/quantlab/config/gateway.yaml")
DEST = Path("/etc/quantlab-gateway")
BASE = Path("/etc/quantlab/gateway.env")
GATE = BASE.parent / "sql-console/gateway.env"
SOCK = Path("/run/quantlab-sql/console.sock")
OPS = Path("/run/quantlab-ops/query.sock")
MCP = Path("/etc/quantlab-mcp")
TLS = {"MCP_CONTROL_CA": "control-ca.crt", "MCP_CONTROL_CERT": "gateway.crt",
       "MCP_CONTROL_KEY": "gateway.key"}
COMMON = {"QUANTLAB_HTTP_HOST": "127.0.0.1", "MCP_CONTROL_ADDR": "127.0.0.1:18100",
          "MCP_PUBLIC_ORIGIN": "https://quantlab.wang"}
ACCOUNT = "quantlab-gateway"
GROUP = "quantlab-sql-socket"
CTL = "/usr/bin/systemctl"
OLD = {GATEWAY: "332d6f73dec9383763ce84e33f0cc2bc03b1dd9a10f466fbf4dfcb766caa09b0",
       USER: "19460ae8b0aaa8b866377981e4a52b140f4d2e32b2589f5a4be9a73f57d5d931",
       SITE: "17ab4b0f42b75805c7c59c2b75d307f6c3b36ffdf58b44984a759d71c72a55ac"}
STEP = "arguments"


def require(test, message):
    if not test:
        raise ValueError(message)


def module(name):
    data = (HERE / name).read_bytes()
    require(hashlib.sha256(data).hexdigest() == PINS[name], "source drift")
    result = types.ModuleType(name)
    exec(compile(data, name, "exec"), result.__dict__)
    return result


def gate(enabled):
    return ("QUANTLAB_SQL_ENABLED=" + ("true" if enabled else "false") +
            "\nQUANTLAB_SQL_ORIGIN=https://quantlab.wang\nQUANTLAB_SQL_SOCKET=" +
            str(SOCK) + "\n").encode()


def config(env, new):
    # Capture only variables needed by Gateway. No interpolation or copying a
    # whole shared environment. Existing systemd Environment= values stay put.
    fixed = dict(COMMON, **{k: str((DEST if new else MCP) / v) for k, v in TLS.items()})
    require(all(env.get(k) == v for k, v in fixed.items()), "unexpected MCP or HTTP endpoint")
    require(env.get("FORWARD_ENABLED") in ("true", "false"), "unexpected forward state")
    # Private Forward RPC calls sign requests in pkg/privatecommand/auth.go.
    # Preserve this one credential, never the shared Tushare environment.
    require(re.fullmatch("[a-zA-Z0-9_+/=-]{32,512}", env.get("FORWARD_RPC_SECRET", "")),
            "unexpected private RPC key format")
    require(not new or not ({"TUSHARE_TOKEN", "MCP_SAVE_SECRET", "MCP_BACKTEST_SECRET",
                             "MCP_DB_DSN", "MCP_TOKEN_SECRET"} & env.keys()), "unrelated secrets")
    require(env.get("QUANTLAB_OPS_SOCKET", str(OPS)) == str(OPS), "unexpected ops endpoint")
    for k in ("QUANTLAB_GRAFANA_ENABLED", "QUANTLAB_GRAFANA_EDITOR_IDS", "QUANTLAB_OPS_ORIGIN",
              "QUANTLAB_OPS_VIEWER_IDS", "MCP_QUOTA_ADMIN_ID", "GOMEMLIMIT", "GOMAXPROCS"):
        require(env.get(k), "missing prior environment")
    inherited = {k: v for k, v in env.items() if k.startswith(("QUANTLAB_OPS_", "QUANTLAB_GRAFANA_"))
                 or k in ("MCP_QUOTA_ADMIN_ID", "GOMEMLIMIT", "GOMAXPROCS", "FORWARD_ENABLED",
                          "FORWARD_RPC_SECRET")}
    need = dict(COMMON, FORWARD_ENABLED=env["FORWARD_ENABLED"],
                FORWARD_RPC_SECRET=env["FORWARD_RPC_SECRET"],
                **{k: str(DEST / v) for k, v in TLS.items()})
    return "".join(k + "=" + v + "\n" for k, v in sorted(need.items())).encode(), inherited


def package(b, raw, sha, backend):
    require(b.sha(raw) == sha, "wrong delivered archive")
    files = {}
    with tarfile.open(fileobj=io.BytesIO(raw), mode="r:gz") as tf:
        for m in tf:
            b.valid_name(m.name)
            require(m.isfile() and not m.sparse and m.name not in files and len(files) < 20
                    and 0 < m.size <= b.MAX_FILE, "archive member")
            files[m.name] = tf.extractfile(m).read()
    checks = files.pop("SHA256SUMS").decode().splitlines()
    require(len(checks) == len(files) == 19 and set(checks) ==
            {b.sha(v) + "  " + k for k, v in files.items()}, "contents mismatch")
    c = json.loads(files["candidate.json"])
    require(c["change"] == "add-admin-sql-console" and c["commit"] == backend
            and c["platform"] == "linux/amd64" and c["enabledByDefault"] is False,
            "candidate mismatch")
    return files["bin/gateway"], files["deploy/production/nginx.conf"], files[
        "deploy/production/sql-console/gateway.conf"]


def recovery(b, batch):
    b.directory(b.KEYS, private=True)
    key = b.valid_material(b.read_file(b.KEYS / (batch + ".key"), private=True, limit=129)[0])
    folder = b.ROOT / ("sql-console-" + batch)
    b.directory(folder, private=True)
    receipt = b.read_file(folder / "auth.json", private=True, limit=1024)[0]
    require(b.read_file(folder / "complete", private=True, limit=96)[0] ==
            (b.sha(receipt) + "\n").encode(), "missing completion marker")
    archive = b.read_file(folder / "config.tar.gz.enc", private=True, limit=b.MAX_TOTAL)[0]
    require(hmac.compare_digest(receipt, b.receipt_for(batch, key, archive)), "backup authentication")
    plain = b.cipher(archive, key, decrypt=True)
    entries = b.verify_manifest(batch, plain)
    require(b.required_members() <= set(entries), "incomplete archive")
    for p, digest in OLD.items():
        require(entries["host" + str(p)]["sha256"] == digest, "unexpected original")
    with tarfile.open(fileobj=io.BytesIO(plain), mode="r:gz") as tf:
        originals = {p: tf.extractfile("host" + str(p)).read() for p in (GATEWAY, SITE)}
        env = json.load(tf.extractfile("meta/environment.json"))
        props = dict(x.split("=", 1) for x in tf.extractfile(
            "meta/gateway.properties").read().decode().splitlines())
    require(env == b.environment_metadata(), "source environment drift")
    # All old unit/drop-in files, nginx includes, user files and source
    # configuration must remain original. Do not restore a directory tree.
    for path, item in entries.items():
        if path.startswith("host/") and Path(path[4:]) not in originals:
            require(match(info(b, Path(path[4:])), item), "pre-existing dependency drift")
    return (entries, originals, props, b.sha(receipt),
            hmac.digest(bytes.fromhex(key[64:].decode()), b"edge-journal-v1", "sha256"))


def mark(b, body, mode, gid=0):
    return dict(uid=0, gid=gid, mode=mode, sha256=b.sha(body))


def info(b, path):
    if not os.path.lexists(path):
        return None
    data, s = b.read_file(path)
    require(s.st_nlink == 1, "hardlink")
    return dict(uid=s.st_uid, gid=s.st_gid, mode=stat.S_IMODE(s.st_mode), sha256=b.sha(data))


def match(actual, expected):
    return actual == (None if expected is None else
                      {k: expected[k] for k in ("uid", "gid", "mode", "sha256")})


def identity():
    u = pwd.getpwnam(ACCOUNT)
    require(u.pw_uid == u.pw_gid == 10001 and u.pw_shell in ("/usr/sbin/nologin", "/bin/false")
            and grp.getgrnam(ACCOUNT).gr_gid == 10001 and grp.getgrnam(GROUP).gr_gid == 10010
            and grp.getgrnam("quantlab-ops").gr_gid == 48192, "identity mismatch")
    require(all(not (set(grp.getgrgid(i).gr_mem) - {ACCOUNT}) for i in (10001, 10010))
            and not any(x.pw_name != ACCOUNT and (x.pw_uid == 10001 or x.pw_gid in (10001, 10010))
                        for x in pwd.getpwall())
            and set(os.getgrouplist(ACCOUNT, 10001)) <= {10001, 10010, 48192}, "shared identity")
    for p, owner in ((OPS, (10002, 48192)), (SOCK, (10003, 10010))):
        if p == SOCK and not os.path.lexists(p):
            continue
        s = p.lstat()
        parent = p.parent.lstat()
        require((parent.st_uid, parent.st_gid) == owner and stat.S_IMODE(parent.st_mode) == 0o750,
                "socket directory permissions")
        require(p.resolve(strict=True) == p and stat.S_ISSOCK(s.st_mode) and
                stat.S_IMODE(s.st_mode) == 0o660 and (s.st_uid, s.st_gid) == owner, "socket mismatch")


def proc(b, unit):
    props = b.command(CTL, "show", unit, "--all", "--property=ActiveState,MainPID,User,Group,"
                      "DropInPaths,FragmentPath,SupplementaryGroups,EnvironmentFiles,NRestarts").decode()
    return dict(x.split("=", 1) for x in props.splitlines()), [
        x for x in props.splitlines() if x.startswith("EnvironmentFiles=")]


def active(b, unit, binary):
    state, envs = proc(b, unit)
    pid = int(state["MainPID"])
    require(state["ActiveState"] == "active" and pid > 1 and binary.samefile(
        "/proc/%d/exe" % pid), "unexpected running binary")
    return pid, state, envs


def gateway(b, original, enabled, inherited=None):
    new = enabled is not None
    pid, p, files = active(b, UNIT, GATEWAY)
    names = [str(BASE), str(GATE)] if new else b.GATEWAY_ENV
    account = ACCOUNT if new else "quantlab"
    require(p["User"] == p["Group"] == account and
            p["FragmentPath"] == original["FragmentPath"] and
            p["DropInPaths"].split() == original["DropInPaths"].split() + ([str(DROP)] if new else [])
            and files == ["EnvironmentFiles=" + n + " (ignore_errors=no)" for n in names],
            "loaded gateway unit")
    directory = Path("/proc/%d" % pid)
    values = dict(x.split("=", 1) for x in (directory / "environ").read_bytes().decode(
        errors="surrogateescape").split("\0") if x)
    env, prior = config(values, new)
    require(inherited is None or b.stable_digest(prior) == inherited, "business flag drift")
    sql = {k: v for k, v in values.items() if k.startswith("QUANTLAB_SQL_")}
    require(sql == (dict(x.split("=", 1) for x in gate(enabled).decode().splitlines()) if new else {}),
            "SQL process flag")
    if new:
        status = dict(s.split(":", 1) for s in (directory / "status").read_text().splitlines())
        groups = set(map(int, status["Groups"].split()))
        require(all(set(status[x].split()) == {"10001"} for x in ("Uid", "Gid")) and
                {10010, 48192} <= groups <= {10001, 10010, 48192}, "process identity")
    return pid, env, b.stable_digest(prior)


def credentials(b):
    data = {}
    for name in TLS.values():
        content, s = b.read_file(MCP / name, limit=65536)
        require(s.st_uid == 0 and s.st_nlink == 1 and stat.S_IMODE(s.st_mode) in (0o600, 0o640)
                and s.st_gid in (0, grp.getgrnam("quantlab").gr_gid), "MCP file permissions")
        data[DEST / name] = content
    b.command(b.OPENSSL, "verify", "-CAfile", str(MCP / TLS["MCP_CONTROL_CA"]),
              "-purpose", "sslclient", "-verify_hostname", "quantlab-gateway.internal",
              str(MCP / "gateway.crt"))
    require(b.command(b.OPENSSL, "x509", "-pubkey", "-noout", data=data[DEST / "gateway.crt"]) ==
            b.command(b.OPENSSL, "pkey", "-pubout", "-passin", "pass:", data=data[DEST / "gateway.key"]),
            "MCP pair mismatch")
    return data


def swap(b, fds, path, old, new, data=None):
    b.directory(path.parent)
    require(match(info(b, path), old), "file changed before switch")
    if new is None:
        b.verify_locks(fds)
        path.unlink()
    else:
        require(new["uid"] == 0 and b.sha(data) == new["sha256"], "unbound input")
        temp = path.with_name(".sql-" + os.urandom(16).hex())
        b.write_once(temp, data)
        with temp.open("rb") as f:
            os.fchown(f.fileno(), 0, new["gid"])
            os.fchmod(f.fileno(), new["mode"])
            if "mtime" in new:
                os.utime(f.fileno(), (new["mtime"], new["mtime"]))
            os.fsync(f.fileno())
        require(match(info(b, temp), new) and match(info(b, path), old), "file changed during switch")
        b.verify_locks(fds)
        if old is None:
            os.link(temp, path)
            temp.unlink()
        else:
            os.replace(temp, path)
    b.sync_dir(path.parent)
    require(match(info(b, path), new), "readback mismatch")


def ticket(b, record, key):
    return b.enc({"record": record, "mac": hmac.digest(key, b.enc(record), "sha256").hex()})


def authenticate(b, raw, key, binding):
    obj = json.loads(raw)["record"]
    require(hmac.compare_digest(raw, ticket(b, obj, key)) and obj["binding"] == binding,
            "edge journal mismatch")
    return obj


def classify(b, plan, before, actual):
    # Permit known partial states for inspection and separately approved rollback.
    result = {}
    for path, new in plan.items():
        p = Path(path)
        got = actual(p)
        if match(got, before.get(p)):
            result[p] = "old"
        elif match(got, new):
            result[p] = "closed" if p == GATE else "new"
        elif p == GATE and match(got, mark(b, gate(True), 0o600)):
            result[p] = "enabled"
        else:
            raise ValueError("unknown state")
    return result


def allowed(action, state, staged, finished):
    require(not finished, "already reverted")
    if action == "rollback":
        require(state[GATE] != "enabled", "close gateway first")
        return
    target = "closed" if action == "enable" else "enabled"
    require(action in ("close", "enable") and staged and state[GATE] == target and all(
        value == "new" for p, value in state.items() if p != GATE), "invalid transition")


def nginx(b, fds):
    def workers():
        pid = int(b.command(CTL, "show", "nginx.service", "--property=MainPID", "--value"))
        require(pid > 1, "nginx not running")
        children = Path("/proc/%d/task/%d/children" % (pid, pid)).read_text().split()
        result = set()
        for child in children:
            try:
                cmdline = Path("/proc/%s/cmdline" % child).read_bytes()
            except FileNotFoundError:
                continue  # Old workers exit during graceful reload.
            if b"nginx: worker process" in cmdline:
                result.add(child)
        return pid, result
    b.command("/usr/sbin/nginx", "-t")
    pid, before = workers()
    require(before, "nginx workers missing")
    b.verify_locks(fds)
    b.command(CTL, "reload", "nginx.service")
    for _ in range(40):
        time.sleep(.25)
        now, after = workers()
        require(now == pid, "nginx master changed")
        if after and not (after & before):
            return
    raise ValueError("unverified nginx reload")


def restart(b, args, original, enabled, prior, oldpid, reload_units):
    if reload_units:
        b.verify_locks(args.lock_fds)
        b.command(CTL, "daemon-reload")
    b.verify_locks(args.lock_fds)
    b.command(CTL, "restart", UNIT)
    time.sleep(2)
    pid = gateway(b, original, enabled, prior)[0]
    require(pid != oldpid, "gateway did not restart")
    time.sleep(1)
    require(gateway(b, original, enabled, prior)[0] == pid, "unstable gateway")


def run(args):
    global STEP
    STEP = "host"
    b, edge = module("backup-console.py"), module("render-edge.py")
    b.valid_batch(args.batch)
    _, be, fe, _ = args.batch.split("-")
    fds = args.lock_fds
    require(fds == [7, 8, 9] and re.fullmatch("[0-9a-f]{64}", args.sha256) and
            all(re.fullmatch("[0-9a-f]{40}", c) and c.startswith(prefix) for c, prefix in
                ((args.backend, be), (args.frontend, fe))) and
            socket.gethostname().split(".")[0] == b.HOST, "wrong release")
    b.verify_locks(fds)
    for d in (b.ROOT.parent.parent, b.ROOT.parent, b.ROOT, SITE.parent, GATEWAY.parent,
              DROP.parent, BASE.parent, GATE.parent, MCP):
        b.directory(d)
    STEP = "recovery"
    entries, originals, orig, receipt, secret = recovery(b, args.batch)
    before = {p: entries["host" + str(p)] for p in originals}
    binding = dict(batch=args.batch, backend=args.backend, frontend=args.frontend,
                   sha256=args.sha256, receipt=receipt)
    folder = b.ROOT / ("sql-edge-" + args.batch)
    record = folder / "intent"
    staged = folder / "closed-stage"
    done = folder / "reverted"
    action = args.action
    STEP = "identity"
    identity()
    user = active(b, "quantlab@user.service", USER)[0]
    require(ORIGINAL in [Path(p[4:]) for p in entries if p.startswith("host/")], "config missing")
    if action in ("preflight", "stage"):
        STEP = "baseline"
        require(not os.path.lexists(folder) and not os.path.lexists(DEST) and
                not any(os.path.lexists(p) for p in (DROP, BASE, GATE)) and
                all(match(info(b, p), v) for p, v in before.items()), "occupied or changed")
        require((GATE.parent / "secrets").is_dir() and (GATE.parent / "secrets").resolve() ==
                GATE.parent / "secrets", "missing executor isolation path")
        oldpid, env, prior = gateway(b, orig, None)
        require(oldpid == int(orig["MainPID"]), "gateway changed after backup")
        b.command("/usr/sbin/nginx", "-t")
        STEP = "package"
        binary, sample, unit = package(b, b.read_file(args.package, private=True,
                                      limit=b.MAX_TOTAL)[0], args.sha256, args.backend)
        site, drop = edge.render(originals[SITE], sample, unit)
        data = dict(credentials(b))
        data.update({DEST / ORIGINAL.name: b.read_file(ORIGINAL)[0], BASE: env, GATE: gate(False),
                     SITE: site, DROP: drop, GATEWAY: binary})
        require(b.sha(data[DEST / ORIGINAL.name]) == entries["host" + str(ORIGINAL)]["sha256"],
                "source configuration drift")
        plan = {str(p): mark(b, v, 0o640, 10001) if p.parent == DEST else
                mark(b, v, 0o600 if p in (GATE, BASE) else 0o755 if p == GATEWAY else 0o644)
                for p, v in data.items()}
        require(plan[str(GATEWAY)]["sha256"] != OLD[GATEWAY], "unchanged gateway")
        state = dict(binding=binding, plan=plan, inherited=prior)
        if action == "preflight":
            return {"package": args.sha256, "gateway": plan[str(GATEWAY)]["sha256"]}
        STEP = "journal"
        b.verify_locks(fds)
        folder.mkdir(mode=0o700)
        b.sync_dir(folder.parent)
        b.write_once(record, ticket(b, state, secret))
        b.sync_dir(folder)
        require(authenticate(b, b.read_file(record, private=True)[0], secret, binding) == state,
                "journal readback")
        STEP = "protected-files"
        DEST.mkdir(mode=0o700)
        os.chown(DEST, 0, 10001)
        os.chmod(DEST, 0o750)
        b.sync_dir(DEST.parent)
        for p, value in data.items():
            if p not in (SITE, DROP, GATEWAY):
                swap(b, fds, p, None, plan[str(p)], value)
        STEP = "nginx"
        swap(b, fds, SITE, before[SITE], plan[str(SITE)], site)
        nginx(b, fds)
        STEP = "gateway-closed"
        swap(b, fds, DROP, None, plan[str(DROP)], drop)
        swap(b, fds, GATEWAY, before[GATEWAY], plan[str(GATEWAY)], binary)
        restart(b, args, orig, False, prior, oldpid, True)
        marker = staged
    else:
        STEP = "journal"
        b.directory(folder, private=True)
        state = authenticate(b, b.read_file(record, private=True)[0], secret, binding)
        plan, prior = state["plan"], state["inherited"]
        observed = classify(b, plan, before, lambda p: info(b, p))
        if os.path.lexists(DEST):
            b.directory(DEST)
            s = DEST.stat()
            require(s.st_gid == 10001 and stat.S_IMODE(s.st_mode) == 0o750 and
                    all(str(p) in plan for p in DEST.iterdir()), "private directory drift")
        def complete(path):
            if not os.path.lexists(path):
                return False
            require(b.read_file(path, private=True)[0] == ticket(b, [binding, path.name], secret),
                    "completion marker drift")
            return True
        ready, reverted = complete(staged), complete(done)
        props, _ = proc(b, UNIT)
        oldpid = int(props["MainPID"])
        if action == "status":
            return dict(files={str(p): v for p, v in observed.items()}, staged=ready,
                        reverted=reverted, gateway=props["ActiveState"], pid=oldpid)
        allowed(action, observed, ready, reverted)
        marker = None
        if action == "rollback":
            STEP = "rollback"
            require(not os.path.lexists(SOCK), "executor still present")
            if oldpid:
                # During an interrupted binary swap the old inode can still
                # be running. Accept only this batch's two known binaries.
                procdir = Path("/proc/%d" % oldpid)
                require(oldpid > 1 and b.sha((procdir / "exe").read_bytes()) in
                        (OLD[GATEWAY], plan[str(GATEWAY)]["sha256"]) and
                        b"QUANTLAB_SQL_ENABLED=true" not in (procdir / "environ").read_bytes().split(b"\0"),
                        "unknown or open process")
            for p in (GATEWAY, DROP):
                if observed[p] != "old":
                    swap(b, fds, p, plan[str(p)], before.get(p), originals.get(p))
            # The original gateway must be active before removing SQL proxy safeguards.
            if not oldpid or observed[GATEWAY] != "old" or observed[DROP] != "old":
                restart(b, args, orig, None, prior, oldpid, True)
            else:
                gateway(b, orig, None, prior)
            if observed[SITE] != "old":
                swap(b, fds, SITE, plan[str(SITE)], before[SITE], originals[SITE])
                nginx(b, fds)
            for p in observed:
                if p not in (GATEWAY, DROP, SITE) and observed[p] != "old":
                    swap(b, fds, p, plan[str(p)], None)
            if os.path.lexists(DEST):
                b.verify_locks(fds)
                DEST.rmdir()
                b.sync_dir(DEST.parent)
            marker = done
        else:
            STEP = "switch"
            enable = action == "enable"
            if enable:
                require(os.path.lexists(SOCK), "executor unavailable")
                for p, value in credentials(b).items():
                    require(plan[str(p)] == mark(b, value, 0o640, 10001), "MCP credential drift")
                b.command("/usr/sbin/nginx", "-t")
            gateway(b, orig, not enable, prior)
            swap(b, fds, GATE, mark(b, gate(not enable), 0o600), mark(b, gate(enable), 0o600), gate(enable))
            restart(b, args, orig, enable, prior, oldpid, False)
    STEP = "readback"
    b.verify_locks(fds)
    actual = classify(b, plan, before, lambda p: info(b, p))
    require(all(v == ("old" if action == "rollback" else ("enabled" if action == "enable"
                else "closed") if p == GATE else "new") for p, v in actual.items()), "final state")
    require(active(b, "quantlab@user.service", USER)[0] == user and
            info(b, USER)["sha256"] == OLD[USER], "user changed")
    if marker:
        b.write_once(marker, ticket(b, [binding, marker.name], secret))
        b.sync_dir(folder)
    return dict(gateway=info(b, GATEWAY)["sha256"], site=info(b, SITE)["sha256"],
                gate=actual[GATE], user_unchanged=True)


def main():
    os.umask(0o077)
    resource.setrlimit(resource.RLIMIT_CORE, (0, 0))
    parser = argparse.ArgumentParser()
    parser.add_argument("action", choices=("preflight", "stage", "enable", "close", "rollback", "status"))
    parser.add_argument("batch")
    for name in ("backend", "frontend", "sha256"):
        parser.add_argument("--" + name, required=True)
    parser.add_argument("--package", type=Path)
    parser.add_argument("--lock-fds", nargs=3, type=int, required=True)
    args = parser.parse_args()
    require(bool(args.package) == (args.action in ("preflight", "stage")), "package argument")
    require(sys.platform == "linux" and sys.flags.isolated and sys.dont_write_bytecode and
            os.geteuid() == os.getegid() == 0 and HERE.stat().st_uid == 0 and
            stat.S_IMODE(HERE.stat().st_mode) == 0o700, "host boundary")
    result = run(args)
    print(json.dumps(dict(action=args.action, batch=args.batch, result=result), sort_keys=True))


if __name__ == "__main__":
    try:
        main()
    except Exception:
        print("STOP edge phase=" + STEP + " inspect state before any further action", file=sys.stderr)
        sys.exit(1)
