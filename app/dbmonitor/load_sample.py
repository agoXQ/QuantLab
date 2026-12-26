"""Run the collector read path against this benchmark's disposable PG only."""

import os
import json
from collections import defaultdict
from bisect import bisect_right
from statistics import quantiles
from contextlib import contextmanager
import re
import subprocess
import sys
import time

import monitor
import service


def p95(xs):
    return quantiles(xs, n=100)[94] if len(xs) > 1 else xs[0]


def summarize(lines, windows):
    # Preserve the original pgbench scheduled latency, including lag, for gating.
    # Use completion wall time and latency to locate overlapping samples.
    windows = sorted(windows)
    starts = [w[0] for w in windows]
    groups = defaultdict(list)
    seconds = defaultdict(list)
    total = []
    for line in lines:
        fields = line.split()
        latency = int(fields[2])
        finish = int(fields[4]) * 1000000 + int(fields[5])
        lag = int(fields[6])
        total.append(latency)
        idx = bisect_right(starts, finish) - 1
        kind = "other"
        if idx >= 0 and windows[idx][1] >= finish - latency:
            kind = windows[idx][2]
        groups[kind].append((latency, lag))
        seconds[int(fields[4])].append((latency, lag))

    def metrics(items):
        return dict(
            count=len(items),
            p95_us=p95([x for x, _ in items]),
            lag_p95_us=p95([y for _, y in items]),
            execution_p95_us=p95([x - y for x, y in items]),
        )

    return dict(
        p95_us=p95(total),
        count=len(total),
        groups={k: metrics(v) for k, v in groups.items()},
        per_second={k: metrics(v) for k, v in seconds.items()},
        windows=windows,
    )


@contextmanager
def timed(kind):
    begin = time.time_ns() // 1000
    yield
    print("interval", begin, time.time_ns() // 1000, kind, flush=True)


def run(container, mode, job):
    if not re.fullmatch("ql-db-bench-[0-9]+", container):
        raise ValueError("expected local fixture")
    service.PSQL = ["docker", "exec", "-i", container, "psql", "-U", "ql_monitor"]
    start = time.monotonic()
    tick = 0
    seq = 0
    while True:
        try:
            os.kill(job, 0)
        except ProcessLookupError:
            break
        if mode != "off" and tick % 12 == 0:
            with timed("size" if tick % 60 == 0 else "table"):
                rows = service.psql("postgres", monitor.snapshot(tick % 60 == 0))
            assert len(rows) == 1000
        if mode == "all":
            with timed("events"):
                watermark = service.psql(
                    "postgres", f"SELECT * FROM public.ql_events({seq})"
                )[-1]
            assert watermark[-1] == 0, "events lost"
            print("water", watermark, flush=True)
            seq = watermark[1]
        if tick % 12 == 0:
            subprocess.run(
                [
                    "docker",
                    "stats",
                    container,
                    "--no-stream",
                    "--format",
                    "{{.CPUPerc}} {{.MemUsage}}",
                ],
                check=True,
            )
            subprocess.run(
                [
                    "docker",
                    "exec",
                    container,
                    "psql",
                    "-U",
                    "postgres",
                    "-XAtq",
                    "-c",
                    "select wal_bytes,(select count(*) from pg_locks where not granted) from pg_stat_wal",
                ],
                check=True,
            )
        tick += 1
        time.sleep(max(0, start + tick * 5 - time.monotonic()))


if __name__ == "__main__":
    if sys.argv[1] == "summary":
        with open(sys.argv[2]) as fp:
            windows = [
                (int(a), int(b), k)
                for _, a, b, k in (
                    line.split() for line in fp if line.startswith("interval ")
                )
            ]
        result = summarize(sys.stdin, windows)
        with open(sys.argv[2] + ".json", "w") as fp:
            json.dump(result, fp)
        print("p95_us", result["p95_us"])
        print("groups", json.dumps(result["groups"]))
    else:
        run(sys.argv[1], sys.argv[2], int(sys.argv[3]))
