#!/usr/bin/env python3
"""Replay D8 from saved measurements without any services or database."""
import json
import sys
from pathlib import Path
from zipfile import ZipFile

def check(condition, message):
    if not condition:
        raise ValueError(message)

def replay():
    path = Path(__file__).resolve().parent
    report = json.loads((path / "pressure-linux.json").read_bytes())
    check(report["Smoke"] is False and len(report["Rounds"]) == 3, "not a full run")
    check(report["Client"].startswith("sha256:"), "expected Linux test image")
    failed = []
    with ZipFile(path / "pressure-raw.zip") as raw:
        for mode in ("off", "read", "write"):
            slots = [row[mode]["Slot"] for row in report["Rounds"]]
            check(sorted(slots) == [1, 2, 3], "incomplete rotation")
        for n, row in enumerate(report["Rounds"], 1):
            check(sorted(row) == ["off", "read", "write"], "incomplete round")
            base = row["off"]
            check(base["StartUnixMS"] > 0 and all(group["StartUnixMS"] == base["StartUnixMS"] for group in row.values()), "clock mismatch")
            check(base["P95MS"] > 0 and base["TPS"] > 0, "invalid baseline")
            for mode, m in row.items():
                prefix = f"round-{n}-slot-{m['Slot']}-{mode}"
                log = raw.read(prefix + ".log").decode("utf-8").splitlines()
                points = [json.loads(line.split(" ", 1)[1]) for line in log
                          if line.startswith("QL_PRESSURE ")]
                memory = [int(line.split()[1]) for line in raw.read(prefix + ".memory").splitlines()]
                sample = json.loads(raw.read(prefix + ".json"))
                check(len(points) == 1 and len(memory) > 100, prefix)
                for source in (points[0], sample):
                    check(all(m[k] == v for k, v in source.items()), prefix)
                check(max(memory) == m["PeakPGCgroupBytes"], prefix)
                check(m["Mode"] == mode and m["Round"] == n, prefix)
                check(m["WarmupSec"] == 120 and m["DurationSec"] == 600, prefix)
                check("PASS" in log and m["ConsoleRequests"] == (0 if mode == "off" else 600), prefix)
                check(m["MaxDispatchMS"] >= m["P95DispatchMS"] > 0 and m["Errors"] == m["BusinessErrors"] + m["ObserverErrors"],prefix)
                check(mode == ("off", "read", "write")[(m["Slot"]+n-2)%3],prefix)
                if mode == "write":
                    check(m["StartUnixMS"] < m["MaxLockEndUnixMS"] <= m["StartUnixMS"] + 602000,prefix)
                    check(m["Commits"] + m["Busy"] == 600 and m["MaxLockMS"] > 0, prefix)
                rise = m["P95MS"] / base["P95MS"] - 1
                drop = 1 - m["TPS"] / base["TPS"]
                check(abs(rise - m["P95Increase"]) < 1e-10, prefix)
                check(abs(drop - m["TPSDrop"]) < 1e-10, prefix)
                safe = (m["Requests"] > 0 and m["TestExit"] == 0
                        and m["PeakControl"] <= 2 and m["PeakTarget"] <= 2
                        and m["MaxLockMS"] <= 500
                        and all(m[k] == 0 for k in ("Errors", "ConsoleErrors",
                                                    "ResidualTransactions", "ReceiptDiff"))
                        and (mode == "off" or m["ConsoleRequests"] > 0)
                        and (mode != "write" or m["Commits"] > 0))
                ok = safe and rise <= 0.050000000001 and drop <= 0.050000000001
                check(m["WithinBudget"] == ok, prefix)
                print(f"{prefix}: p95 {rise:+.2%}, TPS drop {drop:+.4%}, {'PASS' if ok else 'FAIL'}")
                if not ok:
                    failed.append(prefix)
    if failed:
        print("Outside D8 budget:", ", ".join(failed))
        return 1
    return 0

if __name__ == "__main__":
    sys.exit(replay())
