#!/usr/bin/env python3
"""Read-only checks for the the candidate and frontend archives. Never extract files or connect to a server."""
import argparse
import hashlib
import json
import tarfile
from pathlib import Path, PurePosixPath

HERE = Path(__file__).resolve().parent
BACKEND = "8f1279b8c48b19b9aa468227767eb48d5b1966a31f915f48bab6798c328d1ffc"
WEB = "f37a30bd710ca561f7cdd5bfa631dd83500ee73d782394c1d541f46b6a2b3d94"
RELEASE = "4f11fc8147d4787628fc10ec57f3d1c09e42ee18"
PREVIOUS_ASSETS = "a9751d97df4d09485588366afbf292cdfb4e05027d80de94a25e21e052ed58c6"


def require(ok, reason):
    if not ok:
        raise ValueError(reason)


def digest(source):
    h = hashlib.sha256()
    for block in iter(lambda: source.read(1024 * 1024), b""):
        h.update(block)
    return h.hexdigest()


def manifest(name):
    rows = [line.split("  ", 1) for line in (HERE / name).read_text().splitlines()]
    items = {path: value for value, path in rows}
    require(len(items) == len(rows), "duplicate manifest entry")
    return items


def archive(path, expected, items):
    require(path.is_file() and not path.is_symlink(), "regular archive required")
    with path.open("rb") as stream:
        require(digest(stream) == expected, f"unexpected archive SHA-256 for {path.name}")
        stream.seek(0)
        with tarfile.open(fileobj=stream, mode="r:gz") as package:
            seen = {}
            for entry in package:
                rel = PurePosixPath(entry.name)
                require(not rel.is_absolute() and ".." not in rel.parts, "unsafe member")
                if entry.isdir():
                    continue
                name = str(rel)
                require(entry.isfile() and name not in seen, "not a unique regular file")
                with package.extractfile(entry) as member:
                    seen[name] = digest(member)
            require(items == seen, "manifest mismatch")
            if expected == BACKEND:
                info = json.loads(package.extractfile("candidate.json").read())
                require(info["commit"] == RELEASE and info["buildRun"] == 15, "wrong release")
                require(info["enabledByDefault"] is False and info["platform"] == "linux/amd64",
                        "unexpected defaults")
                print("executor", info["image"]["tag"], info["image"]["manifest"])
    print("verified", path.name, len(items), "files", expected)


def check_site(root, expected, live):
    require(root.is_dir() and not root.is_symlink(), "use the resolved site directory")
    found = {}
    for entry in root.rglob("*"):
        require(not entry.is_symlink(), "symlink in web directory")
        if entry.is_dir():
            continue
        require(entry.is_file(), "unexpected resource type")
        with entry.open("rb") as stream:
            found[entry.relative_to(root).as_posix()] = digest(stream)
    require(all(found.get(k) == v for k, v in expected.items()), "site content mismatch")
    if live:
        require(all(k.startswith("assets/") for k in found.keys() - expected.keys()), "unexpected file")
        assets = "".join(f"{found[k]}  {k}\n" for k in sorted(found) if k.startswith("assets/"))
        require(hashlib.sha256(assets.encode()).hexdigest() == PREVIOUS_ASSETS, "legacy assets changed")
    else:
        require(found.keys() == expected.keys(), "unexpected staged files")
    print("verified site", len(found), "files")
    return found


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("backend", type=Path)
    parser.add_argument("web", type=Path)
    parser.add_argument("--current-web", type=Path, help="Resolved, pre-switch site directory")
    parser.add_argument("--staged-web", type=Path, help="New site, including legacy assets when current is supplied")
    args = parser.parse_args()
    server = manifest("backend.sha256")
    with (HERE / "backend.sha256").open("rb") as data:
        server["SHA256SUMS"] = digest(data)
    before = manifest("ba9bc15.sha256")
    after = manifest("71dcf72.sha256")
    require((len(server), len(before), len(after)) == (20, 113, 115), "unexpected file count")
    archive(args.backend, BACKEND, server)
    archive(args.web, WEB, after)
    if args.current_web:
        before = check_site(args.current_web, before, True)
    changed = {n for n in before.keys() & after.keys() if before[n] != after[n]}
    require(changed == {"index.html"}, "unexpected collision")
    if args.current_web:
        after = {**before, **after}
        print("expected combined files", len(after))
    if args.staged_web:
        check_site(args.staged_web, after, False)
    print("Package checks only. No deployment or database change.")


if __name__ == "__main__":
    main()
