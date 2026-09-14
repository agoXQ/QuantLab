#!/usr/bin/env python3
"""Isolated command doubles for the deployment integration tests."""
import hashlib
import json
import os
from pathlib import Path
import shlex
import shutil
import subprocess
import sys

command = Path(sys.argv[0]).name
args = sys.argv[1:]
root = Path(os.environ["DEPLOY_TEST_ROOT"])
mode = os.environ.get("DEPLOY_TEST_MODE", "success")
app = root / "remote"
upload = root / "upload"

if command == "go":
    if mode == "build_failure":
        sys.exit(1)
    target = Path(args[args.index("-o") + 1])
    target.write_text("new-" + target.name)
elif command == "scp":
    name = Path(args[-2]).name if args[-1].endswith("/") else args[-1].rsplit("/", 1)[-1]
    shutil.copy2(args[-2], upload / name)
elif command == "ssh":
    remote = args[-1]
    if remote == "sudo -n true":
        sys.exit(1 if mode == "sudo_failure" else 0)
    if remote.startswith("mktemp"):
        upload.mkdir(exist_ok=True)
        print("/tmp/quantlab-upload.TEST")
    elif remote.startswith("sudo -n bash -s"):
        services = shlex.split(remote)[7:]
        result = subprocess.run(["bash", "-s", "--", str(app), str(upload), *services], input=sys.stdin.read(), text=True)
        sys.exit(result.returncode)
    elif "curl -fs" in remote:
        sys.exit(22 if mode == "health_failure" else 0)
elif command == "systemctl":
    if args[0] == "restart":
        if mode == "restart_failure":
            sys.exit(1)
        (root / "running.json").write_text(json.dumps({"service": args[1].split("@", 1)[1]}))
    elif args[0] == "is-active":
        sys.exit(1 if mode == "inactive" else 0)
    elif args[0] == "show":
        print("4242")
elif command == "sha256sum":
    path = Path(args[0])
    if str(path).startswith("/proc/"):
        if mode == "stale_process":
            print("old-binary  " + str(path))
            sys.exit(0)
        state = json.loads((root / "running.json").read_text())
        path = app / "bin" / state["service"]
    print(hashlib.sha256(path.read_bytes()).hexdigest() + "  " + str(path))
elif command == "install":
    filtered = []
    i = 0
    while i < len(args):
        if args[i] in ("-o", "-g"):
            i += 2
        else:
            filtered.append(args[i])
            i += 1
    sys.exit(subprocess.call(["/usr/bin/install", *filtered]))
elif command not in ("chown", "sleep"):
    raise AssertionError("unexpected command: " + command)
