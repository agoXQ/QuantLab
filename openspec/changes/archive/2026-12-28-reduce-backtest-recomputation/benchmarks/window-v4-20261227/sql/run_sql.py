"""Read-only SQL trials. Build the overlay against the bound candidate checkout."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile

HERE = Path(__file__).resolve().parent
PKG = "app/market/infrastructure/postgres"
VARIANTS = ("legacy", "packed", "raw", "old11", "new8")
LAYOUTS = {"stock": "v3bench", "date": "v3day"}


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def build(root, tmp):
    fixture = HERE / "source_test.go.txt"
    overlay = tmp / "overlay.json"
    overlay.write_text(json.dumps({"Replace": {str(root / PKG / "source_v3_bench_test.go"): str(fixture)}}))
    worker = tmp / "sql.test"
    subprocess.run(["go", "test", "-c", "-overlay", str(overlay), "-o", str(worker), "./" + PKG],
                   cwd=root, check=True)
    return worker


def get_line(proc, server):
    line = proc.stdout.readline()
    if not line:
        raise RuntimeError("worker exited without completing the query")
    if line.startswith(("SQL_READY", "SQL_DATA ", "SQL_PLAN ")):
        return line
    print(line.replace(server, "[DSN]"), end="", flush=True)
    return ""


def run(worker, monitor, out, layout, variant, trial, plans):
    database = LAYOUTS[layout]
    server = os.environ["READ_PG"]
    env = dict(os.environ, READ_SQL_DSN=server + "/" + database + "?sslmode=disable",
               READ_SQL_PLANS=str(int(plans)), READ_SQL_VARIANT=variant, GOMAXPROCS="6")
    cmd = [str(worker), "-test.run=^TestV3SourceQueries$", "-test.v", "-test.timeout=15m"]
    with subprocess.Popen(cmd, env=env, text=True, stdin=subprocess.PIPE,
                          stdout=subprocess.PIPE, stderr=subprocess.STDOUT, bufsize=1) as p:
        try:
            while not get_line(p, server).startswith("SQL_READY"):
                pass
            if not plans:
                first = monitor.dbio([database])
                probe = monitor.start([p.pid])
            print("go", file=p.stdin, flush=True)
            count = 0
            while True:
                line = get_line(p, server)
                if line.startswith("SQL_DATA "):
                    if not plans:
                        points = probe.stop()
                    row = json.loads(line[9:])
                    break
                if line.startswith("SQL_PLAN "):
                    record = json.loads(line[9:])
                    (out / f"{layout}-{variant}-{record['query']:04}.json").write_text(
                        json.dumps(record, indent=2) + "\n")
                    count += 1
            print("done", file=p.stdin, flush=True)
            tail, _ = p.communicate(timeout=30)
            if p.returncode:
                raise RuntimeError(tail.replace(server, "[DSN]"))
        finally:
            if p.poll() is None:
                p.terminate()
                p.wait(timeout=30)
    if row["database"] != database or row["variant"] != variant:
        raise RuntimeError("mismatched database or variant")
    if plans:
        if count != (1 if variant == "legacy" else 3):
            raise RuntimeError("incomplete EXPLAIN coverage")
        print(layout, variant, count, "plans", flush=True)
        return
    row.update(layout=layout, trial=trial)
    row.update(monitor.finish(points, first, row))
    with (out / "samples.jsonl").open("a") as f:
        print(json.dumps(row, separators=(",", ":")), file=f)
    expected = 6_820_000 if row["phase"] == "preparation" else 6_520_000
    if row["rows"] != expected:
        raise RuntimeError("missing bars")
    print(layout, trial, variant, "sql", row["queries"], "elapsed", round(row["elapsed_ns"]/1e9,3),
          "cpu", round(row["db_cpu_ns"]/1e9,3), "anon MiB", round(row["db_anon_peak"]/2**20,2),
          "temp", row["temp_written_bytes"], "issues", row["sampling_issues"], flush=True)


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--root", required=True, type=Path)
    ap.add_argument("--out", type=Path)
    ap.add_argument("--build-only", action="store_true")
    ap.add_argument("--plans-only", action="store_true")
    ap.add_argument("--no-plans", action="store_true")
    ap.add_argument("--rounds", type=int, default=3)
    ap.add_argument("--layouts", choices=LAYOUTS, nargs="+", default=list(LAYOUTS))
    ap.add_argument("--variants", choices=VARIANTS, nargs="+", default=list(VARIANTS))
    opts = ap.parse_args()
    if opts.rounds < 1 or (opts.plans_only and opts.no_plans):
        ap.error("invalid trials")
    root = opts.root.resolve()
    sys.path.insert(0, str(root / "scripts"))
    from replay_profile import Monitor
    with tempfile.TemporaryDirectory(prefix="ql-v3-read-sql-") as tmp:
        worker = build(root, Path(tmp))
        print("SQL worker", sha(worker), flush=True)
        if opts.build_only:
            return
        if not opts.out:
            ap.error("choose a fresh --out folder")
        out = opts.out
        out.mkdir(parents=True, exist_ok=False)
        sources = [root / PKG / f for f in ("coverage.go", "coverage_batch.go", "coverage_raw.go",
                   "coverage_workspace.go", "daily_window.go", "raw_daily.go")]
        sources += [Path(__file__), HERE / "source_test.go.txt", root / "scripts/replay_profile.py"]
        manifest = dict(worker=sha(worker), sources={p.name: sha(p) for p in sources}, layouts=opts.layouts,
                        variants=opts.variants, rounds=opts.rounds, plans_only=opts.plans_only, no_plans=opts.no_plans)
        (out / "manifest.json").write_text(json.dumps(manifest, indent=2) + "\n")
        if not opts.plans_only:
            with Monitor(os.environ["READ_CONTAINER"]) as monitor:
                for i in range(opts.rounds):
                    for layout in opts.layouts:
                        shift = i % len(opts.variants)
                        for v in opts.variants[shift:] + opts.variants[:shift]:
                            run(worker, monitor, out, layout, v, i+1, False)
        if not opts.no_plans:
            for layout in opts.layouts:
                for v in opts.variants:
                    run(worker, None, out, layout, v, 0, True)


if __name__ == "__main__":
    main()

