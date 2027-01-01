#!/usr/bin/env python3
"""Prepare a fresh offline replay. Usage: python3 -B prepare-tests.py QA

No build, application test, fetch, deployment or gate update is performed.
After inspection, run the numbered phases in QA/logs/README.txt in order.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import shlex
import subprocess
import time
import zipfile

CHANGE = Path(__file__).resolve().parents[1]
DIRECT = CHANGE / "direct-sql-1228"
BE, FE = "QuantLab", "QuantLab-FE"
ARCHIVES = {
    DIRECT / "evidence.zip": "e12d6c7786d17c31b6df155cb6beedd3fd5153224d6cb13f4d94f06d36ca8cd1",
    CHANGE / "test-integration/replay.zip": "310f1d810ebcd0acbc4c7a1e5ec7b51c6eff96d742001012b870ea567722ed06",
}
BE_FILES = """
    d8-boundaries_test.go disabled_check_test.go extra-acceptance_test.go
    fix-be-amd64-cli/docker fix-be-boundary_test.go fix-be-dual_test.go
    fix-be-build.sh fix-be-package.py fix-be-test.sh fix-be-test-amd64.sh
    fix-be-extra-pg.py fix-be-verify.py fix-console.sh qa_lab.py
    verifications_test.go verify_report_test.go
""".split()
FE_FILES = ["fe-cross-access.mjs", "fe-dist-monitor.mjs", "fe-supplement2.mjs"]
LOCK_FILES = ("go.mod go.sum go.work go.work.sum app/sqlconsole/go.mod app/sqlconsole/go.sum "
              "deploy/production/sql-console/Dockerfile deploy/production/sql-console/Dockerfile.dockerignore").split()


def require(value, reason):
    if not value:
        raise SystemExit(reason)


def sha(data):
    return hashlib.sha256(data).hexdigest()


def dump(obj):
    return json.dumps(obj, ensure_ascii=False, indent=2) + "\n"


def git(root, *args):
    return subprocess.check_output(
        ["git", "--no-optional-locks", "-C", str(root), *args],
        env=dict(os.environ, GIT_NO_LAZY_FETCH="1", GIT_TERMINAL_PROMPT="0"))


def files(root):
    for path in root.rglob("*"):
        require(not path.is_symlink(), f"symlink {path}")
        if not path.is_dir():
            require(path.is_file(), f"not a regular file {path}")
            yield path.relative_to(root).as_posix(), path


def verify_export(path, expected):
    remaining = expected.copy()
    for name, file in files(path):
        data = file.read_bytes()
        oid = hashlib.sha1(b"blob %d\0" % len(data) + data).hexdigest()
        mode = "100755" if file.stat().st_mode & 0o111 else "100644"
        require(remaining.pop(name, None) == (mode, oid), f"untracked or changed {file}")
    require(not remaining, f"missing files in {path}: {list(remaining)[:3]}")


def source(repo, record, qa):
    binding = record["history"][-1]
    wt = Path(binding["path"]).resolve(strict=True)
    require(binding["repo"] == repo and binding["change"] == CHANGE.name, "wrong binding")
    require(Path(binding["changeRoot"]).resolve() == CHANGE, "wrong specification root")
    exports = [e for e in record["exports"] if Path(e["path"]).parent.resolve() == qa]
    require(len(exports) == 2, f"need exactly two exports of {repo} in {qa}")
    runs = {}
    for e in exports:
        path = Path(e["path"])
        require(path.is_dir() and not path.is_symlink(), f"invalid export {path}")
        modes = re.findall(r"(?:^|[-_.])(test|build)(?=$|[-_.])", path.name)
        require(len(modes) == 1 and modes[0] not in runs, f"ambiguous test/build path {path}")
        require(e["generation"] == binding["generation"], f"stale generation {repo}")
        runs[modes[0]] = e
    test, build = runs["test"], runs["build"]
    require(test["run"] != build["run"] and all(test[k] == build[k] for k in
            ("commit", "tree", "generation", "digest")), f"export mismatch {repo}")
    commit, tree, timestamp = git(wt, "show", "-s", "--format=%H %T %ct", "HEAD").decode().split()
    require(commit == test["commit"] and tree == test["tree"], f"HEAD drift {repo}")
    require(0 < int(timestamp) <= time.time() + 300, "unexpected commit timestamp")
    require(git(wt, "branch", "--show-current").decode().strip() == binding["branch"], "branch drift")
    require(not git(wt, "status", "--porcelain", "--untracked-files=normal"), f"dirty worktree {wt}")
    evidence = f"reviewed {repo} {test['generation']} {commit} {test['digest']}"
    require(any(x == evidence or x.startswith(evidence + " ") for x in
                (CHANGE / "review.md").read_text().splitlines()), f"missing review {repo}")
    tracked = {}
    for entry in git(wt, "ls-tree", "-rz", commit).split(b"\0"):
        if entry:
            meta, name = entry.split(b"\t", 1)
            mode, kind, oid = meta.decode().split()
            require(kind == "blob" and mode in ("100644", "100755"), "unsupported tree entry")
            tracked[os.fsdecode(name)] = (mode, oid)
    for e in exports:
        verify_export(Path(e["path"]), tracked)
    return dict(commit=commit, tree=tree, timestamp=int(timestamp), generation=test["generation"],
                digest=test["digest"], files=len(tracked), test=test["path"], build=build["path"],
                testRun=test["run"], buildRun=build["run"])


def read_scripts():
    result = {}
    for (path, want), names in zip(ARCHIVES.items(), (BE_FILES, FE_FILES)):
        require(sha(path.read_bytes()) == want, f"changed evidence {path}")
        with zipfile.ZipFile(path) as src:
            for name in names:
                result[name] = src.read("logs/" + name).decode()
    verifier = DIRECT / "formal/verify-pressure.py"
    require(sha(verifier.read_bytes()) == "b2fcfc27862ce15b65c7ecc0d07126c0e014928f0fe94cab3eb5299d7ca0d1ef",
            "changed D8 verifier")
    result["formal/verify-pressure.py"] = verifier.read_text()
    return result


def repoint(scripts, be, go_version):
    previous = json.loads((DIRECT / "candidate.json").read_text())
    old, new = previous["commit"], be["commit"]
    for name in ("fix-be-test.sh", "fix-be-test-amd64.sh", "fix-be-build.sh", "fix-be-package.py"):
        original = scripts[name]
        updated = original.replace(old, new).replace(previous["tree"], be["tree"])
        scripts[name] = updated.replace(old[:7], new[:7])
    package = scripts["fix-be-package.py"]
    for key, value in (("commit_time = 1798474174", f"commit_time = {be['timestamp']}"),
                       ('"buildRun": 19', f'"buildRun": {be["buildRun"]}'),
                       ('"go": "1.25.0"', f'"go": "{go_version}"')):
        require(package.count(key) == 1, "unexpected packager")
        package = package.replace(key, value)
    require(new in package and be["tree"] in package, "missing package identity")
    scripts["fix-be-package.py"] = package
    scripts["fix-be-old-runnable.id"] = previous["image"]["manifest"] + "\n"
    for name in ("boundary", "dual"):
        dest = Path(be["test"]) / f"app/gateway/formal_{name}_test.go"
        require(not dest.exists(), f"refusing to shadow {dest}")
        src = dest.parents[3] / "logs" / f"fix-be-{name}_test.go"
        scripts[f"fix-be-{name}-overlay.json"] = dump({"Replace": {str(dest): str(src)}})


def commands(metadata, fe_delivery):
    be, fe = metadata[BE], metadata[FE]
    # Bind the historical FE commands to previously reviewed literals. Never
    # execute arbitrary replacement commands from mutable gate records.
    build, test = (fe_delivery[k + "Command"] for k in ("build", "test"))
    require(sha(build.encode()) == "ad97583abc08f1880e41cec705d7168de80bb917dcf72052d5097d833fd9c822",
            "changed FE build command")
    require(sha(test.encode()) == "a8a4aec4467c483379c2ea754ba89eff421d44b09225c0349b84a2cdd30d4a1a",
            "changed FE test command")
    old_path = "../QuantLab-FE-add-admin-sql-console-71dcf72-build-6/web.tar.gz"
    require(test.count(old_path) == 1, "unexpected FE path")
    test = test.replace(old_path, '"$QL_SQL_FE_ROOT/web.tar.gz"')
    fe_lock = 'shasum -a 256 -c "$LOGS/fe-lock.sha256"'
    be_lock = 'shasum -a 256 -c "$LOGS/be-lock.sha256"'
    return [
        ("fe-build", fe["build"], [fe_lock, *build.split(" && "), fe_lock,
            'shasum -a 256 web.tar.gz > "$LOGS/web.sha256"']),
        ("fe-test", fe["test"], [fe_lock, *test.split(" && "), fe_lock]),
        ("be-console", be["test"], [be_lock, "cd app/sqlconsole", 'sh "$LOGS/fix-console.sh"']),
        ("be-service", be["test"], [be_lock, 'sh "$LOGS/fix-be-test.sh"']),
        ("be-build", be["build"], [be_lock, 'sh "$LOGS/fix-be-build.sh"',
            'python3 -B "$LOGS/fix-be-package.py"',
            'shasum -a 256 ' + be["file"] + ' > "$LOGS/backend-archive.sha256"']),
        ("verify", be["test"], [be_lock, 'python3 -B "$LOGS/fix-be-verify.py"',
            'python3 -B "$LOGS/package-check.py"']),
        ("pressure", be["test"], ['cd app/sqlconsole', 'python3 -B scripts/pressure.py "$QA/pressure"',
            'python3 -B "$LOGS/archive-pressure.py"', 'python3 -B "$LOGS/formal/verify-pressure.py"']),
    ]


def phase_shell(cwd, steps, name, prior, meta):
    lines = ["#!/bin/sh", "set -eu", "umask 077", "unset PYTHONOPTIMIZE",
             "export QA=" + shlex.quote(meta["qa"]), 'export LOGS="$QA/logs"',
             "export QL_SQL_FE_ROOT=" + shlex.quote(meta[FE]["build"]),
             'export GOPROXY=off GOTOOLCHAIN=local',
             'test "$(go env GOVERSION)" = ' + shlex.quote("go" + meta["go"]),
             'test "$(node --version)" = ' + shlex.quote(meta["node"])]
    if prior:
        lines.append(f'test -f "$LOGS/{prior}.ok"')
    lines += [f'mkdir "$LOGS/{name}.started"', 'cd ' + shlex.quote(cwd),
              f'exec > "$LOGS/{name}.log" 2>&1', "date", *steps, "date", f': > "$LOGS/{name}.ok"']
    return "\n".join(lines) + "\n"


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("qa", type=Path)
    args = parser.parse_args()
    os.umask(0o077)
    qa = args.qa.resolve(strict=True)
    logs = qa / "logs"
    require(not logs.exists() and not (qa / "pressure").exists(), "use a new QA root")
    record = json.loads((CHANGE / "isolation.json").read_text())["repos"]
    gates = json.loads((CHANGE / "gates.json").read_text())["deliveries"]
    scripts = read_scripts()
    be, fe = (source(repo, record[repo], qa) for repo in (BE, FE))
    env = dict(os.environ, GOTOOLCHAIN="local", GOPROXY="off")
    version = subprocess.check_output(["go", "env", "GOVERSION"], cwd=qa, env=env, text=True).strip()
    require(re.fullmatch(r"go\d+\.\d+\.\d+", version), "unexpected Go version")
    node = subprocess.check_output(["node", "--version"], cwd=qa, text=True).strip()
    for repo, data, names in ((BE, be, LOCK_FILES), (FE, fe, ["package-lock.json"])):
        root = Path(data["test"])
        hashes = [sha((root / path).read_bytes()) + "  " + path + "\n" for path in names]
        lock = "".join(hashes)
        data["dependencyLock"] = sha(lock.encode()) if repo == BE else hashes[0].split()[0]
        data["previousLock"] = gates[repo]["dependencyLock"]
        scripts["be-lock.sha256" if repo == BE else "fe-lock.sha256"] = lock
    be["file"] = f"dist/quantlab-sql-{be['commit'][:7]}-linux-amd64.tar.gz"
    fe["file"] = "web.tar.gz"
    meta = {"qa": str(qa), "go": version[2:], "node": node, BE: be, FE: fe}
    repoint(scripts, be, meta["go"])
    scripts["exports.json"] = dump(meta)
    scripts["archive-pressure.py"] = PRESSURE
    scripts["package-check.py"] = PACKAGE_CHECK
    instructions = ["Run each phase from QA in order. Stop at any failure. Use a fresh export to retry.",
                    "Do not run other tests or builds during the pressure phase."]
    prior = ""
    for name, cwd, steps in commands(meta, json.loads((CHANGE/"deploy-1230/history/gates.json").read_text())["deliveries"][FE]):
        if name=="pressure": continue
        scripts[name + ".sh"] = phase_shell(cwd, steps, name, prior, meta)
        instructions.append(f"sh logs/{name}.sh")
        prior = name
    scripts["README.txt"] = "\n".join(instructions) + "\n"
    for name, contents in scripts.items():
        if name.endswith(".py"):
            compile(contents, name, "exec")
        elif name.endswith(".sh") or name.endswith("/docker"):
            subprocess.run(["sh", "-n"], input=contents, text=True, check=True)
    logs.mkdir()
    for name, contents in scripts.items():
        path = logs / name
        path.parent.mkdir(exist_ok=True)
        with path.open("x") as f:
            f.write(contents)
        if name.endswith(".sh") or name.endswith("/docker"):
            path.chmod(0o700)
    print(dump(meta))
    print(scripts["README.txt"])


PRESSURE = '''from pathlib import Path
import shutil, zipfile
logs = Path(__file__).resolve().parent
data, output = logs.parent / "pressure", logs / "formal"
raw = sorted(data.glob("round-*"))
if len(raw) != 27:
    raise ValueError("incomplete D8 run")
shutil.copyfile(data / "report.json", output / "pressure-linux.json")
with zipfile.ZipFile(output / "pressure-raw.zip", "x", zipfile.ZIP_DEFLATED) as z:
    for path in raw:
        z.write(path, path.name)
'''


PACKAGE_CHECK = r'''"""Compare both archives with their independent exports without extracting files."""
from pathlib import Path, PurePosixPath
import hashlib, json, tarfile
logs = Path(__file__).resolve().parent
meta = json.loads((logs / "exports.json").read_text())

def require(ok, message):
    if not ok:
        raise ValueError(message)

def digest(blob):
    return hashlib.sha256(blob).hexdigest()

def manifest(path):
    items = {}
    for p in path.rglob("*"):
        require(not p.is_symlink(), "unexpected symlink")
        if not p.is_dir():
            require(p.is_file(), "unexpected entry")
            items[p.relative_to(path).as_posix()] = digest(p.read_bytes())
    return items

for repo, subdir, label in (("QuantLab", "stage", "backend-archive"), ("QuantLab-FE", "dist", "web")):
    data = meta[repo]
    root = Path(data["build"])
    package = root / data["file"]
    expected = manifest(root / subdir)
    require(digest(package.read_bytes()) == (logs / (label + ".sha256")).read_text().split()[0], "changed archive")
    seen = {}
    with tarfile.open(package) as archive:
        for item in archive:
            path = PurePosixPath(item.name)
            require(not path.is_absolute() and ".." not in path.parts, "invalid path")
            if item.isdir():
                continue
            key = str(path)
            require(item.isfile() and key not in seen, "duplicate or special file")
            seen[key] = digest(archive.extractfile(item).read())
    require(expected and seen == expected, "archive differs from build export")
    if repo == "QuantLab":
        info = json.loads((root / "stage/candidate.json").read_text())
        require(len(expected) == 20 and all(info[k] == data[k] for k in ("commit","tree","buildRun")), "wrong candidate")
        require(info["go"] == meta["go"] and info["enabledByDefault"] is False, "unexpected defaults")
        require(info["dependencyLockSHA256"] == data["dependencyLock"] == expected["dependency-lock.sha256"], "wrong lock")
    else:
        require("index.html" in expected and expected == manifest(Path(data["test"]) / "dist"), "tested Web differs")
    (logs / (label + "-files.sha256")).write_text("".join(f"{seen[k]}  {k}\n" for k in sorted(seen)))
    print(repo, len(seen), "files verified", digest(package.read_bytes()))
'''


if __name__ == "__main__":
    main()
