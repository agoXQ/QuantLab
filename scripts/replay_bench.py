"""Check paired daily-backtest measurements in nanoseconds and bytes."""
import statistics

STAGES = ("preload", "preparation", "queue", "load", "verify", "evaluate", "match", "persist", "readable")
COUNTERS = ("source_scans", "source_rows", "source_bytes", "blocks", "converted_bars",
            "ma_points", "raw_retained", "persisted_bytes", "spool_bytes")


def require(condition, message):
    if not condition:
        raise ValueError(message)


def validate_sample(s):
    require(s.get("ok") is True and s.get("failures") == [] and s.get("duplicate_charges") == 0,
            "failed or unreconciled request")
    for k in ("input_digest", "output_digest", "resource_digest", "process"):
        require(s.get(k), f"missing {k}")
    for k in ("elapsed_ns", "rss_bytes", "allocated_bytes"):
        require(type(s.get(k)) is int and s[k] > 0, f"invalid {k}")
    for group, fields in (("stages", STAGES), ("counters", COUNTERS)):
        for k in fields:
            v = s.get(group, {}).get(k)
            require(type(v) is int and v >= 0, f"invalid {group}.{k}")
    st = s["stages"]
    # Parallel workers overlap. Do not sum their CPU times to infer elapsed time.
    require(s["elapsed_ns"] >= st["preparation"] + st["preload"], "preparation outside timer")
    require(s["submitted"] == s["reports"] > 0, "missing report")


WORKLOADS = ("ordinary", "research", "batch", "v2")
STATES = ("cold", "warm")
VERSIONS = ("base", "candidate")


def verify_evidence(row, workload, version, manifests):
    # The external runner retains a sealed manifest of build flags, dependencies,
    # request, strategy list, database/resource limits and sampling policy.
    require(row.get("resources") and row.get("commit") and row.get("artifact_manifest_digest"),
            "missing build or environment manifest")
    key = workload, version
    manifest = row["commit"], row["artifact_manifest_digest"]
    require(manifests.setdefault(key, manifest) == manifest, "changed build manifest")
    require(row.get("ordered_trace_digest") and row["first_difference"] is None,
            "missing trace or mismatched result")
    require(row.get("oom") is False and row.get("timed_out") is False, "OOM or timeout")
    peaks = row["peak_by_service"]
    require("engine" in peaks and (workload in ("v2", "ordinary") or "mcp" in peaks)
            and all(type(v) is int and 0 < v <= row["rss_bytes"] for v in peaks.values()),
            "missing service peaks")
    if workload != "v2":
        require(row["stages"]["readable"] > 0, "report readability not timed")
        for phase in ("before", "completed", "after"):
            value = row["storage"][phase]
            require(type(value) is int and value >= 0, f"invalid storage at {phase}")


def pairs(records, workloads, diagnostic=False):
    """Reject incomplete, unpaired or non-comparable samples before computing any ratios."""
    grouped = {(w, state): [] for w in workloads for state in STATES}
    manifests = {}
    fingerprints, artifacts, operations, processes = {}, {}, set(), {}
    for row in records:
        validate_sample(row)
        w, state, v = row["workload"], row["state"], row["version"]
        key = w, state
        require(key in grouped and v in VERSIONS, "unexpected workload, state or version")
        profile = "diagnostic" if diagnostic else "acceptance"
        require(row.get("profile") == profile, f"expected {profile} measurements")
        count = 5 if w == "batch" else 1
        require(row["submitted"] == count, "wrong strategy count")
        ids = row["operation_ids"]
        require(len(ids) == len(set(ids)) == count and all(ids), "missing or repeated operation")
        require(operations.isdisjoint(ids), "reused a previous operation")
        operations.update(ids)
        bounds = row["start"], row["end"]
        if w == "v2":
            require(row["workload_size"] == 3000 and bounds == ("2024-01-01", "2024-04-29"), "invalid V2 load")
        if w == "batch" and not diagnostic:
            require(row["workload_size"] >= 5000 and bounds == ("2021-01-01", "2025-12-31"), "incomplete 5-year sample")
        identity = (row["input_digest"], row["output_digest"], row["resource_digest"], bounds, row["workload_size"])
        if not diagnostic:
            verify_evidence(row, w, v, manifests)
            identity += row["ordered_trace_digest"], row["resources"]
        require(fingerprints.setdefault(w, identity) == identity, f"{w}: input, output or resources changed")
        sha = row["binary_sha256"]
        require(sha and artifacts.setdefault((w, v), sha) == sha, "changed build during test")
        if not diagnostic:
            require(artifacts.get((w, VERSIONS[1 - VERSIONS.index(v)])) != sha, "need separate artifacts")
        order = len(grouped[key]) % 2
        pair = len(grouped[key]) // 2 + 1
        require(row["pair"] == pair and row["order"] == order + 1 and
                v == VERSIONS[order if pair % 2 else 1-order], "expected alternating AB/BA pairs")
        proc = (w, row["process"])
        label = (v, state, pair if state == "cold" else 0)
        require(processes.setdefault(proc, label) == label, "process reused between conditions")
        if state == "warm":
            require(processes.setdefault((w, v, state), proc) == proc, "process restarted during warm runs")
        warmup = row.get("warmup")
        ns = row.get("warmup_ns", 0)
        require(type(ns) is int and ns >= 0 and
                row.get("elapsed_with_warmup_ns", row["elapsed_ns"] + ns) == row["elapsed_ns"] + ns,
                "inconsistent warmup cost")
        if warmup is not None:
            validate_sample(warmup)
            if not diagnostic:
                verify_evidence(warmup, w, v, manifests)
                require(warmup["ordered_trace_digest"] == row["ordered_trace_digest"], "warmup trace mismatch")
            require(state == "warm" and pair == 1 and ns == warmup["elapsed_ns"], "misplaced warmup")
            for field in ("version", "workload", "workload_size", "start", "end", "process", "binary_sha256",
                          "resource_digest", "input_digest", "output_digest", "submitted"):
                require(warmup[field] == row[field], f"warmup differs in {field}")
            ids = warmup["operation_ids"]
            require(len(set(ids)) == len(ids) == count and all(ids) and operations.isdisjoint(ids),
                    "reused warmup command")
            operations.update(ids)
        else:
            require(ns == 0, "missing warmup measurements")
        grouped[key].append(row)
    for key, rows in grouped.items():
        require(len(rows) >= 10 and len(rows) % 2 == 0, f"{key}: need at least five complete pairs")
    return grouped


def summarize(rows):
    def median(fn):
        return statistics.median(fn(r) for r in rows)

    return dict(
        samples=len(rows),
        elapsed_ns=median(lambda r: r["elapsed_ns"] + r.get("warmup_ns", 0)),
        active_ns=median(lambda r: r["elapsed_ns"]),
        total_ns=sum(r["elapsed_ns"] + r.get("warmup_ns", 0) for r in rows),
        warmup_ns=sum(r.get("warmup_ns", 0) for r in rows),
        preparation_ns=median(lambda r: r["stages"]["preload"] + r["stages"]["preparation"]),
        rss_bytes=max(max(r["rss_bytes"], r.get("warmup", {}).get("rss_bytes", 0)) for r in rows),
        allocated_bytes=median(lambda r: r["allocated_bytes"]),
        stages={k: median(lambda r: r["stages"][k]) for k in STAGES},
        counters={k: median(lambda r: r["counters"][k]) for k in COUNTERS},
    )


def report(records, diagnostic=False):
    """Only a complete, matched, independently built acceptance series can pass."""
    result = dict(profile="diagnostic" if diagnostic else "acceptance", passed=False,
                  within_limits=False, groups={}, failures=[])
    try:
        groups = pairs(records, WORKLOADS, diagnostic)
    except (KeyError, TypeError, ValueError, AttributeError) as exc:
        result["failures"].append(f"invalid measurements: {exc}")
        result["bad_samples"] = [
            {k: r.get(k) for k in ("workload", "state", "pair", "order", "version",
                                   "failures", "first_difference", "oom", "timed_out", "reports")}
            for r in records if isinstance(r, dict) and
            (not r.get("ok") or r.get("failures") or r.get("first_difference") is not None or
             r.get("duplicate_charges") or r.get("oom") or r.get("timed_out") or r.get("reports") != r.get("submitted"))
        ]
        return result
    for (name, state), rows in groups.items():
        key = f"{name}/{state}"
        samples = {v: [r for r in rows if r["version"] == v] for v in VERSIONS}
        stats = {v: summarize(samples[v]) for v in VERSIONS}
        limits = dict(elapsed_ns=105, rss_bytes=105)
        if (name, state) == ("batch", "cold"):
            limits["preparation_ns"] = 70
        if (name, state) == ("v2", "cold"):
            limits["elapsed_ns"] = 70
        ratios = {}
        violations = []
        for metric, percent in limits.items():
            before, after = [stats[v][metric] for v in VERSIONS]
            ratios[metric] = after / before if before else None
            if not before or not after or 100 * after > percent * before:
                violations.append(metric)
        for row in samples["candidate"]:
            for sample in (row, row.get("warmup")):
                if sample is None:
                    continue
                c = sample["counters"]
                if c["raw_retained"]:
                    violations.append("raw_retained")
                if name in ("batch", "research") and c["source_scans"] != 1:
                    violations.append("source_scans")
        result["groups"][key] = dict(**stats, ratios=ratios, limits_percent=limits,
                                     violations=sorted(set(violations)))
        result["failures"].extend(f"{key}: {field}" for field in sorted(set(violations)))
    result["within_limits"] = not result["failures"]
    result["passed"] = not diagnostic and result["within_limits"]
    return result


def main():
    import argparse
    import json

    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--diagnostic", action="store_true", help="describe short runs without granting acceptance")
    parser.add_argument("logs", nargs="+", help="unfiltered JSONL files from the paired workers")
    args = parser.parse_args()
    rows = []
    for path in args.logs:
        with open(path, encoding="utf-8") as f:
            rows.extend(json.loads(line) for line in f)
    data = report(rows, args.diagnostic)
    print(json.dumps(data, sort_keys=True, indent=2))
    if not data["passed"] and not (args.diagnostic and data["groups"]):
        raise SystemExit(1)


if __name__ == "__main__":
    main()
