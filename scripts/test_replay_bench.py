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
                row.update(resources="fixed cpu, memory and poll interval", commit=version,
                           ordered_trace_digest="trace", storage=dict(before=0, completed=9, after=1),
                           first_difference=None, oom=False, timed_out=False,
                           peak_by_service={"engine": 40} if workload == "v2" else
                           {"engine": 35, "mcp": 5}, artifact_manifest_digest=version)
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
            data.append(row)
    return data


class Budget(unittest.TestCase):
    def test_percentages_inclusive(self):
        self.assertTrue(report(boundary())["passed"])
        for name, metric in (("v2","elapsed_ns"), ("batch","preparation"),
                             ("ordinary","elapsed_ns"), ("research","elapsed_ns")):
            data = boundary()
            for row in data:
                if row["workload"] == name and row["version"] == "candidate":
                    (row["stages"] if metric == "preparation" else row)[metric] += 1
            with self.subTest(name=name):
                self.assertFalse(report(data)["passed"])

    def test_single_outlier_and_missing_evidence(self):
        for change in (dict(rss_bytes=43), dict(duplicate_charges=1), dict(failures=["OOM"]),
                       dict(failures=["timeout"]), dict(reports=0), dict(output_digest="diff"),
                       dict(allocated_bytes=0), dict(stages={}), dict(counters={}), dict(ok=False)):
            data = boundary()
            data[1].update(change)
            with self.subTest(change=change):
                self.assertFalse(report(data)["passed"])
        for key in ("raw_retained","source_scans"):
            data = boundary()
            data[41]["counters"][key] += 1
            with self.subTest(key=key):
                self.assertFalse(report(data)["passed"])
        self.assertFalse(report(boundary()[1:])["passed"])
        self.assertFalse(report([])["passed"])

    def test_diagnostic_cannot_approve(self):
        data = [s | {"profile":"diagnostic"} for s in boundary()]
        self.assertFalse(report(data, diagnostic=True)["passed"])
        self.assertTrue(report(data, diagnostic=True)["within_limits"])
        self.assertFalse(report(data)["passed"])

    def test_refuse_incomplete_resource_and_result_manifest(self):
        for change in (dict(resources=""), dict(commit=""), dict(ordered_trace_digest=""),
                       dict(storage={}), dict(first_difference="order[17]"), dict(oom=True),
                       dict(timed_out=True), dict(peak_by_service={}), dict(artifact_manifest_digest="")):
            data = boundary()
            data[0].update(change)
            with self.subTest(change=change):
                self.assertFalse(report(data)["passed"])
        data = boundary()
        data[11]["warmup_ns"] = 12
        self.assertFalse(report(data)["passed"])
        data = boundary()
        data[20]["stages"]["readable"] = 0
        self.assertFalse(report(data)["passed"])
