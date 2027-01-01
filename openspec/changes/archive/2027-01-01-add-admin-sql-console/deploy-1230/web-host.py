#!/usr/bin/env python3
"""SQL Web batch, no rebuild, network, reload, database or cleanup operations.

Only for the reviewed host/controller and release locks. Keep the pinned
backup-console.py beside this file in a root-owned private directory.
python3 -IB web-host.py ACTION BATCH --package ABS_PATH/web.tar.gz
    --sha256 WEB_SHA256 --lock-fds 7 8 9

stage constructs and verifies both immutable release trees. switch and
rollback replace just the current symlink after comparing source and target
identities under all three locks. check verifies the active switch or rollback
on disk only. After an interruption inspect the original attempt, never resend.
The outer controller owns authorization, service readiness and browser checks.
"""
import argparse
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
import sys
import tarfile
import types


PIN = "904c19f7ebf3915a8f1e44884301476c7650907774c0b51f422c9e1b16d9ee60"
BATCH = "sql-b95e7d9-dd67624-01"
PACKAGE = "9202d496acd18ac6a6fd087faba342e0ecb4baef26f5c026c5c15612ad242d22"
CURRENT = Path("/var/www/quantlab/current")
RELEASES = CURRENT.parent / "releases"
OLD = RELEASES / "stock-directory-921a0dd1-2958332f-03-rollback"
NEW = RELEASES / BATCH
REVERSE = RELEASES / (BATCH + "-rollback")
PRIOR = (1475, "2fd706b70d7eefd7b1fd3048d1e86ebdbe4f9610306b5dd7ccbb46c63d971ecf")
BUILD = (118, "03119799727bddef966387002e54bd7f9c929c28967e483158e825b2f2d22e4e")
MERGED = (1550, "f126551edbce25c4f573a402f112ade1308d234d01727fbb8189c429856cd56f")
RESTORE = (1550, "5e7b821291f84b9dd6ab3abc939246e973e9436fa3129a9bcbb379e9de52ed83")
LIMIT = 64 * 1024 * 1024
STEP = "arguments"


def require(value, reason):
    if not value:
        raise ValueError(reason)


def sha(data):
    return hashlib.sha256(data).hexdigest()


def manifest(items):
    return len(items), sha("".join(items[name] + "  " + name + "\n" for name in sorted(items)).encode())


def summary(items):
    return manifest({name: sha(value) for name, value in items.items()})


def valid(name):
    p = PurePosixPath(name)
    require(re.fullmatch("[A-Za-z0-9_./-]{1,220}", name) and not p.is_absolute()
            and str(p) == name and name != "." and ".." not in p.parts, "unsafe name")


def unpack(raw, expected):
    require(sha(raw) == expected == PACKAGE, "wrong package")
    files, dirs, total = {}, set(), 0
    with tarfile.open(fileobj=io.BytesIO(raw), mode="r:gz") as tf:
        for m in tf:
            name = m.name[2:] if m.name.startswith("./") else m.name
            if name != ".":
                valid(name)
            require(name not in files and name not in dirs and not m.sparse, "duplicate")
            if m.isdir():
                dirs.add(name)
                continue
            total += m.size
            require(m.isfile() and name != "." and 0 < m.size <= 8 * 1024**2 and total <= LIMIT,
                    "invalid member")
            value = tf.extractfile(m).read()
            require(len(value) == m.size, "short member")
            files[name] = value
    require(summary(files) == BUILD and dirs == {str(p) for name in files
            for p in PurePosixPath(name).parents}, "package contents")
    return files


def blend(old, new):
    shared = old.keys() & new.keys()
    require({k for k in shared if old[k] != new[k]} == {"index.html"}, "unexpected collision")
    require(all(name.startswith("assets/") for name in old.keys() ^ new.keys()), "non-asset drift")
    return {**old, **new}, {**new, **old}


def tree(b, root, expected):
    content, total = {}, 0
    def walk(folder):
        nonlocal total
        b.directory(folder)
        s = folder.lstat()
        require(stat.S_IMODE(s.st_mode) == 0o755 and s.st_gid == 0, "directory mode")
        for entry in folder.iterdir():
            name = entry.relative_to(root).as_posix()
            valid(name)
            mode = entry.lstat().st_mode
            if stat.S_ISDIR(mode):
                walk(entry)
                continue
            require(stat.S_ISREG(mode) and len(content) < expected[0], "unexpected web entry")
            data, s = b.read_file(entry, limit=8 * 1024**2)
            total += len(data)
            require(total <= LIMIT and s.st_uid == s.st_gid == 0 and stat.S_IMODE(s.st_mode) == 0o644
                    and s.st_nlink == 1, "asset permissions")
            content[name] = data
    walk(root)
    require(summary(content) == expected, "release manifest drift")
    return content


def materialize(b, root, contents, expected, fds):
    b.verify_locks(fds)
    require(not os.path.lexists(root) and summary(contents) == expected, "occupied target")
    root.mkdir(mode=0o700)
    b.sync_dir(root.parent)
    folders = {root}
    for name, value in sorted(contents.items()):
        valid(name)
        file = root / name
        file.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
        for directory in file.parents:
            if directory == root:
                break
            folders.add(directory)
        b.write_once(file, value)
        with file.open("rb") as f:
            os.fchmod(f.fileno(), 0o644)
            os.fsync(f.fileno())
    for directory in sorted(folders, key=lambda d: -len(d.parts)):
        os.chmod(directory, 0o755)
        b.sync_dir(directory)
    tree(b, root, expected)
    b.verify_locks(fds)


def identity(path):
    s = path.lstat()
    return [s.st_dev, s.st_ino]


def link(path, target):
    s = path.lstat()
    require(stat.S_ISLNK(s.st_mode) and s.st_uid == 0 and s.st_nlink == 1 and
            os.readlink(path) in (str(target), "releases/" + target.name) and
            path.resolve(strict=True) == target, "unexpected link")
    return [s.st_dev, s.st_ino, os.readlink(path)]


def authenticate(b, batch):
    b.directory(b.KEYS, private=True)
    key = b.valid_material(b.read_file(b.KEYS / (batch + ".key"), private=True, limit=129)[0])
    entries = b.readback(batch, b.ROOT / ("sql-console-" + batch), key, complete=True)
    require(manifest({k[4:]: v["sha256"] for k, v in entries.items() if k.startswith("web/")})
            == PRIOR, "backup release mismatch")
    return hmac.digest(bytes.fromhex(key[64:].decode()), b"web-switch-v1", "sha256")


def tag(b, key, data):
    return b.enc(dict(payload=data, mac=hmac.digest(key, b.enc(data), "sha256").hex()))


def journal(b, path, key, write=None):
    if write is not None:
        b.write_once(path, tag(b, key, write))
        b.sync_dir(path.parent)
    raw = b.read_file(path, private=True, limit=4096)[0]
    data = json.loads(raw)["payload"]
    require(hmac.compare_digest(raw, tag(b, key, data)) and (write is None or data == write),
            "bad switch receipt")
    return data


def replace(b, fds, source, target, before, receipt, key):
    b.verify_locks(fds)
    require(link(CURRENT, source) == before and not os.path.lexists(receipt), "wrong source")
    temp = CURRENT.with_name("." + BATCH + "-" + receipt.name)
    os.symlink(str(target), temp)
    b.sync_dir(temp.parent)
    expected = link(temp, target)
    journal(b, receipt, key, expected)
    require(link(CURRENT, source) == before and link(temp, target) == expected, "concurrent change")
    b.verify_locks(fds)
    os.replace(temp, CURRENT)
    b.sync_dir(CURRENT.parent)
    require(link(CURRENT, target) == expected, "symlink readback")


def run(b, args):
    global STEP
    STEP = "host"
    fds = args.lock_fds
    require(args.batch == BATCH and args.sha256 == PACKAGE and args.package.name == "web.tar.gz"
            and fds == [7, 8, 9] and socket.gethostname().split(".")[0] == b.HOST, "unexpected batch")
    b.verify_locks(fds)
    for d in (CURRENT.parent, RELEASES, b.ROOT):
        b.directory(d)
    STEP = "backup"
    key = authenticate(b, args.batch)
    STEP = "inputs"
    package = unpack(b.read_file(args.package, private=True, limit=LIMIT)[0], args.sha256)
    baseline = tree(b, OLD, PRIOR)
    work = b.ROOT / ("sql-web-" + BATCH)
    stage, switched, reverted = (work / name for name in ("staged", "switch", "rollback"))
    if args.action == "stage":
        STEP = "stage"
        before = link(CURRENT, OLD)
        require(not any(os.path.lexists(p) for p in (work, NEW, REVERSE)), "prior attempt")
        installed, recovered = blend(baseline, package)
        require(summary(installed) == MERGED and summary(recovered) == RESTORE, "manifest drift")
        b.verify_locks(fds)
        work.mkdir(mode=0o700)
        b.sync_dir(work.parent)
        materialize(b, NEW, installed, MERGED, fds)
        materialize(b, REVERSE, recovered, RESTORE, fds)
        require(link(CURRENT, OLD) == before, "source changed")
        journal(b, stage, key, [before, identity(OLD), identity(NEW), identity(REVERSE), PACKAGE])
        b.verify_locks(fds)
        return dict(active=str(OLD), prepared=str(NEW), rollback=str(REVERSE),
                    kept=len(installed) - len(package), manifest=MERGED)
    STEP = "compare"
    b.directory(work, private=True)
    state = journal(b, stage, key)
    require(state[1:] == [identity(OLD), identity(NEW), identity(REVERSE), PACKAGE], "directory changed")
    tree(b, NEW, MERGED)
    tree(b, REVERSE, RESTORE)
    STEP = args.action
    if args.action == "switch":
        require(not os.path.lexists(reverted), "already reverted")
        replace(b, fds, OLD, NEW, state[0], switched, key)
    elif args.action == "rollback":
        replace(b, fds, NEW, REVERSE, journal(b, switched, key), reverted, key)
    else:
        require(args.action == "check", "invalid action")
    STEP = "postcheck"
    rollback = os.path.lexists(reverted)
    target, proof, expected = (REVERSE, reverted, RESTORE) if rollback else (NEW, switched, MERGED)
    require(link(CURRENT, target) == journal(b, proof, key), "active release drift")
    active = tree(b, target, expected)
    require(link(CURRENT, target) == journal(b, proof, key), "postcheck drift")
    b.verify_locks(fds)
    return dict(active=str(target), rollback=rollback, manifest=expected, index=sha(active["index.html"]))


def main():
    os.umask(0o077)
    resource.setrlimit(resource.RLIMIT_CORE, (0, 0))
    p = argparse.ArgumentParser()
    p.add_argument("action", choices=("stage", "switch", "check", "rollback"))
    p.add_argument("batch")
    p.add_argument("--package", required=True, type=Path)
    p.add_argument("--sha256", required=True)
    p.add_argument("--lock-fds", nargs=3, required=True, type=int)
    args = p.parse_args()
    here = Path(__file__).resolve().parent
    require(sys.platform == "linux" and os.geteuid() == os.getegid() == 0 and sys.flags.isolated and
            sys.dont_write_bytecode and here.stat().st_uid == 0 and
            stat.S_IMODE(here.stat().st_mode) == 0o700, "host boundary")
    src = (here / "backup-console.py").read_bytes()
    require(sha(src) == PIN, "source drift")
    b = types.ModuleType("backup")
    exec(compile(src, "backup-console.py", "exec"), b.__dict__)
    print(json.dumps(dict(action=args.action, batch=args.batch, result=run(b, args)), sort_keys=True))


if __name__ == "__main__":
    try:
        main()
    except Exception:
        print("STOP web phase=" + STEP + " inspect original state before proceeding", file=sys.stderr)
        sys.exit(1)
