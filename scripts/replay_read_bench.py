"""D22 increment only. Compare unmodified 0e16491 with the same candidate.

The plan fixes profile "read-v3", base and candidate hashes, layouts ["stock",
"date"], pairs (>=5), concurrency and workloads keyed by ordinary, research
and batch. Each workload fixes input_digest and resource_digest. The three ordered_trace_digest, ordered_signal_digest
and actual_input_digest hashes may also be pinned for a workload. Runner
records follow the diagnostic REPLAY_SAMPLE format, extended by Monitor,
layout, concurrency, commit, planned_pairs, gc_cycles and candidate reads.
Use summarize(one_version_rows) for exploratory runs. No diagnostics can
grant release acceptance. Use replay_bench for the separate formal test.
"""
import argparse
import datetime
import functools
import hashlib
import json
import re
import statistics

import replay_bench
from replay_bench import require
from replay_profile import measure


BASE = "0e16491f55694ee0b64c53e0c6fc9b7fefcc60b9"
SERVICE = ("ordinary", "research", "batch")


def sha256(text):
    return isinstance(text, str) and re.fullmatch(r"[a-f0-9]{64}", text)


def validate_read(r, expected_path="packed", *, required_pool=None):
    """Cross-check the actual SQL partitions against independent pool and row totals."""
    c = r["counters"]
    require(type(r.get("gc_cycles")) is int and r["gc_cycles"] >= 0, "missing GC observations")
    require(not c["raw_retained"], "retained raw data")
    if r["workload"] == "ordinary":
        n = c["batch_calls"]
        require(n > 0 and c["ordinary_stream_rows"] == c["ordinary_rows"] > 0
                and c.get("ordinary_rejected", 0) == c.get("ranked_queries", 0) == 0
                and not c["source_scans"] and not r.get("reads")
                and all(c[k] == n for k in ("ordinary_streams", "ordinary_sql", "ordinary_projected",
                                           "ordinary_unsorted", "ordinary_filled")),
                "ordinary path not exercised or unexpected fallback")
        require(c["spool_bytes"] == 0, "unexpected ordinary spool")
        return

    replay_bench.validate_cache(c)
    require(c["source_scans"] == c["source_completed"] == 1 and len(r["reads"]) == 1
            and not c.get("source_invalid", 0), "incomplete source traversal")
    read = r["reads"][0]
    batches = read["batches"]
    require(read["complete"] is True and read["count"] == c["source_codes"] == r["workload_size"]
            and sha256(read["requested"]) and sha256(read["ordered"])
            and read["version"] and read["mode"] in ("strict", "research")
            and datetime.date.fromisoformat(read["start"]) <= datetime.date.fromisoformat(r["start"])
            and read["end"] == r["end"], "source identity mismatch")
    if required_pool:
        for k in ("requested", "ordered", "start", "end", "mode", "version"):
            require(required_pool[k] == read[k], "unexpected " + k)
    path = read["path"]
    require(path == expected_path and path in ("packed", "raw") and c["source_path_" + path] == 1
            and len(batches) == c["source_sql"] > 1, "wrong source path or SQL count")
    end = last_ns = 0
    seen = set()
    for b in batches:
        require(b["failed"] is False and b["from"] == end and 0 < b["to"] - end <= 128
                and sha256(b["codes"]) and b["codes"] == b["planned"] and b["codes"] not in seen
                and 0 < b["begin_ns"] <= b["end_ns"] and b["begin_ns"] >= last_ns
                and all(type(b[k]) is int and b[k] >= 0 for k in
                        ("from", "to", "rows", "bytes", "canonical", "begin_ns", "end_ns")),
                f"invalid or repeated batch at {end}")
        seen.add(b["codes"])
        end, last_ns = b["to"], b["end_ns"]
    require(end == read["count"], "omitted source securities")
    for field, total in (("rows", "source_rows"), ("bytes", "source_field_bytes"),
                         ("canonical", "source_canonical_bytes")):
        require(sum(b[field] for b in batches) == c[total] > 0, f"wrong {field} total")
    if path == "raw":
        require(0 < c["source_raw_reserved"] == c["source_raw_released"] <= (8 << 20)
                and c["source_raw_reserved"] <= c["source_raw_process_peak"] <= (12 << 20),
                "missing, leaked or over-budget raw reservation")
    require(c["source_canonical_bytes"] == c["source_bytes"], "missing canonical bytes")
    require(c["spool_bytes"] == c["stage_file_written_bytes"] >= c["stage_file_peak_bytes"] > 0
            and c["stage_file_live_bytes"] == 0, "inconsistent or leaked application spool")


def summarize(rows):
    """Summarize one version in one condition, including its warmup."""
    stats = replay_bench.summarize(rows)
    samples = [s for r in rows for s in (r, r.get("warmup")) if s]
    for key in ("db_anon_shmem_peak", "db_anon_peak", "db_file_peak", "db_shmem_peak",
                "db_kernel_peak", "app_sampled_rss_bytes", "app_anonymous_peak",
                "app_anonymous_blocks_peak", "db_p95_cores", "db_high_cores"):
        stats[key] = max(r[key] for r in samples)
    for key in ("temp_written_bytes", "temp_files", "db_elapsed_ns", "db_preparation_cpu_ns",
                "db_execution_cpu_ns", "db_throttle_count", "db_throttle_ns"):
        stats[key] = sum(r[key] for r in samples)
    stats["app_written_bytes"] = sum(r["counters"]["spool_bytes"] for r in samples)
    stats["db_mean_cores"] = stats["db_cpu_ns"] / stats["db_elapsed_ns"]
    stats["db_events"] = {k: sum(r["db_events"][k] for r in samples) for k in samples[0]["db_events"]}
    stats["gc_cycles"] = sum(r["gc_cycles"] for r in samples) if all("gc_cycles" in r for r in samples) else None
    for key in ("rss_bytes", "elapsed_ns", "db_anon_shmem_peak", "temp_peak_bytes"):
        stats[key+"_by_pair"] = [max(s[key] for s in (r, r.get("warmup")) if s)
                                 if key != "elapsed_ns" else r[key]+r.get("warmup_ns", 0)
                                 for r in rows]
    stats["db_cpu_ns_by_pair"] = [r["db_cpu_ns"] + r.get("warmup", {}).get("db_cpu_ns", 0)
                                 for r in rows]
    return stats


@functools.lru_cache(maxsize=512)
def _fixture_codes(lo, hi):
    # Go codesDigest: uint64 big-endian length followed by code bytes.
    # Both layouts use the same ordered synthetic symbols 000001..005000.
    h = hashlib.sha256()
    for index in range(lo + 1, hi + 1):
        h.update((6).to_bytes(8, "big"))
        h.update(f"{index:06d}".encode("ascii"))
    return h.hexdigest()


def _fixture_read(row):
    c = row["counters"]
    if row["workload"] == "ordinary":
        require(c["direct_queries"] == 880 and not c.get("empty_queries", 0)
                and not c.get("ranked_queries", 0), "expected 880 populated direct queries")
        if row["version"] == "candidate":
            require(sum(c[k] for k in ("ordinary_asc", "ordinary_desc", "ordinary_mixed")) == 110000,
                    "incomplete date order check")
        return
    if row["version"] == "base":
        return
    source = row["reads"][0]
    require(c["metadata_queries"] == c["source_proof_queries"] == 1
            and source["ordered"] == source["requested"] == _fixture_codes(0, 5000)
            and source["mode"] == "strict" and source["version"] == "price-test"
            and source["start"] == "2020-10-09", "unexpected fixture coverage")
    for batch in source["batches"]:
        lo, hi = batch["from"], batch["to"]
        require(batch["codes"] == _fixture_codes(lo, hi)
                and batch["rows"] == 1364 * (hi - lo), f"wrong dense batch at {lo}")


def _window_trial(row, plan):
    """D30 repeats D22 unchanged, with the chosen v4 worker on every request."""
    segmented = plan["window_v4"]["segments"]
    require(type(segmented) is bool and row["input_kind"] == "synthetic"
            and row["without"] == "" and row["raw_trial"] is False
            and sha256(row["binary_sha256"])
            and row["binary_sha256"] == plan["files"][row["version"]], "unlocked D22 worker or switches")
    c = row["counters"]
    if row["version"] == "base" or row["workload"] == "ordinary":
        require(not any(c.get(k) for k in ("window_detached", "window_exact", "window_shares",
                                           "decode_segment_windows")), "unexpected v4 path")
        return
    # This fixture is dense. The real-history inputs may contain trading gaps.
    n = 5 if row["workload"] == "batch" else 1
    require(row["reports"] == n and c["windows"] == 22*n and c["window_detached"] == 21*n
            and c["window_exact"] == 105000*n and c["window_shares"] == 109978*n
            and c["used"] == c["decode_materialized_rows"] == 6820000*n, "missing v4 windows")
    hits = c.get("decode_segment_windows", 0)
    require(type(hits) is int and (0 < hits <= c["windows"] if segmented else hits == 0),
            "wrong D22 decoder")


def _evidence(row, cfg, plan, refs):
    if "window_v4" in plan:
        _window_trial(row, plan)
    v, w = row["version"], row["workload"]
    require(row["commit"] == plan[v] and row["profile"] == "diagnostic"
            and row["concurrency"] == plan["concurrency"] and row["input_digest"] == cfg["input_digest"]
            and row["resource_digest"] == cfg["resource_digest"], "changed run conditions")
    require(refs.setdefault(v, row["binary_sha256"]) == row["binary_sha256"]
            and refs.get("base") != refs.get("candidate"), "changed or shared artifacts")
    require(not row.get("first_difference") and row["stages"]["readable"] > 0,
            "changed result or missing report timing")
    require((row["start"], row["end"], row["workload_size"]) == ("2021-01-01", "2025-12-31", 5000),
            "invalid D22 fixture")
    c = row["counters"]
    if w == "ordinary":
        require(c["ordinary_rows"] == 6520000 and c["batch_calls"] == 880, "wrong ordinary data")
    else:
        require(c["source_rows"] == 6820000 and c["source_scans"] == 1
                and c["compressions"] == c["blocks"] == 62, "wrong preflight data")
    for point in row["read_profile"]["points"]:
        pids = point["rss"]
        require(len(pids) == plan["concurrency"] and
                all(re.fullmatch(r"[1-9][0-9]*", pid) for pid in pids),
                "missing simultaneous worker observations")
    for k, val in measure(row["read_profile"], row).items():
        require(row[k] == val, "inconsistent observation " + k)
    require(row["sampling_complete"] is True and row["db_cpu_ns"] > 0, "incomplete sampling")
    if v == "candidate":
        validate_read(row, cfg.get("path", "packed"), required_pool=cfg.get("pool"))
    _fixture_read(row)
    for key in ("actual_input_digest", "ordered_trace_digest", "ordered_signal_digest"):
        require(sha256(row[key]) and cfg.get(key, row[key]) == row[key], "invalid " + key)
    for key in ("input_digest", "output_digest", "ordered_trace_digest", "ordered_signal_digest",
                "actual_input_digest"):
        require(refs.setdefault((w, key), row[key]) == row[key], "changed " + key)


def _partition(rows, plan):
    require(plan["profile"] == "read-v3" and plan["base"] == BASE
            and plan["candidate"] not in (BASE, replay_bench.BASELINE, replay_bench.WINDOW_BASELINE)
            and re.fullmatch(r"(?:[a-f0-9]{40}|[a-f0-9]{64})", plan["candidate"]), "wrong baseline or candidate")
    require(plan["layouts"] == ["stock", "date"] and plan["workloads"].keys() == set(SERVICE)
            and type(plan["pairs"]) is int and plan["pairs"] >= 5
            and type(plan["concurrency"]) is int and plan["concurrency"] in (1, 2), "wrong experiment plan")
    require(all(r["layout"] in plan["layouts"] for r in rows), "unknown layout")
    refs = {}
    out = {}
    for layout in plan["layouts"]:
        group = replay_bench.pairs([r for r in rows if r["layout"] == layout], SERVICE, diagnostic=True)
        for (w, state), records in group.items():
            for row in records:
                require(row["planned_pairs"] == plan["pairs"], "missing or excess pairs")
                _evidence(row, plan["workloads"][w], plan, refs)
                if row["pair"] == 1 and state == "warm":
                    warmup = row["warmup"]
                    require(warmup["state"] == state and warmup["layout"] == layout
                            and warmup["pair"] == 0, "invalid warmup")
                    _evidence(warmup, plan["workloads"][w], plan, refs)
            out[layout, w, state] = records
    return out


def _compare(stats, workload):
    base, candidate = stats["base"], stats["candidate"]
    limits = dict(elapsed_ns=105, rss_bytes=105, db_anon_shmem_peak=105,
                  app_anonymous_peak=105, app_written_bytes=105,
                  temp_peak_bytes=100 if workload == "ordinary" else 10,
                  temp_written_bytes=100 if workload == "ordinary" else 10,
                  db_cpu_ns=90 if workload == "ordinary" else 100)
    violations, warnings = [], []
    ratios, changes = {}, {}
    for key, percent in limits.items():
        a, b = base[key], candidate[key]
        ratios[key] = b / a if a else None
        if 100*b > percent*a or key == "db_cpu_ns" and a == b:
            violations.append(key)
    if base["temp_files"] == 0 and candidate["temp_files"] > 0:
        violations.append("temp_files")
    for metric in ("rss_bytes", "elapsed_ns", "db_cpu_ns", "db_anon_shmem_peak", "temp_peak_bytes"):
        key = metric + "_by_pair"
        changes[metric] = [b-a for a, b in zip(base[key], candidate[key])]
    # Distinguish improvements from reversals. The margin is estimated by
    # median absolute deviation of the paired differences, not rounded ratios.
    diffs = changes["db_cpu_ns"]
    center = statistics.median(diffs)
    noise = max(statistics.median(abs(d-center) for d in diffs),
                .01 * statistics.median(base["db_cpu_ns_by_pair"]))
    uncertain = abs(center) <= noise or min(diffs) < 0 < max(diffs)
    if uncertain:
        warnings.append("CPU direction unstable or within measurement noise")
    if candidate["db_mean_cores"] > base["db_mean_cores"]:
        warnings.append("higher mean cores")
    if candidate["db_events"]["limit"] and (
            candidate["db_events"]["reclaimed"] > base["db_events"]["reclaimed"]
            or candidate["max_elapsed_ns"] > base["max_elapsed_ns"]):
        violations.append("pressure_at_limit")
    return dict(**stats, ratios=ratios, limits_percent=limits, changes=changes,
                violations=violations, warnings=warnings, uncertain=uncertain, cpu_noise_ns=noise)


def report(rows, plan):
    result = dict(profile="read-v3", passed=False, within_limits=False, status="blocked",
                  groups={}, failures=[], uncertain=[])
    try:
        groups = _partition(list(rows), plan)
        for (layout, workload, state), records in groups.items():
            key = f"{layout}/{workload}/{state}"
            stats = {v: summarize([s for s in records if s["version"] == v])
                     for v in replay_bench.VERSIONS}
            group = result["groups"][key] = _compare(stats, workload)
            if group["uncertain"]:
                result["uncertain"].append(key)
            result["failures"].extend(f"{key}: {k}" for k in group["violations"])
    except (KeyError, TypeError, ValueError, AttributeError, IndexError, ZeroDivisionError) as exc:
        result["failures"].append(f"invalid measurements: {exc}")
        return result
    if result["failures"]:
        result["status"] = "failed"
    elif result["uncertain"]:
        result["status"] = "inconclusive"
    else:
        result.update(within_limits=True, status="diagnostic")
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
    verdict = report(rows, plan)
    print(json.dumps(verdict, indent=2, sort_keys=True))
    if not verdict["within_limits"]:
        raise SystemExit(1)


if __name__ == "__main__":
    main()
