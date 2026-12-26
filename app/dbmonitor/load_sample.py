"""Run the collector read path against this benchmark's disposable PG only."""

import os
import re
import subprocess
import sys
import time

import monitor
import service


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
            rows = service.psql("postgres", monitor.snapshot(tick % 60 == 0))
            assert len(rows) == 1000
        if mode == "all":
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
    run(sys.argv[1], sys.argv[2], int(sys.argv[3]))
