"""Characterize startup spills, then run the original opening ablation.

The original runner, production sources and trial1 are read-only inputs.
The generated overlay changes only the order of two fixture DDL statements.
"""
import argparse
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import time
import urllib.parse

import run_opening as original

HERE = Path(__file__).resolve().parent


def index_first():
    text = (HERE / "probe_test.go.txt").read_text()
    ddl = (
        "CREATE INDEX ON market_ingest.daily_revision(source,dataset,trade_date,visible_at DESC,id DESC);\n"
        "CREATE INDEX ON market_ingest.daily_revision_row(revision_id,object_code);\n"
    )
    anchor = "INSERT INTO market_ingest.daily_revision\n"
    if text.count(ddl) != 1 or text.count(anchor) != 1 or text.index(ddl) <= text.index(anchor):
        raise ValueError("unrecognized original opening fixture")
    return text.replace(ddl, "").replace(anchor, ddl + anchor)


def build(root, tmp, fixture):
    overlay = tmp / "overlay.json"
    overlay.write_text(json.dumps({"Replace": {
        str(root / original.MARKET / "v3_opening_bridge.go"): str(HERE / "bridge.go.txt"),
        str(root / original.FROZEN / "v3_opening_probe_test.go"): str(fixture),
    }}))
    worker = tmp / "opening-index-first.test"
    subprocess.run(["go", "test", "-c", "-overlay", str(overlay), "-o", str(worker),
                    "./" + original.FROZEN], cwd=root, check=True)
    return worker


def settled(monitor):
    time.sleep(1.1)
    first = monitor.dbio(["probe"])["probe"]
    for _ in range(4):
        time.sleep(.15)
        second = monitor.dbio(["probe"])["probe"]
        if first == second:
            return second
        first = second
    raise RuntimeError("unstable probe database statistics")


def seed_only(worker, monitor, server):
    # The worker accepts "done" immediately after OPENING_SEEDED. It builds
    # the whole input, then rolls back and exits without running either arm.
    env = dict(os.environ, READ_OPENING_DSN=server + "/probe?sslmode=disable", GOMAXPROCS="6")
    before = settled(monitor)
    proc = subprocess.run([str(worker), "-test.v", "-test.run=^TestV3OpeningProbe$", "-test.timeout=5m"],
                          env=env, text=True, input="done\n", stdout=subprocess.PIPE,
                          stderr=subprocess.STDOUT, timeout=330)
    lines = [s for s in proc.stdout.splitlines() if s.startswith("OPENING_")]
    if proc.returncode or lines != ["OPENING_SEEDED"]:
        raise RuntimeError(proc.stdout.replace(server, "[DSN]"))
    after = settled(monitor)
    if after[2] != before[2] or after[0] < before[0] or after[1] < before[1]:
        raise RuntimeError("reset database counters during setup")
    return dict(before=before, after=after, temp_files=after[0]-before[0],
                temp_written_bytes=after[1]-before[1])


def save(path, payload):
    path.write_text(json.dumps(payload, indent=2, sort_keys=True) + "\n")


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--root", type=Path, required=True)
    ap.add_argument("--out", type=Path)
    ap.add_argument("--pairs", type=int, default=6)
    ap.add_argument("--build-only", action="store_true")
    opts = ap.parse_args()
    if opts.pairs < 1 or (not opts.build_only and not opts.out):
        ap.error("choose a positive pair count and a fresh --out directory")
    root = opts.root.resolve()
    sys.path.insert(0, str(root / "scripts"))
    from replay_profile import Monitor
    with tempfile.TemporaryDirectory(prefix="ql-opening-index-first-") as temp:
        tmp = Path(temp)
        fixture = tmp / "probe_index_first_test.go.txt"
        fixture.write_text(index_first())
        original_tmp = tmp / "control"
        original_tmp.mkdir()
        control = original.build(root, original_tmp)
        worker = build(root, tmp, fixture)
        hashes = dict(original=original.sha(control), index_first=original.sha(worker))
        if hashes["original"] == hashes["index_first"]:
            raise RuntimeError("same worker for both setup variants")
        print("workers", hashes, flush=True)
        if opts.build_only:
            return
        server = os.environ["READ_PG"].rstrip("/")
        parsed = urllib.parse.urlsplit(server)
        if (parsed.scheme not in ("postgres", "postgresql") or
                parsed.hostname not in ("127.0.0.1", "localhost", "::1") or
                parsed.path or parsed.query or parsed.fragment):
            raise ValueError("READ_PG must name the local isolated server without a database path")
        out = opts.out
        out.mkdir(parents=True, exist_ok=False)
        (out / fixture.name).write_bytes(fixture.read_bytes())
        src = [root / original.MARKET / "opening.go", root / original.FROZEN / "spool.go",
               root / "scripts/replay_profile.py", root / "pkg/replaymetrics/metrics.go",
               Path(__file__), HERE / "run_opening.py", HERE / "bridge.go.txt",
               HERE / "probe_test.go.txt", fixture]
        save(out / "manifest.json", dict(workers=hashes, sources={p.name: original.sha(p) for p in src},
                                         pairs=opts.pairs, database="probe", stocks=128,
                                         warmup=60, days=1304, setup="both fixture indexes created before inserts"))
        with Monitor(os.environ["READ_CONTAINER"]) as monitor:
            checks = {}
            for label, executable in (("original", control), ("index_first", worker)):
                checks[label] = seed_only(executable, monitor, server)
                save(out / "setup.json", checks)
                print("seed only", label, checks[label], flush=True)
            before = checks["index_first"]
            if before["temp_files"] or before["temp_written_bytes"]:
                raise RuntimeError("fixture alone still spills, no paired trial started")
            report = original.run(worker, monitor, out, opts.pairs)
            # Never subtract estimated setup costs. Require counter continuity
            # from the previous seed-only rollback through the final exit.
            if before["after"] != report["dbio_before"]:
                report["issues"].append("temp counters changed during measured worker setup")
            if report["dbio_after"] != settled(monitor):
                report["issues"].append("late counters after rollback")
            report["setup"] = checks
            save(out / "report.json", report)
            print(json.dumps(report, indent=2))
            if report["issues"]:
                raise SystemExit(1)


if __name__ == "__main__":
    main()

