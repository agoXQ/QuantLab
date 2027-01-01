#!/usr/bin/env python3
"""Prepare local synthetic deployment rehearsals after prepare-tests.py's verify phase.

python3 -B prepare-labs.py QA [--check]
python3 -IB QA/logs/labs/run.py

The preparation step never calls Docker, executes a fixture or contacts any service.
Only the second command uses the local Docker cache and temporary lab resources.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import tarfile

CHANGE = Path(__file__).resolve().parents[1]
PREVIOUS = CHANGE / "deploy-ready-1229"
SUMS = "1f193c57c259d458cec8f29a47ade4a4064e8af1de0e5d85fb20bbc1b63a89b0"
GATEWAY = "70ae921453710da009524306e0d6fc53db91dcde0b7d9c8c0420ad4038878f4d"
OLD_TAG = "d4f9c9f-9f3258495fd2"
OLD_IMAGE = "sha256:06d583f5a007427099b424893bf5508af648addc970f9c715dc38a192fd0c7b1"
OLD_PACKAGE = "e8679f14d7d3e87d7d23113b05ff2351405e119b003feeb23fc69a106de0dc18"
OLD_ROOT = "/private/tmp/ql-direct-final-1229-0006/QuantLab-add-admin-sql-console-d4f9c9f-test-18"
BE, FE = "QuantLab", "QuantLab-FE"


def require(condition, reason):
    if not condition:
        raise ValueError(reason)


def sha(data):
    return hashlib.sha256(data).hexdigest()


def regular(path):
    require(path.is_file() and path.resolve() == path, f"expected regular file: {path}")
    return path.read_bytes()


def exports(qa):
    """Check the two independent test/build pairs and retain the verified package hashes."""
    logs = qa / "logs"
    records = json.loads(regular(CHANGE / "isolation.json"))["repos"]
    inputs = {}

    def read(path):
        data = regular(path)
        inputs[path.relative_to(qa).as_posix()] = sha(data)
        return data

    meta = json.loads(read(logs / "exports.json"))
    require(meta["qa"] == str(qa), "QA root mismatch")
    read(logs / "verify.ok")
    packages = {}
    for repo, name in ((BE, "backend-archive"), (FE, "web")):
        item, records_for_repo = meta[repo], records[repo]
        require(item["testRun"] != item["buildRun"] and item["test"] != item["build"],
                "test and build must be independent")
        require(item["generation"] == records_for_repo["history"][-1]["generation"],
                f"stale generation: {repo}")
        for mode in ("test", "build"):
            root = Path(item[mode])
            require(root.parent == qa and root.resolve() == root and root.is_dir(), "invalid export")
            entry, = [e for e in records_for_repo["exports"] if e["path"] == str(root)]
            require(entry["run"] == item[mode + "Run"] and all(entry[key] == item[key] for key in
                    ("commit", "tree", "digest", "generation")), f"export mismatch: {repo}/{mode}")
        filename = ("dist/quantlab-sql-" + item["commit"][:7] + "-linux-amd64.tar.gz"
                    if repo == BE else "web.tar.gz")
        require(item["file"] == filename, "wrong package name")
        package = Path(item["build"]) / filename
        digest = sha(read(package))
        require(read(logs / (name + ".sha256")).decode().split() == [digest, filename],
                f"archive mismatch: {repo}")
        packages[repo] = {"path": str(package), "sha256": digest}

    be = meta[BE]
    with tarfile.open(packages[BE]["path"], "r:gz") as archive:
        members = archive.getmembers()
        require(len(members) == len({m.name for m in members}) == 20, "unexpected package entries")
        files = {}
        for member in members:
            name = member.name
            require(member.isfile() and not Path(name).is_absolute() and ".." not in Path(name).parts,
                    "unsafe entry")
            data = archive.extractfile(member).read()
            files[name] = sha(data)
            if name.startswith(("app/", "deploy/")):
                for mode in ("test", "build"):
                    require(read(Path(be[mode]) / name) == data, f"{mode} fixture drift: {name}")
        manifest = "".join(f"{files[k]}  {k}\n" for k in sorted(files))
        require(read(logs / "backend-archive-files.sha256").decode() == manifest, "archive file drift")
        candidate = json.loads(archive.extractfile("candidate.json").read())
    require(candidate["change"] == CHANGE.name and candidate["enabledByDefault"] is False
            and candidate["platform"] == "linux/amd64" and candidate["go"] == meta["go"]
            and all(candidate[k] == be[k] for k in ("commit", "tree", "buildRun"))
            and candidate["dependencyLockSHA256"] == be["dependencyLock"] == files["dependency-lock.sha256"],
            "candidate does not match export")
    image = candidate["image"]
    require(re.fullmatch(r"quantlab-sql-console:" + re.escape(be["commit"][:7]) + r"-[0-9a-f]{12}",
                         image["tag"]), "unexpected image tag")
    for key in ("config", "manifest"):
        require(re.fullmatch("sha256:[0-9a-f]{64}", image[key]), "invalid image identity")
    for record in ("fix-be-build-image-metadata.json", "fix-be-test-amd64-metadata.json"):
        proof = json.loads(read(logs / record))
        require(proof["containerimage.digest"] == image["manifest"] and
                proof["containerimage.config.digest"] == image["config"], "build/test image mismatch")
    require(read(logs / "fix-be-build-runnable.id").decode().strip() == image["manifest"],
            "unexpected local executor ID")
    read(Path(be["test"]) / "app/gateway/sql_console_stack_test.go")
    return dict(exports=meta, packages=packages, candidate=candidate, inputs=inputs)


def render(proof):
    checksums = regular(PREVIOUS / "SHA256SUMS")
    require(sha(checksums) == SUMS, "historical rehearsal inventory changed")
    expected = {name: digest for digest, name in
                (line.split() for line in checksums.decode().splitlines())}
    scripts = {}
    for name in ("cold-start.json", "read-only.template.json", "compose-image.env.example",
                 "gateway-disabled.env.example", "direct-stack.overlay", "verify-drafts.py",
                 "cold-start-lab.py", "direct-lab.py", "pg-lab.py"):
        data = regular(PREVIOUS / name)
        require(sha(data) == expected[name], f"historical file changed: {name}")
        scripts[name] = data.decode()
    gateway = regular(CHANGE / "deploy-prereqs-1228/gateway-lab.py")
    require(sha(gateway) == GATEWAY, "gateway fixture changed")
    scripts["gateway-lab.py"] = gateway.decode()

    def replace(name, literal, new):
        require(scripts[name].count(literal) == 1, f"unexpected substitution in {name}")
        scripts[name] = scripts[name].replace(literal, new)

    image = proof["candidate"]["image"]
    for name in ("cold-start-lab.py", "direct-lab.py", "verify-drafts.py", "compose-image.env.example"):
        replace(name, OLD_TAG, image["tag"].split(":")[1])
    for name in ("cold-start-lab.py", "direct-lab.py"):
        replace(name, OLD_IMAGE, image["manifest"])
    for name in ("verify-drafts.py", "pg-lab.py"):
        replace(name, OLD_PACKAGE, proof["packages"][BE]["sha256"])
    replace("direct-lab.py", json.dumps(OLD_ROOT), repr(proof["exports"][BE]["test"]))
    # The runner uses umask 077. The gateway UID needs the public test CA and
    # executable in its read-only mount, never the sibling private key directory.
    public_ca = '    (lab / "ca.crt").write_bytes((proxy / "tls.crt").read_bytes())'
    replace("direct-lab.py", public_ca, public_ca + '\n'
            '    lab.chmod(0o755)\n'
            '    (lab / "gateway.test").chmod(0o755)\n'
            '    (lab / "ca.crt").chmod(0o644)')
    # The production command line overrides the value in postgresql.conf.
    # Check the effective value after both the enable and rollback reloads.
    before = '            require(sql("postgres", "SHOW ssl") == expect, "incorrect TLS status")'
    replace("pg-lab.py", before, before + '\n'
            '            require(sql("postgres", "SHOW max_connections") == "80", "max_connections changed")\n'
            '            print("reload ssl=" + expect + " max_connections=80")')
    replace("gateway-lab.py", "复演命令（规格主仓根目录）", "复演命令（演练目录）")
    replace("gateway-lab.py", "openspec/changes/add-admin-sql-console/deploy-prereqs-1228/", "")
    # The historical messages say "accepted". The new candidate still needs review.
    for name, label in (("cold-start-lab.py", "image"), ("direct-lab.py", "executor"),
                        ("verify-drafts.py", "package"), ("verify-drafts.py", "tag")):
        replace(name, "accepted " + label, "candidate " + label)
    scripts["pg-lab.py"] = scripts["pg-lab.py"].replace("accepted package", "candidate package")
    require("state,expires_at,accepted_at,next_check)" in scripts["direct-lab.py"]
            and "candidate_at" not in scripts["direct-lab.py"], "crash fixture column drift")
    scripts["proof.json"] = json.dumps(proof, indent=2, ensure_ascii=False) + "\n"
    scripts["run.py"] = RUNNER
    for name, contents in scripts.items():
        if name.endswith(".py"):
            compile(contents, name, "exec")
    scripts["SHA256SUMS"] = "".join(f"{sha(v.encode())}  {k}\n" for k, v in sorted(scripts.items()))
    return scripts


RUNNER = r'''"""Run all local rehearsals. Each invocation has its own result directory."""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
from datetime import datetime, timezone

os.umask(0o077)
here = Path(__file__).resolve().parent
qa = here.parents[1]

def verify(path, expected):
    if path.resolve() != path or hashlib.sha256(path.read_bytes()).hexdigest() != expected:
        raise ValueError("unexpected input: " + str(path))

for line in (here / "SHA256SUMS").read_text().splitlines():
    digest, name = line.split()
    verify(here / name, digest)
proof = json.loads((here / "proof.json").read_text())
if proof["exports"]["qa"] != str(qa):
    raise ValueError("QA root mismatch")
for path, digest in proof["inputs"].items():
    verify(qa / path, digest)
if (qa / "logs/pressure.started").exists() and not (qa / "logs/pressure.ok").exists():
    raise SystemExit("Do not run rehearsals during D8 pressure testing.")

env = {k: v for k, v in os.environ.items() if not k.startswith(
       ("PG", "SQL_CONSOLE", "QUANTLAB_", "QL_", "COMPOSE_", "PYTHON", "GOFLAGS"))}
env.update(GOPROXY="off", GOTOOLCHAIN="local", GOSUMDB="off", GOWORK="auto")
endpoint = subprocess.check_output(
    ["docker", "context", "inspect", "--format", "{{.Endpoints.docker.Host}}"],
    text=True, env=env, timeout=20).strip()
if not endpoint.startswith("unix:///") or not (env.get("DOCKER_HOST") or endpoint).startswith("unix:///"):
    raise SystemExit("local Docker Unix socket required")
version = subprocess.check_output(["go", "env", "GOVERSION"], env=env, cwd=qa, text=True).strip()
if version != "go" + proof["exports"]["go"]:
    raise ValueError("Go toolchain changed")
archive = proof["packages"]["QuantLab"]["path"]
image = proof["candidate"]["image"]["manifest"]
phases = [
    ("verify-drafts", [archive], ["PASS cold-start.json", "PASS read-only.template.json",
                                 "PASS rejected second admin"]),
    ("cold-start-lab", [], ["PASS " + image, "SIGTERM exit=0"]),
    ("gateway-lab", [], ["PASS " + case + " uid=" for case in
                        ("gateway", "without-ops", "without-sql", "legacy-even-with-ops",
                         "executor", "wrong-uid-in-sql-group")]),
    ("direct-lab", [], [image, "11 direct targets, no write credential, ID 2 rejected",
                        "Verified pending operation resolution with writes disabled",
                        "Verified sanitized proxy, gateway, executor, control DB, PG and monitor outputs",
                        *["Verified phase: " + p for p in
                          ("peer", "closed", "reader", "second", "write", "revoked", "offline", "disabled")]]),
    ("pg-lab", [archive], ["previous pg_verifybackup and isolated recovery OK",
                           "postchange pg_verifybackup and isolated recovery OK",
                           "reload ssl=on max_connections=80", "reload ssl=off max_connections=80",
                           "reload without restart", "TLS/HBA settings restored",
                           "PASS disposable lab only"]),
]
def now():
    return datetime.now(timezone.utc).isoformat()

result = Path(tempfile.mkdtemp(prefix="results-", dir=here))
print("Local lab logs", result, flush=True)
report = {"started": now(), "packages": proof["packages"], "image": image, "results": {}}
for name, args, expected in phases:
    log = result / (name + ".log")
    print(now(), "starting", name, flush=True)
    with log.open("xb") as output:
        proc = subprocess.run([sys.executable, "-IB", str(here / (name + ".py")), *args],
                              cwd=here, env=env, stdout=output, stderr=subprocess.STDOUT)
    text = log.read_text()
    if proc.returncode or not all(s in text for s in expected):
        raise SystemExit("failed: " + str(log))
    report["results"][name] = {"finished": now(), "log": log.name,
                               "sha256": hashlib.sha256(log.read_bytes()).hexdigest()}
    print(now(), "passed", name, flush=True)
(result / "passed.json").write_text(json.dumps(report, indent=2) + "\n")
'''


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("qa", type=Path)
    parser.add_argument("--check", action="store_true", help="validate inputs and render in memory only")
    args = parser.parse_args()
    qa = args.qa.resolve(strict=True)
    proof = exports(qa)
    scripts = render(proof)
    print(json.dumps({"packages": proof["packages"], "image": proof["candidate"]["image"]}, indent=2))
    if args.check:
        return
    os.umask(0o077)
    dest = qa / "logs/labs"
    dest.mkdir()
    for name, contents in scripts.items():
        with (dest / name).open("x") as output:
            output.write(contents)
    print("Prepared local fixtures:", dest)
    print("Run separately after pressure tests: python3 -IB \"$QA/logs/labs/run.py\"")


if __name__ == "__main__":
    main()
