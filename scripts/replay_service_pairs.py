"""Drive the isolated ordinary, research and batch service fixtures.

Provide 36 empty, disposable PostgreSQL databases, one DSN per line in a
private file. Use a different database for each process. This diagnostic
runner does not create databases or operate on an existing application DB.
"""
import argparse
import contextlib
import hashlib
import json
import os
from pathlib import Path
import subprocess
import tempfile

from replay_bench import STATES, VERSIONS, pairs, require, validate_sample

LOADS = ("ordinary", "research", "batch")


@contextlib.contextmanager
def service(binary, dsn, name, state, version):
    env = dict(os.environ, MCP_TEST_DSN=dsn, REPLAY_WORKLOAD=name, REPLAY_STATE=state, REPLAY_VERSION=version)
    cmd = [str(binary), "-test.run=^TestReplayServiceBench$", "-test.v", "-test.timeout=30m"]
    with subprocess.Popen(cmd, stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True, env=env) as proc:
        try:
            yield proc
        finally:
            proc.stdin.close()
            proc.stdin = None
            try:
                proc.communicate(timeout=20)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait()
                raise
        require(proc.returncode == 0, f"{name} worker failed")


def observe(proc, index, order):
    print(index, order, file=proc.stdin, flush=True)
    last = ""
    for line in proc.stdout:
        if line.startswith("REPLAY_SAMPLE "):
            return json.loads(line[len("REPLAY_SAMPLE "):])
        if ".go:" in line and "://" not in line and "password" not in line.lower():
            last = line.strip()[:240]
    raise RuntimeError(f"worker closed before sending sample for pair {index} {last}")


def collect(out, binary, databases):
    sha = hashlib.sha256(binary.read_bytes()).hexdigest()
    samples = []
    for name in LOADS:
        for state in STATES:
            with contextlib.ExitStack() as live:
                warm, preload = {}, {}
                if state == "warm":
                    for v in VERSIONS:
                        warm[v] = live.enter_context(service(binary, next(databases), name, state, v))
                        preload[v] = observe(warm[v], 0, 0)
                for i in range(1, 6):
                    for pos, v in enumerate(VERSIONS if i % 2 else VERSIONS[::-1], 1):
                        row = dict(workload=name, state=state, pair=i, order=pos, version=v)
                        try:
                            if state == "warm":
                                proc = warm[v]
                                result = observe(proc, i, pos)
                                if i == 1:
                                    row["warmup"] = preload[v]
                                    row["warmup_ns"] = preload[v]["elapsed_ns"]
                            else:
                                with service(binary, next(databases), name, state, v) as proc:
                                    result = observe(proc, i, pos)
                            for k in ("version", "state", "workload", "pair", "order"):
                                require(result.get(k, row[k]) == row[k], f"wrong {k}")
                            row.update(result)
                            require(row["binary_sha256"] == sha and row["profile"] == "diagnostic",
                                    "unexpected worker build or profile")
                            row["elapsed_with_warmup_ns"] = row["elapsed_ns"] + row.get("warmup_ns", 0)
                            validate_sample(row)
                        except Exception as exc:
                            row.update(ok=False, failures=[str(exc)])
                            raise
                        finally:
                            print(json.dumps(row, sort_keys=True), file=out, flush=True)
                        samples.append(row)
    pairs(samples, LOADS, diagnostic=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--empty-databases", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()
    dsns = [s.strip() for s in args.empty_databases.read_text().splitlines() if s.strip()]
    require(len(dsns) == 36 and len(set(dsns)) == 36, "expected 36 different disposable databases")
    with tempfile.TemporaryDirectory() as tmp:
        binary = Path(tmp) / "service.test"
        subprocess.run(["go", "test", "-c", "-tags", "integration,replaybench", "-o",
                        str(binary), "./app/backtest/tests"], check=True)
        with args.output.open("x") as out:
            collect(out, binary, iter(dsns))


if __name__ == "__main__":
    main()
