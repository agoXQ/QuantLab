import unittest
from replay_bench import validate_sample, pairs, report

def sample():
    return dict(version='base', workload='batch', state='cold', pair=1,
                input_digest='inputs', output_digest='outputs', process='one', resource_digest='limits',
                elapsed_ns=100, reports=5, submitted=5, operation_ids=list(range(1,6)),
                ok=True, rss_bytes=40, allocated_bytes=50, stages=dict(
                preload=10, preparation=60, queue=2, load=2, verify=2,
                evaluate=3, match=2, persist=3, readable=1),
                counters=dict(source_scans=5, source_rows=50, source_bytes=100, blocks=5,
                converted_bars=5, ma_points=5, raw_retained=0, persisted_bytes=9, spool_bytes=0),
                workload_size=5000, start='2021-01-01', end='2025-12-31',
                failures=[], duplicate_charges=0)

class Samples(unittest.TestCase):
    def test_reject_shortcuts(self):
        for change in [dict(elapsed_ns=5),dict(reports=0),dict(ok=False),dict(counters={}),
                       dict(stages={'preparation':60}),dict(rss_bytes=0)]:
            with self.subTest(change=change),self.assertRaises(ValueError):
                validate_sample(sample() | change)
        validate_sample(sample())


BASE = "62e483567c827f692e1efad228fa04eff9852fad"
PREVIOUS = "e090262dc3035d9fc0b030566d92f60dcd1b5fbb"
# Unversioned manifests are retained for the archived v2 candidate only.
NEW = "0e16491f55694ee0b64c53e0c6fc9b7fefcc60b9"


def plan():
    return dict(profile="acceptance", base=BASE, candidate=NEW, workloads={
        name: dict(input_kind="v2_fixture" if name == "v2" else "historical",
                   input_digest="inputs", resource_digest="limits", observer_digest="minimal",
                   initial_state_digest={"cold": "clean", "warm": "prepared"},
                   pairs={"cold": 5, "warm": 5},
                   base=dict(binary_sha256="base", artifact_manifest_digest="base"),
                   candidate=dict(binary_sha256="candidate", artifact_manifest_digest="candidate"))
        for name in ("ordinary", "batch", "research", "v2")
    })


def accept(data):
    return report(data, manifest=plan())


def series(workload='batch'):
    rows = []
    for state in ('cold', 'warm'):
        for pair in range(1, 6):
            for order, version in enumerate(('base', 'candidate')[::1 if pair%2 else -1], 1):
                tag = f"{workload}-{state}-{version}"
                row = sample() | dict(workload=workload, state=state, pair=pair, order=order,
                                      version=version, profile="acceptance", binary_sha256=version,
                                      process=tag if state=='warm' else f"{tag}-{pair}")
                n = 5 if workload=='batch' else 1
                row.update(reports=n, submitted=n, operation_ids=[f'{tag}-{pair}-{i}' for i in range(n)])
                if workload=='v2':
                    row.update(workload_size=3000,start="2024-01-01",end="2024-04-29")
                    row["stages"].update(preload=0, preparation=0)
                if version=="candidate":
                    row["counters"].update(source_scans=1,converted_bars=0,ma_points=2)
                row.update(planned_pairs=5, sampling_complete=True, resources="fixed cpu, memory and poll interval",
                           commit=BASE if version=="base" else NEW, ordered_signal_digest="signals",
                           initial_state_digest="clean" if state=="cold" else "prepared",
                           observer_ns=1, observer_digest="minimal",
                           input_kind="v2_fixture" if workload=="v2" else "historical",
                           ordered_trace_digest="trace", storage=dict(before=0, completed=9, after=1),
                           first_difference=None, oom=False, timed_out=False,
                           peak_by_service={"engine": 40} if workload == "v2" else
                           {"engine": 35, "mcp": 5}, artifact_manifest_digest=version)
                if workload != "v2":
                    row.update(db_peak_bytes=30, db_cpu_ns=4, temp_peak_bytes=0)
                if workload in ("batch", "research") and version == "candidate":
                    row["counters"].update(cache_peak_bytes=5, cache_process_peak_bytes=6, cache_live_bytes=0)
                rows.append(row)
    return rows


class Pairs(unittest.TestCase):
    def test_requires_complete_matched_runs(self):
        for change in ({"pair": 2}, {"workload_size": 16}, {"order": 2},
                       {"input_digest":"other"}, {"output_digest":"off by one"},
                       {"profile":"diagnostic"},{"resource_digest":"extra workers"},
                       {"submitted":4,"reports":4}, {"operation_ids": ["same"]*5}):
            rows = series()
            rows[0].update(change)
            with self.subTest(change=change), self.assertRaises(ValueError):
                pairs(rows, ["batch"])
        rows = series()
        for invalid in (rows[:-2],rows[:-1],rows+rows[:1]):
            with self.assertRaises(ValueError):
                pairs(invalid, ["batch"])
        pairs(rows, ["batch"])



def boundary():
    data = []
    for name in ('ordinary','research','batch','v2'):
        for row in series(name):
            if row["version"] == "candidate":
                row.update(rss_bytes=42, elapsed_ns=70 if name=="v2" else 105)
                row["stages"]["preparation"] = 39 if name == "batch" else row["stages"]["preparation"]
            if row["state"] == "warm" and row["pair"] == 1:
                row["warmup"] = row | dict(pair=0, counters=dict(row["counters"]),
                                          operation_ids=["pre-" + k for k in row["operation_ids"]])
                row["warmup_ns"] = row["elapsed_ns"]
            data.append(row)
    return data


class Budget(unittest.TestCase):
    def test_percentages_inclusive(self):
        self.assertTrue(accept(boundary())["passed"])
        for name, metric in (("v2","elapsed_ns"), ("batch","preparation"),
                             ("ordinary","elapsed_ns"), ("research","elapsed_ns")):
            data = boundary()
            for row in data:
                if row["workload"] == name and row["version"] == "candidate":
                    (row["stages"] if metric == "preparation" else row)[metric] += 1
            with self.subTest(name=name):
                self.assertFalse(accept(data)["passed"])

    def test_single_outlier_and_missing_evidence(self):
        for change in (dict(rss_bytes=43), dict(duplicate_charges=1), dict(failures=["OOM"]),
                       dict(failures=["timeout"]), dict(reports=0), dict(output_digest="diff"),
                       dict(allocated_bytes=0), dict(stages={}), dict(counters={}), dict(ok=False)):
            data = boundary()
            data[1].update(change)
            with self.subTest(change=change):
                self.assertFalse(accept(data)["passed"])
        for key in ("raw_retained","source_scans"):
            data = boundary()
            data[41]["counters"][key] += 1
            with self.subTest(key=key):
                self.assertFalse(accept(data)["passed"])
        self.assertFalse(accept(boundary()[1:])["passed"])
        self.assertFalse(accept([])["passed"])

    def test_diagnostic_cannot_approve(self):
        data = [s | {"profile":"diagnostic"} for s in boundary()]
        self.assertFalse(report(data, diagnostic=True)["passed"])
        self.assertTrue(report(data, diagnostic=True)["within_limits"])
        self.assertFalse(accept(data)["passed"])

    def test_refuse_incomplete_resource_and_result_manifest(self):
        for change in (dict(resources=""), dict(commit=""), dict(ordered_trace_digest=""),
                       dict(storage={}), dict(first_difference="order[17]"), dict(oom=True),
                       dict(timed_out=True), dict(peak_by_service={}), dict(artifact_manifest_digest="")):
            data = boundary()
            data[0].update(change)
            with self.subTest(change=change):
                self.assertFalse(accept(data)["passed"])
        data = boundary()
        data[11]["warmup_ns"] = 12
        self.assertFalse(accept(data)["passed"])
        data = boundary()
        data[20]["stages"]["readable"] = 0
        self.assertFalse(accept(data)["passed"])


class Sampling(unittest.TestCase):
    def test_group_max_and_simultaneous_peaks(self):
        rows = boundary()
        for row in rows:
            if row["workload"] != "ordinary":
                continue
            row.update(rss_bytes=10000, peak_by_service={"engine": 8000, "mcp": 2500})
        rows[1].update(rss_bytes=10621, peak_by_service={"engine": 9000, "mcp": 2500})
        rows[3].update(peak_by_service={"engine": 7000, "mcp": 3500})
        result = accept(rows)
        self.assertFalse(result["passed"])
        group = result["groups"]["ordinary/cold"]
        self.assertEqual(group["violations"], ["rss_bytes"])
        self.assertEqual(group["ratios"]["rss_bytes"], 1.0621)
        self.assertEqual(group["base"]["rss_bytes"], 10000)
        self.assertEqual(group["base"].get("peak_by_service"), {"engine": 8000, "mcp": 3500})
        rows[1]["rss_bytes"] = 10500
        self.assertTrue(accept(rows)["passed"])
        rows[1]["rss_bytes"] += 1
        self.assertFalse(accept(rows)["passed"])

    def test_missing_samples_and_mixed_conditions(self):
        for change in (dict(sampling_complete=False), dict(planned_pairs=6), dict(state="warm"),
                       dict(oom=True), dict(timed_out=True), dict(rss_bytes=0), dict(reports=0),
                       dict(output_digest="different"), dict(peak_by_service={"engine": 25})):
            rows = boundary()
            rows[41].update(change)
            with self.subTest(change=change):
                self.assertFalse(accept(rows)["passed"])
        rows = boundary()
        for r in rows:
            r["planned_pairs"] = 6  # Both sides silently omitted an entire final pair.
        self.assertFalse(accept(rows)["passed"])

    def test_preserve_slow_sample_and_refuse_failed_diagnostic(self):
        rows = boundary()
        rows[1]["elapsed_ns"] = 1000
        out = accept(rows)["groups"]["ordinary/cold"]["candidate"]
        self.assertEqual(out["total_ns"], 1420)
        self.assertEqual(out.get("max_elapsed_ns"), 1000)
        for key in ("oom", "timed_out"):
            data = [s | {"profile": "diagnostic"} for s in boundary()]
            data[0][key] = True
            with self.subTest(key=key):
                self.assertFalse(report(data, diagnostic=True)["within_limits"])


def window(h=0):
    row = sample() | dict(profile="diagnostic", version="candidate", binary_sha256="candidate")
    row["counters"].update(
        source_scans=1, source_rows=6820000, blocks=62, windows=110, index_rows=34100000,
        batch_preflights=1, compressions=62, verify_reads=620, used=34100000,
        block_misses=62, publish_reads=310, pre_reads=310, post_reads=310, load_reads=415-h, hit_reads=h, hit_bytes=h*32,
        publish_bytes=9920, pre_bytes=9920, post_bytes=9920, load_bytes=100000,
        block_reads=1345, block_read_bytes=129760+h*32, payload_reads=415-h, digest_reads=930+h,
        carry_hits=h, decodes=415-h, cache_peak_bytes=8192 if h else 0,
        cache_process_peak_bytes=8192 if h else 0, cache_live_bytes=0)
    return row


class Windows(unittest.TestCase):
    def test_conserve_work_for_variable_budget(self):
        from replay_bench import validate_window_counters
        for h in (0, 1, 60, 105):
            validate_window_counters(window(h))
        validate_window_counters(window(0), reuse=False)
        incomplete = window(0)
        del incomplete["counters"]["carry_hits"]
        with self.subTest(reason="missing H"), self.assertRaises(ValueError):
            validate_window_counters(incomplete)
        with self.subTest(mode="zero budget"), self.assertRaises(ValueError):
            validate_window_counters(window(1), reuse=False)
        for key, bad in (("carry_hits", 1), ("block_misses", 61), ("decodes", 415),
                         ("digest_reads", 931), ("payload_reads", 414), ("block_read_bytes", 1),
                         ("windows", 22), ("index_rows", 66125000), ("pre_reads", 300),
                         ("publish_bytes", 310), ("cache_live_bytes", 1),
                         ("cache_peak_bytes", 8388609), ("cache_process_peak_bytes", 12582913),
                         ("cache_rejections", -1), ("raw_retained", 5)):
            row = window(10)
            row["counters"][key] = bad
            with self.subTest(key=key), self.assertRaises(ValueError):
                validate_window_counters(row)
        with self.assertRaises(ValueError):
            validate_window_counters(window(106))

    def test_ordinary_is_not_research(self):
        from replay_bench import validate_window_counters
        row = series("ordinary")[1] | dict(profile="diagnostic")
        row["counters"].update(source_scans=0, blocks=0, batch_calls=880, direct_queries=880,
                               ordinary_rows=6520000)
        validate_window_counters(row)
        for field in ("direct_queries", "batch_calls", "ordinary_rows", "decodes"):
            bad = row["counters"].copy()
            bad[field] = bad.get(field, 0) + 1
            with self.subTest(field=field), self.assertRaises(ValueError):
                validate_window_counters(row | {"counters": bad})

    def test_record_cache_peaks_and_rejections(self):
        from replay_bench import summarize
        rows = [window(1), window(3)]
        rows[0]["counters"].update(cache_rejections=4)
        rows[1]["counters"].update(cache_rejections=6, cache_peak_bytes=16384,
                                    cache_process_peak_bytes=25000)
        stats = summarize(rows)
        self.assertEqual(stats.get("cache_peak_bytes"), 16384)
        self.assertEqual(stats.get("cache_process_peak_bytes"), 25000)
        self.assertEqual(stats.get("cache_rejections"), 10)
        self.assertEqual(stats["counters"]["cache_peak_bytes"], 16384)

    def test_rejections_and_spare_high_water(self):
        from replay_bench import summarize, validate_window_counters
        row = window(40)
        row["counters"].update(cache_rejections=65, cache_reject_save=60, cache_reject_start=5,
                               cache_spare_peak_bytes=2097152, cache_process_peak_bytes=2097152)
        validate_window_counters(row)
        for key, value in (("cache_reject_save", 61), ("cache_spare_peak_bytes", 2097153),
                           ("batch_preflights", 5), ("used", 66125000), ("verify_reads", 310)):
            with self.subTest(key=key), self.assertRaises(ValueError):
                validate_window_counters(row | {"counters": row["counters"] | {key: value}})
        group = summarize([row, row])
        self.assertEqual(group.get("cache_reject_start"), 10)
        self.assertEqual(group.get("cache_reject_save"), 120)
        self.assertIsNone(group["db_peak_bytes"])  # no database sampler in this worker
        self.assertIsNone(group["db_cpu_ns"])

    def test_ordinary_rejects_cross_group_reads(self):
        from replay_bench import validate_window_counters
        row = series("ordinary")[1] | dict(profile="diagnostic")
        row["counters"].update(source_scans=0, blocks=0, batch_calls=880, direct_queries=880,
                               ordinary_rows=6520000, digest_reads=62)
        with self.assertRaises(ValueError):
            validate_window_counters(row)


class Formal(unittest.TestCase):
    def test_reject_unsealed_synthetic_or_incomplete_evidence(self):
        self.assertFalse(report(boundary())["passed"])
        for change in (dict(commit=PREVIOUS), dict(input_kind="synthetic"),
                       dict(ordered_signal_digest=""), dict(ordered_signal_digest="changed"),
                       dict(initial_state_digest="dirty"), dict(observer_digest="profiling"),
                       dict(observer_ns=-1), dict(binary_sha256="diagnostic")):
            rows = boundary()
            for r in rows:
                if r["workload"] == "batch" and r["version"] == "candidate":
                    r.update(change)
            with self.subTest(change=change):
                self.assertFalse(accept(rows)["passed"])

    def test_manifest_comparison_and_missing_pairs(self):
        for field, value in (("profile", "incremental"), ("candidate", BASE),
                             ("candidate", PREVIOUS), ("base", PREVIOUS)):
            with self.subTest(field=field):
                self.assertFalse(report(boundary(), manifest=plan() | {field: value})["passed"])
        m = plan()
        m["workloads"]["research"]["pairs"]["warm"] = 6
        self.assertFalse(report(boundary(), manifest=m)["passed"])
        m = plan()
        m["workloads"]["research"]["candidate"]["binary_sha256"] = "diagnostic"
        self.assertFalse(report(boundary(), manifest=m)["passed"])

    def test_incremental_can_never_grant_acceptance(self):
        base, candidate = series()[0:2]
        base.update(profile="diagnostic", commit=PREVIOUS, planned_pairs=1)
        candidate.update(planned_pairs=1)
        base["counters"].update(source_scans=1, source_rows=6820000, blocks=62, block_reads=1345,
                                batch_preflights=1, compressions=62)
        candidate.update(window(25) | dict(order=2, process="new", operation_ids=candidate["operation_ids"]))
        outcome = report([base, candidate], incremental=True)
        self.assertTrue(outcome["within_limits"])
        self.assertFalse(outcome["passed"])
        self.assertEqual(outcome["profile"], "incremental")
        self.assertEqual(outcome["groups"]["batch/cold"]["candidate"]["counters"]["carry_hits"], 25)
        self.assertFalse(accept([base, candidate])["passed"])
        for name, value in (("commit", BASE), ("output_digest", "bad"), ("pair", 2), ("planned_pairs", 2)):
            bad = base | {name: value}
            with self.subTest(name=name):
                self.assertFalse(report([bad, candidate], incremental=True)["within_limits"])
        bad_base = base | {"counters": base["counters"] | {"source_rows": 12345}}
        self.assertFalse(report([bad_base, candidate], incremental=True)["within_limits"])
        candidate.update(window_options={"decode": False})
        self.assertTrue(report([base, candidate], incremental=True)["within_limits"])
        candidate["counters"].update(cache_spare_peak_bytes=1)
        self.assertFalse(report([base, candidate], incremental=True)["within_limits"])
        del candidate["counters"]["cache_spare_peak_bytes"]
        candidate["rss_bytes"] = 43
        self.assertFalse(report([base, candidate], incremental=True)["within_limits"])

    def test_formal_evidence_must_include_resource_and_warmup_costs(self):
        for key in ("db_peak_bytes", "db_cpu_ns", "temp_peak_bytes"):
            rows = boundary()
            del rows[0][key]
            with self.subTest(key=key):
                self.assertFalse(accept(rows)["passed"])
        rows = boundary()
        rows[10]["warmup"]["state"] = "cold"
        with self.subTest(reason="mixed warmup"):
            self.assertFalse(accept(rows)["passed"])
        rows = boundary()
        del rows[10]["warmup"]
        rows[10]["warmup_ns"] = 0
        self.assertFalse(accept(rows)["passed"])
        rows = boundary()
        rows[51]["warmup"]["counters"]["cache_live_bytes"] = 1
        self.assertFalse(accept(rows)["passed"])

    def test_cannot_skip_manifest_evidence_when_iterating(self):
        rows = boundary()
        rows[0]["initial_state_digest"] = "uncontrolled"
        self.assertFalse(accept(iter(rows))["passed"])
        self.assertEqual(report(boundary()).get("status"), "blocked")

    def test_single_component_ablation(self):
        row = window(0)
        row["counters"].update(payload_reads=1345, digest_reads=0, index_rows=66125000,
                               publish_bytes=30000, pre_bytes=30000, post_bytes=30000,
                               block_read_bytes=190000)
        from replay_bench import validate_window_counters
        validate_window_counters(row, current_index=False, reuse=False, server_hash=False)
        with self.assertRaises(ValueError):
            validate_window_counters(row)
