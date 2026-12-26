"""Check paired daily-backtest measurements in nanoseconds and bytes.

--diagnostic accepts legacy worker logs. --incremental checks one or more
AB/BA pairs of the D15 five-year fixture. Label the two builds with commit
and use one window_options combination per workload (server_hash, reuse,
current_index, decode, direct are booleans defaulting to true).
Neither mode grants acceptance. For formal evidence use --manifest
with a separate reviewed JSON plan (see replay_history.md). The original
0e16491 plan remains readable without the read-history-v3 extension.
The initial_state_digest identifies each group's starting conditions before
its optional preload. rss_bytes is a simultaneous total, never a sum of highs.
"""
import re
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
    require(s.get("oom", False) is False and s.get("timed_out", False) is False,
            "OOM or timeout")
    require(s.get("sampling_complete", True) is True, "incomplete sampling")
    for k in ("input_digest", "output_digest", "resource_digest", "process"):
        require(s.get(k), f"missing {k}")
    for k in ("elapsed_ns", "rss_bytes", "allocated_bytes"):
        require(type(s.get(k)) is int and s[k] > 0, f"invalid {k}")
    for group, fields in (("stages", STAGES), ("counters", COUNTERS)):
        for k in fields:
            v = s.get(group, {}).get(k)
            require(type(v) is int and v >= 0, f"invalid {group}.{k}")
    require(all(type(v) is int and v >= 0 for v in s["counters"].values()), "invalid counters")
    require(all(type(v) is int and 0 < v <= s["rss_bytes"]
                for v in s.get("peak_by_service", {}).values()), "invalid service peaks")
    for key in ("db_peak_bytes", "temp_peak_bytes", "db_cpu_ns"):
        if key in s:
            require(type(s[key]) is int and s[key] >= 0, f"invalid {key}")
    cost = s.get("observer_ns", 0)
    require(type(cost) is int and 0 <= cost <= s["elapsed_ns"], "inconsistent observation cost")
    st = s["stages"]
    # Parallel workers overlap. Do not sum their CPU times to infer elapsed time.
    require(s["elapsed_ns"] >= st["preparation"] + st["preload"], "preparation outside timer")
    require(s["submitted"] == s["reports"] > 0, "missing report")


WORKLOADS = ("ordinary", "research", "batch", "v2")
STATES = ("cold", "warm")
VERSIONS = ("base", "candidate")


# Independent comparison points from D9 and D15. A diagnostic binary can
# never serve as the pre-optimisation baseline or the acceptance candidate.
BASELINE = "62e483567c827f692e1efad228fa04eff9852fad"
WINDOW_BASELINE = "e090262dc3035d9fc0b030566d92f60dcd1b5fbb"


def check_manifest(records, plan, *, historical_increment=False):
    """Compare measurements with the separately reviewed, pre-run plan.

    The caller retains the sealed plan, binaries, traces and original logs.
    This checks consistency; it does not establish authenticity of those files.
    """
    from replay_read_bench import BASE as read_base

    records = list(records)
    profile = "diagnostic" if historical_increment else "acceptance"
    require(plan and plan["profile"] == profile, "missing or wrong comparison manifest")
    require(plan["base"] == (read_base if historical_increment else BASELINE)
            and plan["candidate"] not in (BASELINE, WINDOW_BASELINE)
            and re.fullmatch("[a-f0-9]{40}", plan["candidate"]), "incorrect comparison commits")
    if not historical_increment and plan["candidate"] == read_base:
        require("protocol" not in plan and
                all("protocol" not in s and "reads" not in s
                    for r in records for s in (r, r.get("warmup")) if s),
                "historical plan cannot verify new samples")
    else:
        from replay_history import validate_history
        validate_history(records, plan, formal=not historical_increment)
    for row in records:
        w, v, state = row["workload"], row["version"], row["state"]
        expected = plan["workloads"][w]
        require(expected["input_kind"] == ("v2_fixture" if w == "v2" else "historical"),
                "not the approved workload")
        require(row["planned_pairs"] == expected["pairs"][state], "different sample plan")
        for sample in (row, row.get("warmup")):
            if sample is None:
                continue
            require(sample["profile"] == profile and sample["commit"] == plan[v],
                    "unexpected profile or commit")
            for field in ("binary_sha256", "artifact_manifest_digest"):
                require(sample[field] == expected[v][field], f"unexpected {field}")
            for field in ("input_digest", "input_kind", "resource_digest", "observer_digest"):
                require(sample[field] and sample[field] == expected[field], f"unexpected {field}")
            require(sample["initial_state_digest"] and
                    sample["initial_state_digest"] == expected["initial_state_digest"][state],
                    "different initial state")
            require("observer_ns" in sample, "missing observation cost")
        if state == "warm" and row["pair"] == 1:
            require(row.get("warmup"), "missing warmup sample")


def verify_evidence(row, workload, version, manifests):
    # The external runner retains a sealed manifest of build flags, dependencies,
    # request, strategy list, database/resource limits and sampling policy.
    require(row.get("resources") and row.get("commit") and row.get("artifact_manifest_digest"),
            "missing build or environment manifest")
    key = workload, version
    manifest = row["commit"], row["artifact_manifest_digest"]
    require(manifests.setdefault(key, manifest) == manifest, "changed build manifest")
    require(row.get("ordered_trace_digest") and row.get("ordered_signal_digest") and row["first_difference"] is None,
            "missing trace or mismatched result")
    require(row["sampling_complete"] is True and row["oom"] is False and row["timed_out"] is False,
            "incomplete run")
    peaks = row["peak_by_service"]
    require("engine" in peaks and (workload in ("v2", "ordinary") or "mcp" in peaks),
            "missing service peaks")
    require(tuple(sorted(peaks)) == manifests.setdefault((workload, "services"), tuple(sorted(peaks))),
            "inconsistent service coverage")
    if version == "candidate" and workload in ("batch", "research"):
        validate_cache(row["counters"])
    if workload != "v2":
        require(row.get("db_peak_bytes", 0) > 0 and "db_cpu_ns" in row and "temp_peak_bytes" in row,
                "missing database or temporary storage observations")
        require(row["stages"]["readable"] > 0, "report readability not timed")
        for phase in ("before", "completed", "after"):
            value = row["storage"][phase]
            require(type(value) is int and value >= 0, f"invalid storage at {phase}")


def pairs(records, workloads, diagnostic=False, *, incremental=False):
    """Reject incomplete, unpaired or non-comparable samples before computing any ratios."""
    diagnostic = diagnostic or incremental
    grouped = {} if incremental else {(w, state): [] for w in workloads for state in STATES}
    manifests = {}
    fingerprints, artifacts, operations, processes = {}, {}, set(), {}
    for row in records:
        validate_sample(row)
        w, state, v = row["workload"], row["state"], row["version"]
        key = w, state
        if incremental:
            require(w in ("batch", "ordinary") and state in STATES, "unsupported window workload")
            grouped.setdefault(key, [])
            if v == "base":
                require(row["commit"] == WINDOW_BASELINE, "incorrect incremental baseline")
                if w == "batch":
                    check_batch_counts(row["counters"])
                    if row.get("warmup"):
                        check_batch_counts(row["warmup"]["counters"])
            else:
                require(row["commit"] and row["commit"] not in (BASELINE, WINDOW_BASELINE) and
                        manifests.setdefault("candidate", row["commit"]) == row["commit"],
                        "incorrect incremental candidate")
                flags = row.get("window_options", {})
                require(flags.keys() <= {"server_hash", "current_index", "reuse", "decode", "direct"}
                        and all(type(b) is bool for b in flags.values())
                        and manifests.setdefault((w, "options"), flags) == flags, "changed window options")
                validate_window_counters(row, **flags)
                if row.get("warmup"):
                    validate_window_counters(row["warmup"], **flags)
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
            identity += row["ordered_trace_digest"], row["ordered_signal_digest"], row["resources"]
        require(fingerprints.setdefault(w, identity) == identity, f"{w}: input, output or resources changed")
        sha = row["binary_sha256"]
        require(sha and artifacts.setdefault((w, v), sha) == sha, "changed build during test")
        if not diagnostic or incremental:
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
            if not diagnostic or incremental:
                require(warmup.get("state") == state, "warmup state mismatch")
            if not diagnostic:
                verify_evidence(warmup, w, v, manifests)
                require(all(warmup[k] == row[k] for k in ("ordered_trace_digest", "ordered_signal_digest")),
                        "warmup trace mismatch")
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
    require(grouped, "no measurements")
    minimum = 1 if incremental else 5
    for key, rows in grouped.items():
        require(len(rows) >= 2 * minimum and len(rows) % 2 == 0, f"{key}: need {minimum} complete pairs")
        if not diagnostic or any("planned_pairs" in r for r in rows):
            require(all(type(r.get("planned_pairs")) is int and r["planned_pairs"] * 2 == len(rows)
                        for r in rows), f"{key}: missing or excess pair")
    return grouped


def validate_cache(c):
    require(c.get("cache_live_bytes") == 0, "missing cache accounting or leaked reservation")
    require(0 <= c["cache_peak_bytes"] <= (8 << 20) and
            c["cache_peak_bytes"] <= c["cache_process_peak_bytes"] <= (12 << 20) and
            (not c.get("carry_hits") or c["cache_peak_bytes"]), "invalid cache high-water mark")
    spare = c.get("cache_spare_peak_bytes", 0)
    require(0 <= spare <= min(2 << 20, c["cache_process_peak_bytes"]), "invalid spare capacity")
    # Early diagnostic workers only recorded the total number of rejections.
    if "cache_reject_save" in c or "cache_reject_start" in c:
        require(c.get("cache_reject_save", 0) + c.get("cache_reject_start", 0) == c.get("cache_rejections", 0),
                "inconsistent cache rejection counts")


def check_batch_counts(c):
    require(c["source_scans"] == c["batch_preflights"] == 1 and c["source_rows"] == 6820000
            and c["compressions"] == c["blocks"] == 62 and c["block_reads"] == 1345,
            "inconsistent five-year workload")


def validate_window_counters(row, *, server_hash=True, current_index=True, reuse=True, decode=True, direct=True):
    """D15 sealed 5000-stock synthetic fixture only. Never infer acceptance from it."""
    validate_sample(row)
    require(row["profile"] == "diagnostic" and row["version"] == "candidate" and
            (row["start"], row["end"], row["workload_size"]) == ("2021-01-01", "2025-12-31", 5000),
            "wrong window fixture")
    c = row["counters"]

    def expect(**counts):
        for name, value in counts.items():
            require(c.get(name, 0) == value, f"expected {name}={value}, got {c.get(name)}")

    expect(raw_retained=0)
    if row["workload"] == "ordinary":
        require(row["reports"] == 1, "wrong ordinary count")
        expect(batch_calls=880, ordinary_rows=6520000, direct_queries=880 if direct else 0,
               ranked_queries=0 if direct else 880, empty_queries=0, decodes=0, block_reads=0,
               blocks=0, digest_reads=0, payload_reads=0, block_misses=0, carry_hits=0)
        return
    require(row["workload"] == "batch" and row["reports"] == 5, "wrong batch")
    validate_cache(c)
    check_batch_counts(c)
    if not decode:
        expect(cache_spare_peak_bytes=0)
    expect(windows=110, block_misses=62, batch_calls=0, ordinary_rows=0, used=34100000,
           publish_reads=310, pre_reads=310, post_reads=310, verify_reads=620,
           index_rows=34100000 if current_index else 66125000)
    require("carry_hits" in c, "missing carry hit observation")
    h = c["carry_hits"]
    require(0 <= h <= (105 if reuse else 0), "invalid carry hits")
    digests = 930 + h if server_hash else 0
    expect(decodes=415-h, hit_reads=h, load_reads=415-h, digest_reads=digests,
           payload_reads=1345-digests)
    if server_hash:
        expect(publish_bytes=310*32, pre_bytes=310*32, post_bytes=310*32, hit_bytes=h*32)
    returned = sum(c.get(k + "_bytes", 0) for k in ("publish", "pre", "post", "hit", "load"))
    require(returned > digests * 32, "missing payload bytes")
    expect(block_read_bytes=returned)


def summarize(rows):
    def median(fn):
        return statistics.median(fn(r) for r in rows)

    # Service highs may occur at different times. Use the simultaneous
    # process total in rss_bytes to compare the two builds.
    measured = [sample for r in rows for sample in (r, r.get("warmup")) if sample]
    peaks = {}
    for sample in measured:
        for name, value in sample.get("peak_by_service", {}).items():
            peaks[name] = max(value, peaks.get(name, 0))

    def observation(name, combine):
        if all(name in s for s in measured):
            return combine(s[name] for s in measured)
        return None

    def total(name):
        return sum(s["counters"].get(name, 0) for s in measured)

    fields = set().union(*(r["counters"] for r in rows))
    counters = {k: median(lambda r: r["counters"].get(k, 0)) for k in sorted(fields)}
    for key in ("cache_peak_bytes", "cache_process_peak_bytes", "cache_spare_peak_bytes"):
        if key in counters:
            counters[key] = max(s["counters"].get(key, 0) for s in measured)
    return dict(
        samples=len(rows),
        commit=rows[0].get("commit"),
        binary_sha256=rows[0]["binary_sha256"],
        window_options=rows[0].get("window_options"),
        db_peak_bytes=observation("db_peak_bytes", max),
        temp_peak_bytes=observation("temp_peak_bytes", max),
        db_cpu_ns=observation("db_cpu_ns", sum),
        observer_ns=observation("observer_ns", sum),
        peak_by_service=peaks,
        cache_peak_bytes=counters.get("cache_peak_bytes"),
        cache_process_peak_bytes=counters.get("cache_process_peak_bytes"),
        cache_spare_peak_bytes=counters.get("cache_spare_peak_bytes"),
        cache_rejections=total("cache_rejections"),
        cache_reject_start=total("cache_reject_start"),
        cache_reject_save=total("cache_reject_save"),
        cache_reject_unknown=total("cache_rejections") - total("cache_reject_start") - total("cache_reject_save"),
        max_elapsed_ns=max(r["elapsed_ns"] + r.get("warmup_ns", 0) for r in rows),
        elapsed_ns=median(lambda r: r["elapsed_ns"] + r.get("warmup_ns", 0)),
        active_ns=median(lambda r: r["elapsed_ns"]),
        total_ns=sum(r["elapsed_ns"] + r.get("warmup_ns", 0) for r in rows),
        warmup_ns=sum(r.get("warmup_ns", 0) for r in rows),
        preparation_ns=median(lambda r: r["stages"]["preload"] + r["stages"]["preparation"]),
        rss_bytes=max(s["rss_bytes"] for s in measured),
        allocated_bytes=median(lambda r: r["allocated_bytes"]),
        stages={k: median(lambda r: r["stages"][k]) for k in STAGES},
        counters=counters,
    )


def report(records, diagnostic=False, *, manifest=None, incremental=False):
    """Only a complete, matched, independently built acceptance series can pass."""
    records = list(records)
    profile = "incremental" if incremental else ("diagnostic" if diagnostic else "acceptance")
    result = dict(profile=profile, passed=False, status="blocked",
                  within_limits=False, groups={}, failures=[])
    try:
        groups = pairs(records, WORKLOADS, diagnostic, incremental=incremental)
        if profile == "acceptance":
            check_manifest(records, manifest)
    except (KeyError, TypeError, ValueError, AttributeError, IndexError) as exc:
        result["failures"].append(f"invalid measurements: {exc}")
        result["bad_samples"] = [
            {k: r.get(k) for k in ("workload", "state", "pair", "order", "version",
                                   "failures", "first_difference", "oom", "timed_out", "reports")}
            for r in records if isinstance(r, dict) and
            (not r.get("ok") or r.get("failures") or r.get("first_difference") is not None or
             r.get("duplicate_charges") or r.get("oom") or r.get("timed_out") or r.get("reports") != r.get("submitted"))
        ]
        if result["bad_samples"]:
            result["status"] = "failed"
        return result
    for (name, state), rows in groups.items():
        key = f"{name}/{state}"
        samples = {v: [r for r in rows if r["version"] == v] for v in VERSIONS}
        stats = {v: summarize(samples[v]) for v in VERSIONS}
        limits = dict(elapsed_ns=105, rss_bytes=105)
        if not incremental and (name, state) == ("batch", "cold"):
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
    result["passed"] = profile == "acceptance" and result["within_limits"]
    if result["within_limits"]:
        result["status"] = "passed" if result["passed"] else "diagnostic"
    else:
        result["status"] = "failed"
    return result


def main():
    import argparse
    import json

    parser = argparse.ArgumentParser(description=__doc__)
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--manifest", help="reviewed acceptance plan (JSON)")
    mode.add_argument("--incremental", action="store_true", help="D15 paired window diagnostics only")
    mode.add_argument("--diagnostic", action="store_true", help="describe short runs without granting acceptance")
    parser.add_argument("logs", nargs="+", help="unfiltered JSONL files from the paired workers")
    args = parser.parse_args()
    rows = []
    for path in args.logs:
        with open(path, encoding="utf-8") as f:
            rows.extend(json.loads(line) for line in f)
    plan = None
    if args.manifest:
        with open(args.manifest, encoding="utf-8") as f:
            plan = json.load(f)
    data = report(rows, args.diagnostic, manifest=plan, incremental=args.incremental)
    print(json.dumps(data, sort_keys=True, indent=2))
    if args.incremental and data["within_limits"]:
        return
    if not data["passed"] and not (args.diagnostic and data["groups"]):
        raise SystemExit(1)


if __name__ == "__main__":
    main()
