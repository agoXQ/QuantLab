"""Compare sealed historical replay logs for a reviewed candidate.

Use --formal-v4 for D9/D15's eight groups or --increment-v4 for the six
D22 diagnostics. Without either option, only v3 diagnostics are supported.
See replay_history.md for the separate evidence and input requirements.
"""
import argparse
import hashlib
import json
import re
from pathlib import PurePosixPath

import replay_bench as bench
import replay_read_bench as read
from replay_bench import require
from replay_profile import measure


PROTOCOL = "read-history-v3"
V4 = "read-history-v4"
V3 = "0fc5aa01d210d270466836cd9bd6fdb26d9ed660"


class _ReviewedPlan(dict):
    """Keep the independent commit outside JSON, including across bench callbacks."""

    def __init__(self, plan, candidate):
        super().__init__(plan)
        self.reviewed_candidate = candidate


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
    v4 = plan["protocol"] == V4
    require((v4 or plan["protocol"] == PROTOCOL) and plan["candidate"] != read.BASE, "wrong history protocol")
    if v4:
        require(getattr(plan, "reviewed_candidate", None) == plan["candidate"],
                "use replay_history.py with the reviewed candidate for v4")
        require(read.sha256(plan["history_manifest_digest"]), "missing approved input manifest")
        seal = _plan_digest(plan)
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
            require(s["protocol"] == plan["protocol"], "history protocol omitted")
            if v4:
                require(s["plan_digest"] == seal and s["mode"] == "plain", "wrong plan or probe")
                require(s["state"] == row["state"] and (s is row or s["pair"] == 0),
                        "mismatched warmup")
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
            if v4:
                require(s["history_manifest_digest"] == plan["history_manifest_digest"],
                        "unverified historical input")
            if not formal or v4:
                require(s["layout"] == "historical" and s["concurrency"] == 1
                        and all(len(p["rss"]) == 1 for p in s["read_profile"]["points"]),
                        "missing simultaneous worker observations")
                for k, value in measure(s["read_profile"], s).items():
                    require(s[k] == value, "inconsistent observation " + k)
                require(s["db_cpu_ns"] > 0, "missing PG CPU")
            if not formal:
                bench.verify_evidence(s, w, s["version"], observed)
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


def _plan_digest(plan):
    payload = json.dumps(plan, sort_keys=True, separators=(",", ":"), ensure_ascii=False,
                         allow_nan=False).encode("utf-8")
    return hashlib.sha256(payload).hexdigest()


def report_v4(records, plan, *, formal, candidate):
    """The expected commit is supplied independently from the reviewed candidate."""
    if (not isinstance(plan, dict) or plan.get("protocol") != V4 or
            plan.get("candidate") != candidate or candidate in (read.BASE, V3)):
        return dict(profile="acceptance" if formal else "history-increment", passed=False,
                    within_limits=False, status="blocked", groups={},
                    failures=["expected read-history-v4 for the reviewed candidate"])
    reviewed = _ReviewedPlan(plan, candidate)
    result = bench.report(records, manifest=reviewed) if formal else report(records, reviewed)
    if result["groups"]:
        result.update(protocol=V4, candidate=candidate, base=plan["base"],
                      plan_digest=_plan_digest(plan),
                      history_manifest_digest=plan["history_manifest_digest"],
                      test_run=plan["exports"]["test"]["run"],
                      build_run=plan["exports"]["build"]["run"],
                      candidate_digest=plan["exports"]["test"]["digest"])
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--formal-v4", metavar="COMMIT", help="eight formal groups against 62e4835")
    mode.add_argument("--increment-v4", metavar="COMMIT", help="six historical groups against 0e16491")
    parser.add_argument("plan")
    parser.add_argument("samples", nargs="+")
    args = parser.parse_args()
    with open(args.plan, encoding="utf-8") as f:
        plan = json.load(f)
    rows = []
    for path in args.samples:
        with open(path, encoding="utf-8") as f:
            rows.extend(json.loads(line) for line in f)
    if args.formal_v4 is not None or args.increment_v4 is not None:
        result = report_v4(rows, plan, formal=args.formal_v4 is not None,
                           candidate=args.formal_v4 or args.increment_v4)
    else:
        result = report(rows, plan)
    print(json.dumps(result, indent=2, sort_keys=True))
    if not result["passed" if args.formal_v4 is not None else "within_limits"]:
        raise SystemExit(1)


if __name__ == "__main__":
    main()
