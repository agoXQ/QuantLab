#!/usr/bin/env python3
"""Single-use host wrapper for the reviewed pre-change recovery archive.

Local only: python3 -IB host-backup.py self-test
            python3 -IB host-backup.py assemble   (stdout is the complete non-secret stdin source)
Feed those bytes to an approved controller on the release host, retaining locks:
    python3 -IB - preflight sql-<backend>-<web>-NN --lock-fds 7 8 9
Repeat with create (once), verify (authenticated readback), or compare (pre-change live check).
The controller remains responsible for authorization, baseline, workload and recovery custody.
No deployment actions. Never retry create after a failed or interrupted attempt with the same ID.
"""
import base64
import hashlib
import hmac
import json
import os
from pathlib import Path
import resource
import socket
import sys
import types

PIN = "ab76e5640b21a3111d452e5a8f6ceec93590b1c2bc4a00565a46cbb822c3d248"
STAGE = "arguments"
ACTIONS = ("preflight", "create", "verify", "compare")


class Stop(Exception):
    pass


def guard(value, reason):
    if not value:
        raise Stop(reason)


def reviewed(source):
    guard(hashlib.sha256(source).hexdigest() == PIN, "unreviewed backup module")
    module = types.ModuleType("backup_console")
    exec(compile(source, "backup-console.py", "exec"), module.__dict__)
    return module


def parse(b, args):
    guard(len(args) == 6 and args[0] in ACTIONS and args[2:] == ["--lock-fds", "7", "8", "9"],
          "unexpected action or lock order")
    b.valid_batch(args[1])
    return args[0], args[1], [7, 8, 9]


def host(b, fds):
    guard(sys.platform == "linux" and os.geteuid() == 0 and os.getegid() == 0 and
          socket.gethostname().split(".")[0] == b.HOST and sys.version_info >= (3, 8) and
          sys.flags.isolated and sys.dont_write_bytecode, "wrong host, identity or interpreter")
    b.verify_locks(fds)
    for parent in (b.KEYS.parent, b.ROOT.parent.parent, b.ROOT.parent, b.ROOT):
        b.directory(parent)
    if os.path.lexists(b.KEYS):
        b.directory(b.KEYS, private=True)


def check_new(b, keypath, dest):
    guard(not os.path.lexists(keypath) and not os.path.lexists(dest), "batch already occupied")
    for directory, minimum in ((b.ROOT, b.MAX_TOTAL + 512 * 1024**2),
                               (b.KEYS if os.path.lexists(b.KEYS) else b.KEYS.parent, 1024**2)):
        v = os.statvfs(directory)
        guard(not v.f_flag & os.ST_RDONLY and v.f_bavail * v.f_frsize > minimum and
              (v.f_files == 0 or v.f_favail > 8), "filesystem not ready")


def compatibility(b, batch):
    # Fixed public test vector, never used by provision().
    vector = b"0123456789abcdef" * 4 + b"fedcba9876543210" * 4
    small = b.Writer(batch)
    small.record("probe", b"preflight")
    body, receipt = b.seal(batch, vector, small.finish())
    guard(b.unseal(batch, vector, body, receipt)["probe"]["sha256"] == b.sha(b"preflight"),
          "cipher compatibility failed")


def baseline(b, batch):
    inventory = b.Writer(batch, manifest_only=True)
    b.capture(inventory)
    guard(b.required_members().issubset(inventory.entries), "incomplete preflight manifest")
    return inventory.entries


def stable(b, members):
    return b.stable_digest({k: v for k, v in members.items() if k != "meta/timers"})


def fetch(b, keypath):
    b.directory(b.KEYS, private=True)
    return b.valid_material(b.read_file(keypath, private=True, limit=129)[0])


def provision(b, keypath, dest, fds):
    host(b, fds)
    check_new(b, keypath, dest)
    if not os.path.lexists(b.KEYS):
        b.KEYS.mkdir(mode=0o700)
        b.sync_dir(b.KEYS.parent)
    b.directory(b.KEYS, private=True)
    b.verify_locks(fds)
    material = b.valid_material(os.urandom(64).hex().encode("ascii"))
    b.write_once(keypath, material + b"\n")
    b.sync_dir(b.KEYS)
    guard(hmac.compare_digest(material, fetch(b, keypath)), "key custody verification failed")
    return material


def run(b, args):
    global STAGE
    STAGE = "arguments"
    action, batch, fds = parse(b, args)
    STAGE = "host-and-locks"
    host(b, fds)
    dest = b.ROOT / ("sql-console-" + batch)
    keypath = b.KEYS / (batch + ".key")
    result = dict(batch=batch, action=action, source=PIN, checked_locks=True, business_data=False,
                  restore_performed=False, authenticated_readback=False, live_comparison=False)
    if action in ("preflight", "create"):
        STAGE = "batch-and-space"
        check_new(b, keypath, dest)
        STAGE = "openssl"
        compatibility(b, batch)
        STAGE = "inventory"
        expected = baseline(b, batch)
        b.verify_locks(fds)
        if action == "preflight":
            return dict(result, members=len(expected), baseline_digest=stable(b, expected),
                        ready_for_backup=True)
        STAGE = "key-provision"
        key = provision(b, keypath, dest, fds)
        STAGE = "archive-create"
        b.first_install(batch, fds, dest, key)
    STAGE = "key-readback"
    key = fetch(b, keypath)
    STAGE = "live-compare" if action == "compare" else "authenticated-readback"
    members = (b.compare(batch, dest, key, fds) if action == "compare"
               else b.readback(batch, dest, key, complete=True))
    digest = stable(b, members)
    if action == "create":
        guard(digest == stable(b, expected), "preflight state changed")
    STAGE = "archive-digest"
    raw = b.read_file(dest / "config.tar.gz.enc", private=True, limit=b.MAX_TOTAL)[0]
    receipt = b.read_file(dest / "auth.json", private=True, limit=1024)[0]
    guard(hmac.compare_digest(b.receipt_for(batch, key, raw), receipt), "receipt changed")
    b.verify_locks(fds)
    return dict(result, members=len(members), manifest_digest=b.stable_digest(members),
                baseline_digest=digest, archive_digest=b.sha(raw), authenticated_readback=True,
                live_comparison=action == "compare")


def self_test(b, source):
    # No host inventory, file creation, Docker or network. Exercise real OpenSSL
    # on public input, then model the key and archive stores in memory.
    from unittest.mock import patch
    batch = "sql-abcdef0-7654321-01"
    tail = [batch, "--lock-fds", "7", "8", "9"]
    compatibility(b, batch)

    def reject(call):
        try:
            call()
        except (Stop, b.Refused):
            return
        raise Stop("negative case accepted")

    reject(lambda: reviewed(source + b" "))
    for args in ([], ["unknown"] + tail, ["create", "../batch"] + tail[1:],
                 ["create"] + tail[:-1] + ["7"], ["verify"] + tail + ["extra"]):
        reject(lambda: parse(b, args))
    store, installed = {}, []
    members = {"pg/pg_hba.conf": {"sha256": b.sha(b"public marker")}}
    fake = types.SimpleNamespace(**vars(b))
    fake.verify_locks = lambda fds: guard(fds == [7, 8, 9], "test lock order")
    fake.directory = lambda path, private: guard(private and path == b.KEYS, "test key path")
    fake.sync_dir = lambda path: guard(path == b.KEYS, "test sync")
    fake.read_file = lambda path, **kw: (store[path], None)

    def write(path, data):
        guard(path not in store, "test overwrite")
        store[path] = data

    def install(name, fds, dest, key):
        installed.append(name)
        write(dest / "config.tar.gz.enc", b"marker")
        write(dest / "auth.json", b.receipt_for(name, key, b"marker"))

    fake.write_once, fake.first_install = write, install
    fake.readback = lambda *a, **kw: members
    fake.compare = lambda *a: members
    fs = types.SimpleNamespace(f_flag=0, f_bavail=1000000, f_frsize=4096, f_files=10, f_favail=10)
    fake_os = types.SimpleNamespace(path=types.SimpleNamespace(lexists=lambda p: p == b.KEYS or p in store),
                                    ST_RDONLY=1, statvfs=lambda p: fs, urandom=lambda n: bytes(range(n)))
    with patch.dict(globals(), {"host": lambda mod, fds: mod.verify_locks(fds), "os": fake_os,
                                "baseline": lambda *a: members, "compatibility": lambda *a: None}):
        guard(run(fake, ["preflight"] + tail)["ready_for_backup"] and not store, "preflight wrote")
        fs.f_flag = 1
        reject(lambda: run(fake, ["create"] + tail))
        fs.f_flag = 0
        report = run(fake, ["create"] + tail)
        reject(lambda: run(fake, ["create"] + tail))
        guard(installed == [batch] and report["authenticated_readback"], "creation failure")
        fresh = dict(store)
        for op in ("verify", "compare"):
            guard(run(fake, [op] + tail)["archive_digest"] == report["archive_digest"], "readback")
        guard(fresh == store, "verification wrote")
        store[b.ROOT / ("sql-console-" + batch) / "auth.json"] = b"bad"
        reject(lambda: run(fake, ["verify"] + tail))
    print("PASS source pin, arguments, cipher roundtrip, dry run, disk guard, one-shot creation, verify, compare, tamper")


if __name__ == "__main__":
    b = None
    try:
        os.umask(0o077)
        resource.setrlimit(resource.RLIMIT_CORE, (0, 0))
        if "_CONSOLE_B64" not in globals():
            guard(sys.argv[0] != "-" and sys.argv[1:] in (["self-test"], ["assemble"]),
                  "use self-test or assemble locally")
            script = Path(__file__).resolve()
            source = script.with_name("backup-console.py").read_bytes()
            b = reviewed(source)
            if sys.argv[1] == "self-test":
                self_test(b, source)
            else:
                payload = b"_CONSOLE_B64=" + repr(base64.b64encode(source)).encode() + b"\n" + script.read_bytes()
                compile(payload, "<stdin>", "exec")
                sys.stdout.buffer.write(payload)
        else:
            guard(sys.argv[0] == "-", "stdin required")
            b = reviewed(base64.b64decode(_CONSOLE_B64, validate=True))
            print(json.dumps(run(b, sys.argv[1:]), sort_keys=True))
    except BaseException as exc:
        # Stop and the pinned module's Refused contain fixed diagnostics only.
        # Never pass through external stderr, unexpected argument values or paths.
        reason = str(exc) if isinstance(exc, Stop) or (b and isinstance(exc, b.Refused)) else type(exc).__name__
        print(json.dumps(dict(ok=False, phase=STAGE, reason=reason)), file=sys.stderr)
        sys.exit(1)

