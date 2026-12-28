"""Native in-memory V2 pressure test on macOS. No database connections."""
import argparse
import hashlib
import json
import math
import os
from pathlib import Path
import select
import signal
import statistics
import subprocess
import time

HERE = Path(__file__).resolve().parent
WORKER = Path("/private/tmp/QuantLab-reduce-backtest-recomputation-e090262-build-4/dist/v2.test")
BINARY = "2fcd321382ff909b7292e8ec5d3bf35cf81aaa9e46f1e8088103ee8156215e05"
INPUT = "c2a85e36fc9ba2f2370d9a818df2fba63c115412fae99d64c5458ba248223379"
OUTPUT = "86ec90fae4d1e26b7bb1384e8eaa09200b47160522d8a08906ff8d17962cc375"
LEVELS = (1, 2, 4, 6)
RSS_CAP = 3 * (1 << 30)
POLL_NS = 40_000_000
TIMEOUT_NS = 120_000_000_000
clock = time.monotonic_ns


def require(ok, message):
    if not ok:
        raise ValueError(message)


def distribution(values):
    v = sorted(values)
    return dict(count=len(v), p50_ms=statistics.median(v)/1e6,
                p95_ms=v[math.ceil(.95*len(v))-1]/1e6, max_ms=v[-1]/1e6)


def group_rss(pids):
    # One ps invocation per sample. The sum of separate lifetime maxima
    # would not be a concurrent measurement.
    out = subprocess.check_output(
        ["/bin/ps", "-p", ",".join(map(str, pids)), "-o", "pid=,rss="],
        text=True, timeout=1)
    rows = {int(p): int(k)*1024 for p, k in (s.split() for s in out.splitlines())}
    require(set(rows) == set(pids), "missing worker RSS")
    return rows


def verify(row, pid, ids, parameters):
    checks = dict(workload="v2", workload_size=3000, start="2024-01-01",
                  end="2024-04-29", input_digest=INPUT, output_digest=OUTPUT,
                  process=str(pid), trades=87, submitted=1, reports=1, ok=True,
                  failures=[], duplicate_charges=0)
    for k, expected in checks.items():
        require(row.get(k) == expected, f"unexpected {k}: {row.get(k)!r}")
    require(0 < row["stages"]["evaluate"] <= row["elapsed_ns"], "invalid timer")
    require(row["rss_bytes"] > 0 and row["allocated_bytes"] > 0, "missing memory data")
    c = row["counters"]
    require(c["fast_evals"] > 0 and c["converted_bars"] == 0 and c["ma_points"] == 714000,
            "unexpected execution path")
    env = hashlib.sha256(row["resources"].encode()).hexdigest()
    require(env == row["resource_digest"] == parameters.setdefault("resource_digest", env),
            "resource mismatch")
    keys = row["operation_ids"]
    require(len(keys) == 1 and keys[0] and keys[0] not in ids, "missing/repeated execution ID")
    ids.add(keys[0])


def send(stream, data):
    print(json.dumps(data, sort_keys=True), file=stream, flush=True)


def measure(workers, i, ids, params, events, memory):
    # All live workers wait on stdin. Dispatch the next wave only after
    # every reply in the previous wave has passed validation.
    pids = [p.pid for p in workers]
    batch = dict(concurrency=len(workers), round=i, warmup=(i == 0), pids=pids,
                 ok=False, peak_rss_bytes=0, readings=0, replies=[], mode="native")
    launched = {}
    waiting = {p.stdout.fileno(): p.pid for p in workers}
    buf = {pid: bytearray() for pid in pids}
    begin = clock()
    try:
        for p in workers:
            launched[p.pid] = clock()
            require(os.write(p.stdin.fileno(), b"native\n") == 7, "short write")
        batch["dispatch_skew_ns"] = max(launched.values()) - min(launched.values())
        next_sample = begin
        while waiting:
            now = clock()
            if now - begin >= TIMEOUT_NS:
                raise TimeoutError("worker response deadline exceeded")
            if now >= next_sample:
                values = group_rss(pids)
                total = sum(values.values())
                batch["peak_rss_bytes"] = max(total, batch["peak_rss_bytes"])
                batch["readings"] += 1
                send(memory, dict(concurrency=len(workers), round=i, sample_ns=now,
                                  total_bytes=total, worker_bytes=values))
                require(total <= RSS_CAP, f"RSS limit 3 GiB exceeded: {total}")
                next_sample = now + POLL_NS
            ready = select.select(list(waiting), [], [], max(0, next_sample-clock())/1e9)[0]
            for fd in ready:
                pid = waiting[fd]
                chunk = os.read(fd, 65536)
                require(chunk, f"unexpected worker EOF: {pid}")
                buf[pid].extend(chunk)
                require(len(buf[pid]) < 65536, "oversized worker response")
                if b"\n" not in buf[pid]:
                    continue
                received = clock()
                record = dict(pid=pid, wall_ns=received-launched[pid])
                batch["replies"].append(record)
                record["sample"] = json.loads(buf[pid])
                verify(record["sample"], pid, ids, params)
                del waiting[fd]
        batch["wall_ns"] = received - begin
        batch["ok"] = True
        return batch
    except BaseException as exc:
        batch.update(error=repr(exc), pending=list(waiting.values()), wall_ns=clock()-begin,
                     partial={p: bytes(buf[p])[:4096].decode(errors="replace")
                              for p in waiting.values() if buf[p]})
        raise
    finally:
        batch["sent_ns"] = launched
        send(events, batch)


def summarize(waves):
    warm, measured = waves[0], waves[1:]
    replies = [r for w in measured for r in w["replies"]]
    require(len(replies) == len(measured)*warm["concurrency"], "incomplete stage")
    wall = sum(w["wall_ns"] for w in measured)
    span = measured[-1]["wall_ns"] + min(measured[-1]["sent_ns"].values()) - min(measured[0]["sent_ns"].values())
    return dict(concurrency=warm["concurrency"], ok=True, rounds=len(measured),
                warmup_tasks=len(warm["replies"]), warmup_wall_ns=warm["wall_ns"],
                measured_tasks=len(replies), wall_ns=wall, measured_span_ns=span,
                throughput_tasks_s=len(replies)*1e9/span,
                throughput_with_warmup_tasks_s=(len(replies)+len(warm["replies"]))*1e9/(span+warm["wall_ns"]),
                run=distribution([r["sample"]["elapsed_ns"] for r in replies]),
                command=distribution([r["wall_ns"] for r in replies]),
                max_dispatch_skew_ns=max(w["dispatch_skew_ns"] for w in waves),
                peak_rss_bytes=max(w["peak_rss_bytes"] for w in waves),
                measured_peak_rss_bytes=max(w["peak_rss_bytes"] for w in measured),
                readings=sum(w["readings"] for w in waves))


def run_level(n, rounds, ids, params, events, memory):
    workers = []
    try:
        for _ in range(n):
            workers.append(subprocess.Popen(
                [str(WORKER), "-test.run=^TestReplayMAWorker$", "-test.timeout=30m"],
                cwd=HERE, stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                stderr=subprocess.STDOUT, bufsize=0))
        waves = [measure(workers, i, ids, params, events, memory) for i in range(rounds+1)]
        for p in workers:
            p.stdin.close()
        for p in workers:
            rc = p.wait(timeout=10)
            tail = p.stdout.read().decode(errors="replace").strip()
            require(rc == 0 and tail == "PASS", f"bad exit {p.pid}: {rc} {tail[:512]}")
        return summarize(waves)
    finally:
        for p in workers:
            if p.poll() is None:
                p.kill()
        for p in workers:
            p.wait()
            p.stdout.close()
            p.stdin.close()


def interrupt(*_):
    raise KeyboardInterrupt("termination requested")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--out", default="v2-cpu", help="new directory name next to this script")
    parser.add_argument("--rounds", type=int, default=5)
    args = parser.parse_args()
    require(args.rounds >= 5, "need at least five rounds")
    require(args.out and Path(args.out).name == args.out and args.out not in (".", ".."), "bad output name")
    require(hashlib.sha256(WORKER.read_bytes()).hexdigest() == BINARY, "unknown test build")
    path = HERE / args.out
    path.mkdir(mode=0o700)
    signal.signal(signal.SIGTERM, interrupt)
    ids = set()
    result = dict(ok=False, binary_sha256=BINARY, input_digest=INPUT, output_digest=OUTPUT,
                  expected_trades=87, mode="native", target_levels=LEVELS, rounds=args.rounds,
                  rss_cap_bytes=RSS_CAP, poll_ns=POLL_NS, levels=[], start_unix_ns=time.time_ns(),
                  run_metric="Go Run only", command_metric="dispatch to JSON response including fixture and hashing",
                  throughput_metric="completed tasks per second across measured commands, warmup separate",
                  percentile_metric="median and nearest-rank p95")
    with (path/"batches.jsonl").open("x") as log, (path/"rss.jsonl").open("x") as rss:
        try:
            for n in LEVELS:
                level = run_level(n, args.rounds, ids, result, log, rss)
                result["levels"].append(level)
                print(json.dumps(level, sort_keys=True), flush=True)
            require(len(ids) == sum(LEVELS)*(args.rounds+1), "operation count mismatch")
            result["ok"] = True
        except BaseException as exc:
            result.update(stopped_at=n, failure=repr(exc))
            send(log, dict(concurrency=n, ok=False, event="halt", error=repr(exc)))
            raise
        finally:
            result.update(unique_validated_operations=len(ids), end_unix_ns=time.time_ns())
            with (path/"summary.json").open("x") as f:
                print(json.dumps(result, sort_keys=True, indent=2), file=f)


if __name__ == "__main__":
    main()

