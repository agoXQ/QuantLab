"""D30 development diagnostics for cold, date-ordered, single research jobs.

The independent low-overhead and natural-GC trials never substitute for D22
or formal acceptance. The caller retains the original plans, workers and logs.
"""
import re
import statistics

from replay_bench import require, validate_sample
from replay_read_bench import sha256, validate_read


# Go 1.25 prints heap values shifted by 20 and clock values truncated to
# microsecond precision in ms. Match the complete line, including CPU fields.
_MS = r"\d+(?:\.\d{1,3})?"
_TRACE = re.compile(
    rf"gc (?P<number>\d+) @(?P<time>\d+\.\d{{3}})s \d+%: "
    rf"(?P<first>{_MS})\+{_MS}\+(?P<last>{_MS}) ms clock, "
    rf"(?P<stop>{_MS})\+(?P<assist>{_MS})/(?P<worker>{_MS})/(?P<idle>{_MS})\+(?P<restart>{_MS}) ms cpu, "
    r"(?P<start>\d+)->(?P<end>\d+)->(?P<live>\d+) MB, (?P<goal>\d+) MB goal, "
    r"\d+ MB stacks, \d+ MB globals, (?P<procs>\d+) P"
)


def _microseconds(ms):
    whole, _, decimal = ms.partition(".")
    return int(whole) * 1000 + int(decimal.ljust(3, "0"))


def _gc_summary(cycles):
    if not cycles:
        return {"cycles": 0}
    result = {"cycles": len(cycles)}
    for key, field in (("peak_heap_start", "start"), ("peak_heap_end", "end"),
                       ("peak_live", "live"), ("peak_goal", "goal")):
        peak = max(cycles, key=lambda c: c[field])
        result[key] = peak[field]
        result[key + "_cycle"] = peak["number"]

    # A cycle has two discrete pauses. Report the worst individual pause
    # separately from the worst per-cycle sum and from total pause time.
    pauses = sorted(c[k] for c in cycles for k in ("first", "last"))
    worst = max(cycles, key=lambda c: max(c["first"], c["last"]))
    result.update(
        pause_ms=sum(pauses) / 1000,
        max_pause_ms=pauses[-1] / 1000,
        max_pause_cycle=worst["number"],
        max_cycle_pause_ms=max(c["first"] + c["last"] for c in cycles) / 1000,
        p99_pause_ms=pauses[(99 * len(pauses) - 1) // 100] / 1000,
    )
    cpu = ("stop", "assist", "worker", "idle", "restart")
    for name in cpu:
        result[name + "_ms"] = sum(c[name] for c in cycles) / 1000
    result["cpu_ms"] = sum(c[k] for c in cycles for k in cpu) / 1000
    return result


def parse_gc(log, start, end):
    """Summarize completed cycle IDs (start, end] for the six-P fixture.

    The marks carry cumulative completed-cycle counts. A cycle crossing a
    boundary belongs to the interval in which it completed. Slices may be
    empty and repeated slices of the same process do not reset numbering.
    """
    require(isinstance(log, str) and type(start) is int and type(end) is int
            and 0 <= start <= end, "missing or invalid cycle boundaries")
    cycles = []
    for line in log.splitlines():
        match = _TRACE.fullmatch(line)
        require(match, f"missing, malformed or forced gc {len(cycles)+1}")
        c = match.groupdict()
        for field in ("number", "start", "end", "live", "goal", "procs"):
            c[field] = int(c[field])
        for field in ("first", "last", "stop", "assist", "worker", "idle", "restart"):
            c[field] = _microseconds(c[field])
        c["time"] = int(c["time"].replace(".", ""))
        require(c["number"] == len(cycles) + 1, f"expected gc {len(cycles)+1}")
        require(c["procs"] == 6 and (not cycles or c["time"] >= cycles[-1]["time"]),
                f"invalid gc clock or processor count at gc {c['number']}")
        cycles.append(c)
    require(end <= len(cycles), "incomplete execution cycle history")
    return dict(_gc_summary(cycles[start:end]), process=_gc_summary(cycles))


BASE = "0fc5aa01d210d270466836cd9bd6fdb26d9ed660"
_DIGESTS = ("input_digest", "resource_digest", "output_digest",
            "ordered_signal_digest", "ordered_trace_digest")
_HEAP = ("peak_live", "peak_goal", "peak_heap_end")
_KINDS = ("plain", "trace")
_ARMS = ("base", "candidate")


def _check_plan(plan):
    require(plan["profile"] == "window-v4" and plan["mode"]
            and plan["comparison"] in ("segments", "final"),
            "wrong plan")
    require(type(plan["pairs"]) is int and plan["pairs"] >= 5, "need five or more locked pairs")
    require(all(re.fullmatch(r"[0-9a-f]{40}|[0-9a-f]{64}", plan[v]) for v in _ARMS)
            and all(sha256(plan[k]) for k in _DIGESTS), "missing build or fixture identity")
    for v in _ARMS:
        plain, trace = (plan["files"][kind][v] for kind in _KINDS)
        require(sha256(plain) and sha256(trace) and plain != trace, "plain and trace probes must differ")
    if plan["comparison"] == "segments":
        require(plan["base"] == plan["candidate"] != BASE and plan.get("segments", True) is True,
                "segment selection needs a common v4 source")
    else:
        require(plan["base"] == BASE != plan["candidate"]
                and type(plan.get("segments", False)) is bool
                and all(plan["files"][k]["base"] != plan["files"][k]["candidate"] for k in _KINDS),
                "final trial needs the current and new workers")


def _check_sample(r, plan):
    validate_sample(r)
    validate_read(r)
    kind, side = r["kind"], r["variant"]
    require(r["profile"] == plan["profile"] and r["mode"] == plan["mode"]
            and r["commit"] == plan[side] and r["binary_sha256"] == plan["files"][kind][side]
            and all(r[k] == plan[k] for k in _DIGESTS), "changed trial, source, worker or digests")
    if "disabled" in plan:
        require(r["disabled"] == plan["disabled"][side], "changed feature flags")
    require(r["workload"] == "research" and r["state"] == "cold" and r["reports"] == 1
            and r["workload_size"] == 5000 and r.get("layout", "date") == "date"
            and r["start"] == "2021-01-01" and r["end"] == "2025-12-31"
            and not r.get("warmup") and not r.get("warmup_ns") and not r.get("first_difference"),
            "expected a full cold date-ordered research job")
    require(r["sampling_complete"] is True and not r.get("db_swap_peak") and not r.get("sampling_issues")
            and type(r["temp_written_bytes"]) is int and r["temp_written_bytes"] >= 0,
            "invalid PG observations")
    times = [r["events"][k] for k in ("begin", "ready", "submitted", "readable")]
    require(all(type(t) is int for t in times) and times == sorted(times)
            and type(r["after_submit_ns"]) is int
            and 0 < r["after_submit_ns"] <= r["elapsed_ns"] - r["stages"]["preparation"],
            "missing phases or invalid submission timing")
    require(type(r["max_gap_ns"]) is int and 0 < r["max_gap_ns"] <= 500_000_000
            and type(r["coverage_ns"]) is int
            and abs(r["coverage_ns"] - r["elapsed_ns"]) * 200 <= 7 * r["elapsed_ns"],
            "incomplete resource sampling")
    v4 = side == "candidate" or plan["comparison"] == "segments"
    segmented = side == "candidate" and (plan["comparison"] == "segments" or plan.get("segments", False))
    _check_counters(r["counters"], v4, segmented)
    return _check_probe(r, v4)


def _check_counters(c, v4, segmented):
    require(c["windows"] == 22 and c["history_rows"] == 6405000 and c["blocks"] == c["compressions"] == 62
            and c["used"] == c["index_rows"] == c["source_rows"] == 6820000
            and c["decoded"] >= c["used"] and c["payload_reads"] == c["decodes"] > 0,
            "wrong fixture or changed window accounting")
    if v4:
        require(c["window_detached"] == 21 and c["window_shares"] == 22 * 4999
                and c["window_exact"] == 21 * 5000, "P0 not exercised")
        hits = c.get("decode_segment_windows", 0)
        require(c["decode_materialized_rows"] == c["used"] and 0 < c["decode_moved_rows"]
                and hits <= c["windows"] and (hits > 0) == segmented, "wrong decoder path or row counts")
    else:
        require(not any(c.get(k) for k in ("window_detached", "window_exact", "window_shares",
                                          "decode_segment_windows")), "P0/P1 in current worker")


def _check_probe(r, v4):
    if r["kind"] == "plain":
        traced = ("gc", "gc_start", "gc_end", "window_allocated_bytes", "history_retained_old", "last_window_copy_rows")
        require(not r.get("gc_log") and not any(k in r for k in traced), "trace in plain sample")
        return None
    require(type(r["window_allocated_bytes"]) is int and 0 < r["window_allocated_bytes"] <= r["allocated_bytes"],
            "invalid window allocation count")
    if v4:
        require(r["history_retained_old"] == r["last_window_copy_rows"] == 0, "stale or last-window history")
    gc = parse_gc(r["gc_log"], r["gc_start"], r["gc_end"])
    require(0 < gc["cycles"] <= r["gc_cycles"] <= gc["process"]["cycles"]
            and r.get("gc", gc) == gc, "missing or inconsistent natural cycles")
    return gc


def _pairs(rows, plan):
    _check_plan(plan)
    seen = {"process": set(), "operation": set(), "tag": set()}
    last_end = -1
    paired = {kind: [] for kind in _KINDS}
    count = {kind: 0 for kind in _KINDS}
    for row in rows:
        kind, side = row["kind"], row["variant"]
        require(kind in _KINDS and side in _ARMS, "unknown kind or variant")
        pair, order = divmod(count[kind], 2)
        expected = _ARMS[(pair + order) % 2]
        require(type(row["pair"]) is int and type(row["order"]) is int
                and row["pair"] == pair + 1 and row["order"] == order + 1
                and side == expected, "expected alternating AB/BA pairs")
        require(len(row["operation_ids"]) == 1, "expected one command")
        for label, value in (("operation", row["operation_ids"][0]), ("tag", row["tag"]), ("process", row["process"])):
            require(value and value not in seen[label], f"missing or reused {label}")
            seen[label].add(value)
        gc = _check_sample(row, plan)
        require(row["events"]["begin"] > last_end, "overlapping cold processes")
        last_end = row["events"]["readable"]
        if order == 0:
            paired[kind].append({})
        count[kind] += 1
        detail = {k: row[k] for k in ("tag", "elapsed_ns", "after_submit_ns", "rss_bytes",
                                     "allocated_bytes", "temp_written_bytes", "stages")}
        if gc:
            detail.update(gc=gc, window_allocated_bytes=row["window_allocated_bytes"])
        detail.update({k: row["counters"][k] for k in
                       ("decoded", "payload_reads", "decodes", "source_sql", "spool_bytes")})
        if "decode_moved_rows" in row["counters"]:
            detail["decode_moved_rows"] = row["counters"]["decode_moved_rows"]
        paired[kind][-1][side] = detail
    require(all(len(g) == plan["pairs"] and len(g[-1]) == 2 for g in paired.values()),
            "missing or excess locked pairs")
    return paired


def _series(group, metric):
    # Integer microseconds retain the precision of gctrace even at the limit.
    def value(r):
        if metric in ("pause_ms", "max_pause_ms"):
            return round(r["gc"][metric] * 1000)
        return r["gc"][metric] if metric in _HEAP else r[metric]
    return [[value(p[v]) for p in group] for v in _ARMS]


def _compare(paired, comparison):
    ratios, values, failures, warnings = {}, {}, [], []
    final = comparison == "final"
    limits = [("rss_bytes", "plain", max, 95 if final else 105)]
    limits.extend((k, "trace", max, 90 if final else 105) for k in _HEAP)
    if final:
        limits.extend([("elapsed_ns", "plain", statistics.median, 105),
                       ("after_submit_ns", "plain", statistics.median, 105),
                       ("pause_ms", "trace", statistics.median, 110)])
    else:
        limits.extend([("window_allocated_bytes", "trace", statistics.median, 100),
                       ("decode_moved_rows", "trace", sum, 100)])
    for metric, kind, reduce, limit in limits:
        a, b = map(reduce, _series(paired[kind], metric))
        require(a > 0 or metric == "pause_ms", f"invalid baseline {metric}")
        ratios[metric] = b / a if a else None
        values[metric] = dict(base=a/1000, candidate=b/1000) if metric == "pause_ms" else dict(base=a, candidate=b)
        if 100 * b > limit * a or limit == 100 and b == a:
            failures.append(metric)

    tails = {}
    if final:
        for metric, kind in (("elapsed_ns", "plain"), ("max_pause_ms", "trace")):
            a, b = _series(paired[kind], metric)
            slower = [i for i, (x, y) in enumerate(zip(a, b), 1) if y > x]
            worst = paired[kind][b.index(max(b))]["candidate"]
            tails[metric] = dict(slower_pairs=slower, worst_sample=worst["tag"],
                                 max_ratio=max(b) / max(a) if max(a) else None)
            if metric == "max_pause_ms":
                tails[metric]["cycle"] = worst["gc"]["max_pause_cycle"]
            if max(b) * 100 > max(a) * 105 or 2 * len(slower) > len(a):
                warnings.append(metric)
    else:
        for group in paired.values():
            for p in group:
                for k in ("decoded", "payload_reads", "decodes", "source_sql", "spool_bytes", "temp_written_bytes"):
                    if p["candidate"][k] > p["base"][k]:
                        failures.append(f"{p['candidate']['tag']}: increased {k}")
        # The low-overhead workers must realize the same copy reduction.
        a, b = map(sum, _series(paired["plain"], "decode_moved_rows"))
        if b >= a:
            failures.append("plain: decode_moved_rows")
    return dict(failures=failures, ratios=ratios, values=values, pairs=paired,
                warnings=warnings, needs_followup=bool(warnings), tails=tails)


def report(rows, plan):
    """Check scheduled plain and trace AB/BA trials against a locked plan.

    comparison='segments' compares P0 to P0 plus segments on one v4 source.
    comparison='final' compares BASE to v4, optionally with segments=True.
    The collector attaches the full plaintext gc_log for each trace record.
    A tail warning requires a separate follow-up, preserving this verdict.
    """
    result = dict(profile="window-v4", passed=False, within_limits=False, status="blocked")
    try:
        paired = _pairs(rows, plan)
        result.update(_compare(paired, plan["comparison"]))
    except (KeyError, ValueError, TypeError, AttributeError, IndexError, OverflowError) as exc:
        result["failures"] = [f"invalid measurements: {exc}"]
        return result
    result["within_limits"] = not result["failures"]
    if not result["within_limits"]:
        result["status"] = "failed"
    elif result["needs_followup"]:
        result["status"] = "inconclusive"
    else:
        result["status"] = "diagnostic"
    return result
