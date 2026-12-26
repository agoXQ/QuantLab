"""D22 historical replay protocol shared with replay_bench --manifest.

This command compares three service workloads against 0e16491. It never
grants acceptance. For the eight formal groups use replay_bench instead.
See replay_history.md for the separate evidence and input requirements.
"""
import argparse
import json
import re
from pathlib import PurePosixPath

import replay_bench as bench
import replay_read_bench as read
from replay_bench import require
from replay_profile import measure


PROTOCOL = "read-history-v3"


def _exports(plan):
    """Verify declarations only. The reviewer checks these against the export registry."""
    test, build = (plan["exports"][k] for k in ("test", "build"))
    for rec in (test, build):
        require(rec["commit"] == plan["candidate"] and type(rec["run"]) is int and rec["run"] > 0
                and type(rec["generation"]) is int and rec["generation"] > 0, "wrong export")
    require(test["run"] != build["run"] and read.sha256(test["digest"])
            and re.fullmatch("[a-f0-9]{40}", test["tree"])
            and all(test[k] == build[k] for k in ("tree", "digest", "generation")), "mixed exports")
    a, b = PurePosixPath(test["path"]), PurePosixPath(build["path"])
    require(all(p.is_absolute() and ".." not in p.parts and p.name for p in (a, b))
            and a != b and a not in b.parents and b not in a.parents, "reused export path")
    return test


def _read_evidence(row, spec):
    """Match the sparse series against independently sealed metadata, not D22 densities."""
    c = row["counters"]
    if row["workload"] == "ordinary":
        read.validate_read(row)
        expected = spec["daily"]
        windows = expected["windows"]
        queries = windows * ((row["workload_size"] + 127) // 128)
        empty = expected["empty_queries"]
        require(type(windows) is int and windows > 0 and type(empty) is int and 0 <= empty < queries
                and c["batch_calls"] == queries and c.get("empty_queries", 0) == empty
                and c["direct_queries"] == queries - empty and c["ordinary_rows"] == expected["rows"],
                "wrong ordinary counts or unmeasured window")
        return

    pool = spec["pool"]
    read.validate_read(row, spec.get("path", "packed"), required_pool=pool)
    batches = row["reads"][0]["batches"]
    require(c["metadata_queries"] == c["source_proof_queries"] == 1
            and [[b[k] for k in ("from", "to", "codes", "rows")] for b in batches] == pool["batches"],
            "missing or substituted historical batch")


def validate_history(records, plan, *, formal):
    require(plan["protocol"] == PROTOCOL and plan["candidate"] != read.BASE, "wrong history protocol")
    require(plan["workloads"].keys() == set(bench.WORKLOADS if formal else read.SERVICE),
            "wrong historical group list")
    test = _exports(plan)
    observed = {}
    for row in records:
        w = row["workload"]
        spec = plan["workloads"][w]
        for s in (row, row.get("warmup")):
            if s is None:
                continue
            require(s["protocol"] == PROTOCOL, "history protocol omitted")
            candidate = s["version"] == "candidate"
            if candidate:
                require(s["test_run"] == test["run"] and s["candidate_digest"] == test["digest"],
                        "sample from another export")
            for key in ("input_digest", "ordered_trace_digest", "ordered_signal_digest",
                        "binary_sha256", "artifact_manifest_digest"):
                require(read.sha256(s[key]), "missing or invalid " + key)
            if w == "v2":
                continue
            require((s["start"], s["end"]) == ("2021-01-01", "2025-12-31")
                    and type(s["workload_size"]) is int and s["workload_size"] == spec["workload_size"] >= 5000,
                    "incomplete historical inputs")
            require(read.sha256(s["actual_input_digest"]) and
                    s["actual_input_digest"] == spec["actual_input_digest"], "changed observed input")
            if candidate:
                _read_evidence(s, spec)
            if not formal:
                bench.verify_evidence(s, w, s["version"], observed)
                require(s["layout"] == "historical" and s["concurrency"] == 1
                        and all(len(p["rss"]) == 1 for p in s["read_profile"]["points"]),
                        "missing simultaneous worker observations")
                for k, value in measure(s["read_profile"], s).items():
                    require(s[k] == value, "inconsistent observation " + k)
                require(s["db_cpu_ns"] > 0, "missing PG CPU")
                for k in ("ordered_trace_digest", "ordered_signal_digest", "resources"):
                    require(observed.setdefault((w, k), s[k]) == s[k], "changed " + k)


def report(records, plan):
    """Use D22's resource rules. Never turn history diagnostics into formal results."""
    result = dict(profile="history-increment", passed=False, within_limits=False,
                  status="blocked", groups={}, failures=[], uncertain=[])
    try:
        rows = list(records)
        grouped = bench.pairs(rows, read.SERVICE, diagnostic=True)
        bench.check_manifest(rows, plan, historical_increment=True)
        for (work, state), group in grouped.items():
            key = work + "/" + state
            stats = {v: read.summarize([r for r in group if r["version"] == v])
                     for v in bench.VERSIONS}
            verdict = result["groups"][key] = read._compare(stats, work)
            result["failures"].extend(key + ": " + k for k in verdict["violations"])
            if verdict["uncertain"]:
                result["uncertain"].append(key)
    except (KeyError, TypeError, ValueError, AttributeError, IndexError, ZeroDivisionError) as exc:
        result["failures"].append(f"invalid measurements: {exc}")
        return result
    if result["failures"]:
        result["status"] = "failed"
    elif result["uncertain"]:
        result["status"] = "inconclusive"
    else:
        result.update(status="diagnostic", within_limits=True)
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("plan")
    parser.add_argument("samples", nargs="+")
    args = parser.parse_args()
    with open(args.plan, encoding="utf-8") as f:
        plan = json.load(f)
    rows = []
    for path in args.samples:
        with open(path, encoding="utf-8") as f:
            rows.extend(json.loads(line) for line in f)
    result = report(rows, plan)
    print(json.dumps(result, indent=2, sort_keys=True))
    if not result["within_limits"]:
        raise SystemExit(1)


if __name__ == "__main__":
    main()
