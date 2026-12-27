import unittest

import replay_window_bench as bench
from test_replay_bench import sample
from test_replay_read_bench import digest, instrument


def cycle(number, heap="110->153->100 MB, 200 MB goal", pause="0.020+1.9+0.030"):
    return (f"gc {number} @0.{number:03d}s 1%: {pause} ms clock, "
            f"0.12+0.011/1.0/2.0+0.18 ms cpu, {heap}, 0 MB stacks, 0 MB globals, 6 P")


class NaturalCycles(unittest.TestCase):
    def setUp(self):
        self.trace = [cycle(1, "500->600->400 MB, 800 MB goal", "0.15+8.3+0.20"),
                      cycle(2), cycle(3, "121->160->120 MB, 220 MB goal", "0.040+2.0+0.010"),
                      cycle(4)]

    def test_cycle_boundaries_and_units(self):
        data = bench.parse_gc("\n".join(self.trace), 1, 3)
        self.assertEqual(data["peak_live"], 120)
        self.assertEqual(data["peak_goal"], 220)
        self.assertEqual(data["peak_heap_end"], 160)
        self.assertEqual(data["cycles"], 2)
        self.assertEqual(data["max_pause_ms"], .04)
        self.assertEqual(data["max_pause_cycle"], 3)
        self.assertEqual(data["p99_pause_ms"], .04)
        self.assertEqual(data["max_cycle_pause_ms"], .05)
        self.assertEqual(data["pause_ms"], .10)
        self.assertEqual(data["cpu_ms"], 6.622)
        self.assertEqual(data["assist_ms"], .022)
        self.assertEqual(data["idle_ms"], 4)
        self.assertEqual(data["process"]["peak_live"], 400)
        self.assertEqual(data["process"]["cycles"], 4)

    def test_reject_incomplete_or_forced(self):
        first, second, peak, last = self.trace
        for lines in ([first, second, last], [first, second, second, last],
                      [first, peak, second, last], [second, peak, last],
                      [first, second, peak + " (forced)", last],
                      [first + " (forced)", second, peak, last],
                      [first, second, peak[:-12], last],
                      [first, second, peak.replace("0.003s", "0.001s"), last]):
            with self.subTest(log=lines), self.assertRaises(ValueError):
                bench.parse_gc("\n".join(lines), 1, 3)

    def test_invalid_interval(self):
        for start, end in ((None, 3), (1, None), (3, 2), (-1, 1), (1, 5), (True, 2)):
            with self.subTest(start=start, end=end), self.assertRaises(ValueError):
                bench.parse_gc("\n".join(self.trace), start, end)

    def test_same_process_slices_and_zero_cycles(self):
        log = "\n".join(self.trace)
        # Repeated or overlapping intervals do not reset process counts.
        self.assertEqual(bench.parse_gc(log, 2, 2)["cycles"], 0)
        self.assertEqual(bench.parse_gc(log, 3, 4)["max_pause_cycle"], 4)
        self.assertEqual(bench.parse_gc(log, 2, 4)["process"], bench.parse_gc(log, 1, 3)["process"])

    def test_nearest_rank_counts_individual_pauses(self):
        records = [cycle(i, pause="0+2.0+0.002") for i in range(1, 50)]
        data = bench.parse_gc("\n".join(records + [cycle(50)]), 0, 50)
        self.assertEqual(data["max_pause_ms"], .030)
        self.assertEqual(data["p99_pause_ms"], .020)


def trial(comparison):
    candidate = "a" * 40
    special = comparison == "final"
    plan = dict(profile="window-v4", comparison=comparison, mode="control", pairs=5,
                base="0fc5aa01d210d270466836cd9bd6fdb26d9ed660" if special else candidate,
                candidate=candidate, files={})
    rows = []
    for key in ("resource_digest", "input_digest", "output_digest", "ordered_signal_digest", "ordered_trace_digest"):
        plan[key] = digest(key)
    for kind in ("plain", "trace"):
        plan["files"][kind] = {side: digest(kind + plan[side]) for side in ("base", "candidate")}
        for pair in range(1, 6):
            order = ("base", "candidate") if pair % 2 else ("candidate", "base")
            for n, side in enumerate(order, 1):
                tag = f"{kind}-{pair}-{n}"
                row = sample()
                row.update(workload="research", version="candidate", operation_ids=[tag])
                instrument(row, "date")
                b = side == "candidate"
                elapsed = 315_000_000 if b else 300_000_000
                begin = len(rows) * 1_000_000_000
                row.update(profile="window-v4", mode="control", kind=kind, pair=pair, order=n,
                           tag=tag, process=tag, variant=side, commit=plan[side], submitted=1,
                           reports=1, binary_sha256=plan["files"][kind][side], temp_written_bytes=0,
                           allocated_bytes=12000, after_submit_ns=105_000_000 if b else 100_000_000,
                           elapsed_ns=elapsed, max_gap_ns=50_000_000, coverage_ns=elapsed,
                           events=dict(begin=begin, ready=begin+150_000_000,
                                       submitted=begin+200_000_000, readable=begin+elapsed),
                           rss_bytes=9500 if b else 10000)
                row.update({k: v for k, v in plan.items() if k.endswith("_digest")})
                row["counters"].update(cache_live_bytes=0, cache_peak_bytes=1000, cache_process_peak_bytes=1100,
                                       windows=22, used=6820000, index_rows=6820000, history_rows=6405000,
                                       decodes=75, payload_reads=75, decoded=8265000)
                if not special or b:
                    row["counters"].update(window_detached=21, window_exact=105000, window_shares=109978,
                                           decode_moved_rows=900 if b else 1000, decode_materialized_rows=6820000,
                                           decode_segment_windows=20 if b and not special else 0)
                if kind == "trace":
                    heap = "120->180->90 MB, 180 MB goal" if b else "115->200->100 MB, 200 MB goal"
                    pause = "0.050+1.0+0.060" if b else "0.040+1.0+0.060"
                    row.update(gc_log="\n".join([cycle(1), cycle(2, heap, pause), cycle(3)]),
                               gc_start=1, gc_end=2, window_allocated_bytes=9000 if b else 10000)
                    if not special or b:
                        row.update(history_retained_old=0, last_window_copy_rows=0)
                rows.append(row)
    return rows, plan


class SegmentSelection(unittest.TestCase):
    def test_reject_false_savings(self):
        for bad in ("rss_bytes", "window_allocated_bytes", "peak", "stale", "temp_written_bytes",
                    "decode_segment_windows", "decode_moved_rows", "decode_materialized_rows",
                    "decoded", "payload_reads", "decodes", "source_sql"):
            rows, plan = trial("segments")
            candidate = rows[11]
            if bad == "rss_bytes":
                rows[1][bad] = 10501
            elif bad == "window_allocated_bytes":
                for r in rows[10:]:
                    r[bad] = 10000
            elif bad == "peak":
                candidate["gc_log"] = candidate["gc_log"].replace("->90 MB", "->106 MB")
            elif bad == "stale":
                candidate["history_retained_old"] = 1
            elif bad == "temp_written_bytes":
                rows[1][bad] = 1
            elif bad == "decode_segment_windows":
                candidate["counters"][bad] = 0
            elif bad == "decode_moved_rows":
                candidate["counters"][bad] = 3000
            else:
                candidate["counters"][bad] += 1
            with self.subTest(case=bad):
                self.assertFalse(bench.report(rows, plan)["within_limits"])

    def test_structural_and_allocation_gain(self):
        rows, plan = trial("segments")
        rows[1]["rss_bytes"] = 10500
        report = bench.report(rows, plan)
        self.assertTrue(report["within_limits"], report["failures"])
        self.assertFalse(report["passed"])
        self.assertEqual(report["ratios"]["window_allocated_bytes"], .9)
        self.assertEqual(report["ratios"]["decode_moved_rows"], .9)
        self.assertEqual(report["ratios"]["rss_bytes"], 1.05)

class FinalTrial(unittest.TestCase):
    def test_exact_thresholds(self):
        rows, plan = trial("final")
        result = bench.report(rows, plan)
        self.assertTrue(result["within_limits"], result["failures"])
        self.assertFalse(result["passed"])
        self.assertEqual(result["ratios"], dict(rss_bytes=.95, peak_live=.90, peak_heap_end=.90, peak_goal=.90,
                                                elapsed_ns=1.05, after_submit_ns=1.05, pause_ms=1.10))
        self.assertTrue(result["needs_followup"])  # elapsed time slower in all five pairs
        self.assertEqual(result["status"], "inconclusive")
        self.assertEqual(result["pairs"]["trace"][0]["candidate"]["gc"]["peak_goal"], 180)
        self.assertEqual(result["pairs"]["trace"][0]["candidate"]["gc"]["process"]["peak_goal"], 200)

    def test_independent_maxima_and_unrounded_medians(self):
        for key in ("rss_bytes", "peak_goal", "peak_live", "peak_heap_end", "pause_ms",
                    "elapsed_ns", "after_submit_ns"):
            rows, plan = trial("final")
            if key == "rss_bytes":
                rows[1][key] += 1
            elif key.startswith("peak"):
                old, new = {"peak_goal": ("180 MB goal", "181 MB goal"),
                            "peak_live": ("->90 MB", "->91 MB"), "peak_heap_end": ("->180->", "->181->")}[key]
                rows[11]["gc_log"] = rows[11]["gc_log"].replace(old, new)
            else:
                for row in rows:
                    if row["variant"] == "candidate":
                        if key == "pause_ms":
                            if row["kind"] == "trace":
                                row["gc_log"] = row["gc_log"].replace("0.050+", "0.051+")
                        else:
                            row[key] += 1
            with self.subTest(key=key):
                result = bench.report(rows, plan)
                self.assertEqual(result["status"], "failed", result["failures"])
                self.assertEqual(result["failures"], [key])

    def test_require_original_records_and_valid_execution(self):
        for case in ("short", "extra", "ab", "process", "swapped", "clock", "forced", "missing",
                     "cached_only", "no_history", "no_share", "no_detach", "no_exact", "snapshot",
                     "time", "coverage", "wrong_source", "heap_sample", "polluted", "wrong_digest"):
            rows, plan = trial("final")
            r = rows[11]
            if case == "short":
                del rows[-2:]
            elif case == "extra":
                rows.extend(rows[-2:])
            elif case == "ab":
                rows[2], rows[3] = rows[3], rows[2]
            elif case == "process":
                r["process"] = rows[1]["process"]
            elif case == "swapped":
                r["binary_sha256"] = rows[1]["binary_sha256"]
            elif case == "clock":
                del r["events"]["ready"]
            elif case == "forced":
                r["gc_log"] += " (forced)"
            elif case == "missing":
                del r["gc_start"]
            elif case == "cached_only":
                r["gc"] = bench.parse_gc(r.pop("gc_log"), 1, 2)
            elif case == "no_history":
                r["last_window_copy_rows"] = 1
            elif case.startswith("no_"):
                field = {"no_share": "window_shares", "no_detach": "window_detached", "no_exact": "window_exact"}
                r["counters"][field[case]] = 0
            elif case == "snapshot":
                r["gc"] = dict(max_pause_ms=.11)
            elif case == "time":
                r["max_gap_ns"] = 500_000_001
            elif case == "coverage":
                r["coverage_ns"] = r["elapsed_ns"] * 965 // 1000 - 1
            elif case == "wrong_source":
                plan["base"] = "a" * 40
            elif case == "heap_sample":
                r["gc_end"] = r["gc_start"]
            elif case == "polluted":
                rows[0]["gc_start"] = 0
            elif case == "wrong_digest":
                r["ordered_trace_digest"] = digest("changed")
            with self.subTest(case=case):
                self.assertEqual(bench.report(rows, plan)["status"], "blocked")

    def test_tail_review_does_not_override_budget(self):
        rows, plan = trial("final")
        for row in rows:
            if row["variant"] == "candidate":
                row.update(elapsed_ns=300_000_000, coverage_ns=300_000_000)
        result = bench.report(rows, plan)
        self.assertEqual(result["status"], "diagnostic")
        self.assertFalse(result["needs_followup"])
        # The cumulative budget still passes while one pause grew by >5%.
        rows[11]["gc_log"] = rows[11]["gc_log"].replace("0.060 ms clock", "0.064 ms clock")
        result = bench.report(rows, plan)
        self.assertTrue(result["within_limits"])
        self.assertTrue(result["needs_followup"])
        self.assertIn("max_pause_ms", result["warnings"])
        self.assertEqual(result["pairs"]["trace"][0]["candidate"]["gc"]["max_pause_cycle"], 2)

    def test_candidate_can_enable_segments_only_with_hit_evidence(self):
        rows, plan = trial("final")
        plan["segments"] = True
        self.assertEqual(bench.report(rows, plan)["status"], "blocked")
        for row in rows:
            if row["variant"] == "candidate":
                row["counters"]["decode_segment_windows"] = 20
        self.assertTrue(bench.report(rows, plan)["within_limits"])


    def test_strict_tail_threshold_and_majority(self):
        for count, pause, expect in ((2, "0.063", False), (3, "0.061", True), (1, "0.064", True)):
            rows, plan = trial("final")
            for r in rows:
                if r["variant"] == "candidate":
                    r.update(elapsed_ns=300_000_000, coverage_ns=300_000_000)
                    if r["kind"] == "trace" and r["pair"] <= count:
                        r["gc_log"] = r["gc_log"].replace("0.060 ms clock", pause + " ms clock")
            with self.subTest(count=count, pause=pause):
                result = bench.report(rows, plan)
                self.assertEqual(result["needs_followup"], expect)
                if expect:
                    self.assertEqual(result["warnings"], ["max_pause_ms"])

    def test_member_integrity(self):
        for case in ("sample", "probe", "plain_gc", "raw_copy", "unmatched_trace", "changed_procs"):
            rows, plan = trial("segments")
            if case == "sample":
                del rows[1]["sampling_complete"]
            elif case == "probe":
                rows[0]["history_retained_old"] = 0
            elif case == "plain_gc":
                rows[1]["gc"] = rows[11]["gc_log"]
            elif case == "raw_copy":
                for r in rows[:10]:
                    r["counters"]["decode_moved_rows"] = 1000
            elif case == "unmatched_trace":
                rows[11]["gc_end"] = 3
                rows[11]["gc_cycles"] = 1
            elif case == "changed_procs":
                rows[11]["gc_log"] = rows[11]["gc_log"].replace("6 P", "12 P")
            with self.subTest(case=case):
                self.assertFalse(bench.report(rows, plan)["within_limits"])

if __name__ == "__main__":
    unittest.main()
