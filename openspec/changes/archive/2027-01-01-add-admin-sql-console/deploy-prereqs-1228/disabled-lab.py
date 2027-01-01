"""Exercise only the non-listening startup path of the accepted image without any database."""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import time

here = Path(__file__).resolve().parent
tag = "quantlab-sql-console:4dda0fb-48b79f35289c"
digest = "sha256:69ac9dfed16569ff91a3b6fced5b6e0de056bd7c2aea71f43ee86f5d98f53693"
config = here / "executor-disabled.json"


def require(ok, reason):
    if not ok:
        raise RuntimeError(reason)


def docker(*cmd):
    return subprocess.check_output(["docker", *cmd], text=True, timeout=90).strip()


def main():
    endpoint = os.getenv("DOCKER_HOST") or docker("context", "inspect", "--format",
                                                 "{{.Endpoints.docker.Host}}")
    require(endpoint.startswith("unix://"), "requires local Docker")
    require(not config.is_symlink(), "unexpected symlink")
    data = config.read_bytes()
    require(hashlib.sha256(data).hexdigest() == "f55b18a083abf42dd7c85814344931d1882cad98c3bbeddfa8715922cd8d1d2c", "different configuration")
    cfg = json.loads(data)
    require(cfg["enabled"] is False and cfg["targets"] == [], "only disabled config supported")
    require(docker("image", "inspect", tag, "--format", "{{.Id}}") == digest, "wrong image")
    cid = docker("run", "-d", "--pull=never", "--platform=linux/amd64", "--network=none",
                 "--user=10003:10010", "--read-only", "--cap-drop=ALL", "--pids-limit=64",
                 "--security-opt=no-new-privileges", "--memory=256m", "--cpus=1",
                 "--mount", "type=bind,source=" + str(config) + ",target=/etc/ql-sql/config.json,readonly",
                 "--tmpfs", "/run/quantlab-sql:rw,nosuid,nodev,noexec,uid=10003,gid=10010,mode=0750",
                 digest)
    try:
        time.sleep(5)
        state = json.loads(docker("inspect", cid))[0]
        require(state["State"]["Running"] and state["HostConfig"]["NetworkMode"] == "none",
                "executor did not stay up without credentials")
        require(not state["NetworkSettings"]["Ports"] and not docker("logs", cid), "unexpected output")
        docker("stop", "--time", "15", cid)
        require(docker("inspect", "--format", "{{.State.ExitCode}}", cid) == "0", "bad stop")
        print("PASS", digest, "uid=10003:10010, no targets or secrets, no network, no logs, SIGTERM exit=0")
    finally:
        docker("rm", "-f", cid)


if __name__ == "__main__":
    main()
