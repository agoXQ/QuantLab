#!/usr/bin/env python3
"""Exercise SQL console overhead against three loopback-only disposable PG16 instances."""

import argparse
import concurrent.futures
import contextlib
import json
import os
from pathlib import Path
import secrets
import subprocess
import tempfile
import threading
import time

ROOT = Path(__file__).resolve().parents[1]
MODES = ("off", "read", "write")


def run(*command, env=None, timeout=60):
    return subprocess.run(command, env=env, cwd=ROOT, check=True, text=True,
                          stdout=subprocess.PIPE, timeout=timeout).stdout.strip()


@contextlib.contextmanager
def database(image, *, host_client=True):
    # Create by ID and stop only the containers created by this invocation.
    password = secrets.token_hex(24)
    name = "ql-console-load-" + secrets.token_hex(6)
    network = ["--publish", "127.0.0.1::5432"] if host_client else ["--network", "none"]
    instance = run(
        "docker", "run", "--rm", "--detach", "--name", name, "--cpus=1", "--memory=1g",
        *network, "--env", "POSTGRES_PASSWORD",
        "--env", "POSTGRES_USER=ql_test", "--env", "POSTGRES_DB=ql_test",
        image, "postgres", "-c", "max_connections=80", "-c", "log_statement=none",
        "-c", "log_min_error_statement=panic", "-c", "log_parameter_max_length=0",
        "-c", "log_parameter_max_length_on_error=0", env=dict(os.environ, POSTGRES_PASSWORD=password),
        timeout=240)
    try:
        for _ in range(90):
            if subprocess.call(["docker", "exec", instance, "pg_isready", "-h", "127.0.0.1",
                                "-U", "ql_test", "-d", "ql_test", "-q"]) == 0:
                break
            time.sleep(1)
        else:
            raise RuntimeError("PostgreSQL fixture did not become ready")
        host = run("docker", "port", instance, "5432/tcp") if host_client else "127.0.0.1:5432"
        if not host.startswith("127.0.0.1:") or not host.split(":")[1].isdigit():
            raise RuntimeError("expected a loopback-only test port")
        yield instance, f"postgres://ql_test:{password}@{host}/ql_test?sslmode=disable"
    finally:
        run("docker", "stop", "--time", "5", instance)


def sample_memory(instance, dest, stopped):
    # cgroup total includes the PostgreSQL page cache. Save raw observations.
    with dest.open("x", encoding="utf-8") as stream:
        while not stopped.is_set():
            size = run("docker", "exec", instance, "sh", "-c",
                       "cat /sys/fs/cgroup/memory.current 2>/dev/null || cat /sys/fs/cgroup/memory/memory.usage_in_bytes")
            print(time.time_ns(), int(size), file=stream, flush=True)
            stopped.wait(5)


def linux_runner():
    # Use the pinned production Go toolchain. No site configuration, DSNs or
    # files from the surrounding repository enter the test image.
    image = run("docker", "build", "-q", "-f", "scripts/Pressure.Dockerfile", ".", timeout=300)
    if not image.startswith("sha256:"):
        raise RuntimeError("pressure image missing")
    return image


def client_command(binary, instance):
    flags = ["-test.run=^TestSQLPressure$", "-test.v", "-test.timeout=15m"]
    if isinstance(binary, Path):
        return [str(binary), *flags]
    # Separate cgroups, one private loopback namespace per pair. Avoid Docker
    # Desktop port forwarding and keep the database unreachable from the host.
    return ["docker", "run", "--rm", "--network", "container:" + instance,
            "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
            "--cpus=1", "--memory=256m", "--tmpfs", "/tmp:rw,nosuid,noexec,size=16m,mode=1777",
            "--env", "QL_SQL_TEST_DSN", "--env", "QL_SQL_PRESS_MODE",
            "--env", "QL_SQL_PRESS_ROUND", "--env", "QL_SQL_PRESS_WARMUP",
            "--env", "QL_SQL_PRESS_DURATION", "--env", "QL_SQL_PRESS_START", binary, *flags]


def measure(binary, directory, slot, db, number, mode, smoke, start):
    instance, dsn = db
    prefix = directory / f"round-{number}-slot-{slot}-{mode}"
    env = dict(os.environ, QL_SQL_TEST_DSN=dsn, QL_SQL_PRESS_MODE=mode,
               QL_SQL_PRESS_START=str(start), QL_SQL_PRESS_ROUND=str(number), QL_SQL_PRESS_WARMUP="1s" if smoke else "2m",
               QL_SQL_PRESS_DURATION="5s" if smoke else "10m")
    stop = threading.Event()
    with concurrent.futures.ThreadPoolExecutor(1) as sampler:
        memory = sampler.submit(sample_memory, instance, prefix.with_suffix(".memory"), stop)
        try:
            with prefix.with_suffix(".log").open("x", encoding="utf-8") as log:
                result = subprocess.run(client_command(binary, instance),
                                        cwd=ROOT / "internal/console", env=env, timeout=930,
                                        stdout=log, stderr=subprocess.STDOUT, check=False)
        finally:
            stop.set()
        memory.result()
    lines = prefix.with_suffix(".log").read_text().splitlines()
    data = [json.loads(line.split(" ", 1)[1]) for line in lines if line.startswith("QL_PRESSURE ")]
    if len(data) != 1 or data[0]["Mode"] != mode or data[0]["Round"] != number:
        raise RuntimeError(f"incomplete measurement in {prefix}.log")
    m = data[0]
    m.update(Slot=slot, TestExit=result.returncode,
             PeakPGCgroupBytes=max(int(s.split()[1]) for s in prefix.with_suffix(".memory").read_text().splitlines()))
    prefix.with_suffix(".json").write_text(json.dumps(m, indent=2) + "\n")
    print(prefix.name, json.dumps(m), flush=True)
    return m


def compare(samples):
    starts = {samples[mode].get("StartUnixMS") for mode in MODES}
    if len(starts) != 1 or not samples["off"].get("StartUnixMS"):
        raise RuntimeError("business replay clocks are not aligned")
    baseline = samples["off"]
    if baseline["P95MS"] <= 0 or baseline["TPS"] <= 0:
        raise RuntimeError("invalid baseline")
    for metrics in samples.values():
        metrics["P95Increase"] = metrics["P95MS"] / baseline["P95MS"] - 1
        metrics["TPSDrop"] = 1 - metrics["TPS"] / baseline["TPS"]
        metrics["WithinBudget"] = (metrics["TestExit"] == 0 and metrics["P95Increase"] <= .050000000001
                                   and metrics["TPSDrop"] <= .050000000001)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("output", type=Path, help="new directory, must not already exist")
    parser.add_argument("--smoke", action="store_true", help="1s warm-up, 5s window, one round, no performance acceptance")
    parser.add_argument("--host-client", action="store_true", help="diagnose Docker host port forwarding separately")
    args = parser.parse_args()
    out = args.output.resolve()
    out.mkdir(mode=0o700, parents=True, exist_ok=False)
    image = os.environ.get("QL_SQL_PRESS_IMAGE", "postgres:16-alpine")
    measurements = []
    with tempfile.TemporaryDirectory() as tmp, contextlib.ExitStack() as stack:
        if args.host_client:
            binary = Path(tmp) / "console.test"
            run("go", "test", "-c", "-o", str(binary), "./internal/console",
                env=dict(os.environ, GOWORK="off", CGO_ENABLED="1"), timeout=300)
        else:
            binary = linux_runner()
        dbs = [stack.enter_context(database(image, host_client=args.host_client)) for _ in MODES]
        ids = [run("docker", "inspect", "-f", "{{.Image}}", item[0]) for item in dbs]
        if len(set(ids)) != 1:
            raise RuntimeError("test instances use different image digests")
        print("Started", ids[0], "smoke" if args.smoke else "full", flush=True)
        for number in range(1, 2 if args.smoke else 4):
            # The Linux clients share one VM clock. Allow for fixture setup;
            # a late client fails instead of shifting its replay window.
            now = time.time() if args.host_client else int(run("docker", "exec", dbs[0][0], "date", "+%s"))
            start = int(now) + 12
            with concurrent.futures.ThreadPoolExecutor(3) as pool:
                jobs = [pool.submit(measure, binary, out, slot+1, db, number,
                                    MODES[(slot + number - 1) % 3], args.smoke, start)
                        for slot, db in enumerate(dbs)]
                samples = {m["Mode"]: m for m in (j.result() for j in jobs)}
            compare(samples)
            measurements.append(samples)
            report = {"Image": ids[0], "Client": "host" if args.host_client else binary, "Smoke": args.smoke, "Rounds": measurements}
            (out / "report.json").write_text(json.dumps(report, indent=2) + "\n")
            if any(m["TestExit"] for m in samples.values()):
                raise SystemExit("fixture failure or safety budget exceeded, see report.json")
    if args.smoke:
        print("Smoke only. Performance budget not evaluated for acceptance.")
    elif not all(m["WithinBudget"] for r in measurements for m in r.values()):
        raise SystemExit("5% budget exceeded in one or more rounds")
    else:
        print("All three rounds within budget")


if __name__ == "__main__":
    main()
