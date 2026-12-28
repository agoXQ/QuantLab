"""Opening-proof ablation against an empty probe database on a dedicated PG16 instance.

READ_CONTAINER and READ_PG must identify the same local instance. Run an
even number of AB/BA pairs. The worker rolls back its fixture on exit.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import statistics
import subprocess
import sys
import tempfile
import time
import urllib.parse

HERE = Path(__file__).resolve().parent
FROZEN = "app/backtest/infrastructure/frozen"
MARKET = "app/market/infrastructure/postgres"


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def build(root, tmp):
    overlay = tmp / "overlay.json"
    overlay.write_text(json.dumps({"Replace": {
        str(root / MARKET / "v3_opening_bridge.go"): str(HERE / "bridge.go.txt"),
        str(root / FROZEN / "v3_opening_probe_test.go"): str(HERE / "probe_test.go.txt"),
    }}))
    worker = tmp / "opening.test"
    subprocess.run(["go", "test", "-c", "-overlay", str(overlay), "-o", str(worker), "./"+FROZEN],
                   cwd=root, check=True)
    return worker


def wait_for(p, marker, server):
    while True:
        line = p.stdout.readline()
        if not line:
            raise RuntimeError("worker exited before " + marker)
        if line.startswith(marker):
            return line[len(marker):].strip()
        if line.startswith("OPENING_"):
            raise RuntimeError("out of sequence " + line[:40])
        print(line.replace(server, "[DSN]"), end="", flush=True)


def send(p, line):
    print(line, file=p.stdin, flush=True)


def sample(p, monitor, server, variant, pair, order):
    send(p, variant)
    if wait_for(p, "OPENING_READY ", server) != variant:
        raise RuntimeError("wrong trial")
    before = monitor.dbio(["probe"])
    probe = monitor.start([p.pid])
    try:
        send(p, "go")
        wait_for(p, "OPENING_DONE", server)
    finally:
        points = probe.stop()
    row = json.loads(wait_for(p, "OPENING_DATA ", server))
    if row["variant"] != variant:
        raise RuntimeError("wrong variant")
    row.update(pair=pair, order=order)
    row.update(monitor.finish(points, before, row))
    return row


def summarize(rows, initial, final):
    # The worker keeps one repeatable-read transaction open across trials.
    # Detect delayed temp counters at rollback rather than treating a
    # per-trial zero as proof of zero writes.
    issues = []
    if initial[2] != final[2] or any(final[i] - initial[i] != sum(r[k] for r in rows)
                                    for i, k in enumerate(("temp_files", "temp_written_bytes"))):
        issues.append("temp counters outside measured intervals or delayed until rollback")
    if any(not r["sampling_complete"] for r in rows):
        issues.append("incomplete sampler")
    if len({(r["input_digest"], r["evidence_digest"]) for r in rows}) != 1:
        issues.append("changed input or evidence")
    result = dict(issues=issues, dbio_before=initial, dbio_after=final,
                  samples=len(rows), evidence_digest=rows[0]["evidence_digest"])
    for variant in ("base", "clip"):
        arm = [r for r in rows if r["variant"] == variant]
        a = dict(queries=arm[0]["counters"]["opening_queries"],
                 opening_rows=arm[0]["counters"]["opening_rows"],
                 opening_days=arm[0]["counters"]["opening_days"],
                 opening_array_bytes=arm[0]["counters"]["opening_array_bytes"])
        if any(r["counters"] != arm[0]["counters"] for r in arm):
            issues.append("unexpected variation in " + variant + " counters")
        for k in ("app_sampled_rss_bytes", "app_anonymous_peak", "db_peak_bytes",
                  "db_anon_peak", "db_anon_shmem_peak", "temp_peak_bytes"):
            a[k] = max(r[k] for r in arm)
        for k in ("elapsed_ns", "allocated_bytes", "gc_cycles"):
            a[k] = statistics.median(r[k] for r in arm)
        for k in ("db_cpu_ns", "temp_files", "temp_written_bytes"):
            a[k] = sum(r[k] for r in arm)
        result[variant] = a
    a, b = result["base"], result["clip"]
    result["clip_over_base"] = {k: b[k]/a[k] if a[k] else None for k in a}
    if b["opening_days"] >= a["opening_days"] or b["opening_array_bytes"] >= a["opening_array_bytes"]:
        issues.append("opening clipping not exercised")
    for k in ("db_cpu_ns", "temp_peak_bytes", "temp_files", "temp_written_bytes"):
        if b[k] > a[k]:
            issues.append("regression in " + k)
    for k in ("elapsed_ns", "app_sampled_rss_bytes", "db_anon_shmem_peak"):
        if 100 * b[k] > 105 * a[k]:
            issues.append("over 105 percent for " + k)
    return result


def run(worker, monitor, out, pairs):
    server = os.environ["READ_PG"].rstrip("/")
    parsed = urllib.parse.urlsplit(server)
    if parsed.scheme not in ("postgres", "postgresql") or parsed.hostname not in ("127.0.0.1", "localhost", "::1") or parsed.path or parsed.query or parsed.fragment:
        raise ValueError("READ_PG must name the local isolated server without a database path")
    env = dict(os.environ, READ_OPENING_DSN=server + "/probe?sslmode=disable", GOMAXPROCS="6")
    cmd = [str(worker), "-test.v", "-test.run=^TestV3OpeningProbe$", "-test.timeout=15m"]
    rows = []
    with subprocess.Popen(cmd, env=env, text=True, stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                          stderr=subprocess.STDOUT, bufsize=1) as p:
        try:
            wait_for(p, "OPENING_SEEDED", server)
            time.sleep(1.1)
            initial = monitor.dbio(["probe"])["probe"]
            for pair in range(1, pairs+1):
                variants = ("base", "clip") if pair % 2 else ("clip", "base")
                for order, variant in enumerate(variants, 1):
                    row = sample(p, monitor, server, variant, pair, order)
                    with (out / "samples.jsonl").open("a") as f:
                        print(json.dumps(row, separators=(",", ":")), file=f)
                    rows.append(row)
                    print(pair, variant, "seconds", round(row["elapsed_ns"]/1e9, 3),
                          "PG CPU", round(row["db_cpu_ns"]/1e9, 3), "anon MiB", round(row["db_anon_peak"]/2**20, 2),
                          "temp", row["temp_written_bytes"], "issues", row["sampling_issues"], flush=True)
            send(p, "done")
            tail, _ = p.communicate(timeout=30)
            if p.returncode:
                raise RuntimeError(tail.replace(server, "[DSN]"))
        finally:
            if p.poll() is None:
                p.terminate()
                p.wait(timeout=30)
    time.sleep(1.1)
    final = monitor.dbio(["probe"])["probe"]
    return summarize(rows, initial, final)


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--root", required=True, type=Path)
    ap.add_argument("--build-only", action="store_true")
    ap.add_argument("--out", type=Path)
    ap.add_argument("--pairs", type=int, default=6)
    opts = ap.parse_args()
    if opts.pairs < 1 or (not opts.build_only and not opts.out):
        ap.error("choose a positive pair count and a fresh --out directory")
    root = opts.root.resolve()
    sys.path.insert(0, str(root / "scripts"))
    from replay_profile import Monitor
    with tempfile.TemporaryDirectory(prefix="ql-v3-opening-") as tmp:
        worker = build(root, Path(tmp))
        print("opening worker", sha(worker), flush=True)
        if opts.build_only:
            return
        out = opts.out
        out.mkdir(parents=True, exist_ok=False)
        src = [root / MARKET / "opening.go", root / FROZEN / "spool.go", root / "scripts/replay_profile.py",
               root / "pkg/replaymetrics/metrics.go", Path(__file__), HERE / "bridge.go.txt", HERE / "probe_test.go.txt"]
        manifest = dict(worker=sha(worker), sources={p.name: sha(p) for p in src},
                        pairs=opts.pairs, database="probe", stocks=128, warmup=60, days=1304,
                        setup="one uncommitted fixture, one immutable spool restored outside timing")
        (out / "manifest.json").write_text(json.dumps(manifest, indent=2) + "\n")
        with Monitor(os.environ["READ_CONTAINER"]) as monitor:
            report = run(worker, monitor, out, opts.pairs)
        serialized = json.dumps(report, indent=2) + "\n"
        (out / "report.json").write_text(serialized)
        print(serialized)
        if report["issues"]:
            raise SystemExit(1)


if __name__ == "__main__":
    main()

