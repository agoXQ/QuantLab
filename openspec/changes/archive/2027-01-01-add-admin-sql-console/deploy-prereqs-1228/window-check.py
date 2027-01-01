#!/usr/bin/env python3
"""Evaluate one complete, recent activity-probe.sh capture. Never act on production."""
import datetime as dt
from pathlib import Path
import sys


def inspect_samples(raw):
    runs = []
    counts = {"jobs/dispatch/previews": 3, "worker/configured/active": 3,
              "connections/waits/over60": 3, "mcp": 1}
    for line in raw.splitlines():
        if line.startswith(("state/dispatched/", "tx>60s|")):
            if not runs:
                raise ValueError("missing timestamp")
            runs[-1]["details"] = True
            continue
        if "|" not in line:
            tick = dt.datetime.fromisoformat(line)
            if tick.tzinfo is None:
                raise ValueError("missing timezone")
            runs.append({"time": tick})
            continue
        tag, *values = line.split("|")
        if tag not in counts or not runs or tag in runs[-1] or len(values) != counts[tag]:
            raise ValueError("unexpected measurement")
        if not all(v.isdecimal() for v in values):
            raise ValueError("missing or invalid counts")
        runs[-1][tag] = list(map(int, values))
    if len(runs) != 5 or any(not counts.keys() <= r.keys() for r in runs):
        raise ValueError("incomplete window")
    gaps = [(b["time"] - a["time"]).total_seconds() for a, b in zip(runs, runs[1:])]
    if not all(15 <= gap <= 45 for gap in gaps) or sum(gaps) <= 60:
        raise ValueError("window must span at least one lease renewal cycle")
    problems = set()
    for sample in runs:
        jobs, dispatch, previews = sample["jobs/dispatch/previews"]
        workers, capacity, active = sample["worker/configured/active"]
        clients, waits, long_tx = sample["connections/waits/over60"]
        for tag, busy in (("jobs", jobs), ("dispatch", dispatch), ("preview", previews),
                          ("worker-health", not workers or not capacity), ("workers", active),
                          ("connections", not clients), ("lock-wait", waits), ("long-tx", long_tx),
                          ("MCP", sample["mcp"][0]), ("details", sample.get("details"))):
            if busy:
                problems.add(tag)
    return runs[-1]["time"], sorted(problems)


if __name__ == "__main__":
    try:
        stamp, blocked = inspect_samples(Path(sys.argv[1]).read_text())
        age = (dt.datetime.now(dt.timezone.utc) - stamp).total_seconds()
        if not -5 <= age <= 60:
            blocked.append("stale")
    except (ValueError, IndexError, OSError) as exc:
        print("INCOMPLETE", exc)
        sys.exit(2)
    print(stamp.isoformat(), "BLOCKED " + ", ".join(blocked) if blocked else "idle samples only")
    print("No execution authorization. Verify maintenance, locks and recovery separately.")
    sys.exit(3 if blocked else 0)
