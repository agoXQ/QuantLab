import copy
import hashlib
import functools
import unittest

from replay_profile import measure
from replay_read_bench import report
from test_replay_bench import boundary
from test_replay_profile import resources

BASE = "0e16491f55694ee0b64c53e0c6fc9b7fefcc60b9"
NEW = "a"*40
PLAN = dict(profile="read-v3", base=BASE, candidate=NEW, layouts=["stock", "date"],
            concurrency=1, pairs=5, workloads={
                name: dict(input_digest="inputs", resource_digest="limits")
                for name in ("batch", "ordinary", "research")})


def digest(s):
    return hashlib.sha256(str(s).encode()).hexdigest()


@functools.lru_cache(None)
def pool(start, end):
    h = hashlib.sha256()
    for i in range(start+1, end+1):
        code = f"{i:06d}".encode()
        h.update(len(code).to_bytes(8, "big"))
        h.update(code)
    return h.hexdigest()


def instrument(row, layout):
    candidate = row["version"] == "candidate"
    row.update(profile="diagnostic", layout=layout, concurrency=1,
               elapsed_ns=300_000_000, commit=NEW if candidate else BASE,
               rss_bytes=10_500 if candidate else 10_000, gc_cycles=3,
               ordered_signal_digest=digest('signals'), ordered_trace_digest=digest('trace'),
               actual_input_digest=digest('actual'))
    row["operation_ids"] = [layout + s for s in row["operation_ids"]]
    row["process"] += layout
    p = resources()
    p["after"] = copy.deepcopy(p["before"])
    for point in p['points']:
        point['rss'].pop('2')
    c = row["counters"]
    c.update(source_scans=0, source_rows=0, source_bytes=0)
    if row["workload"] == "ordinary":
        c.update(batch_calls=880, ordinary_rows=6520000, direct_queries=880)
        if candidate:
            c.update(ordinary_streams=880, ordinary_sql=880, ordinary_projected=880,
                     ordinary_unsorted=880, ordinary_filled=880, ordinary_stream_rows=6520000,
                     ordinary_asc=110000, ordinary_desc=0, ordinary_mixed=0)
        for point in p["points"]:
            point.update(anonymous=0, anonymous_blocks=0)
    else:
        c.update(source_scans=1, source_rows=6820000, source_bytes=68200000,
                 blocks=62, compressions=62, spool_bytes=15)
        if candidate:
            batches = []
            for i in range(0, 5000, 100):
                batches.append(dict(codes=pool(i,i+100), planned=pool(i,i+100), rows=136400,
                                    canonical=1364000, bytes=1500000, begin_ns=i+1,
                                    end_ns=i+2, failed=False, to=i+100, **{"from": i}))
            row["reads"] = [dict(requested=pool(0,5000), ordered=pool(0,5000),
                                 count=5000, path="packed", start="2020-10-09", end=row["end"],
                                 version="price-test", mode="strict", complete=True, batches=batches)]
            c.update(source_sql=50, source_completed=1, metadata_queries=1,
                     source_proof_queries=1, source_codes=5000, source_field_bytes=75000000,
                     source_canonical_bytes=68200000, source_path_packed=1, stage_file_peak_bytes=15,
                     stage_file_written_bytes=15, stage_file_live_bytes=0)
    for point in p["points"]:
        point.update(temp={"base": 0})
        if candidate:
            point["cpu"] = point["cpu"]*8//10
    row.update(measure(p, row))
    if row.get("warmup"):
        instrument(row["warmup"], layout)
        row["warmup_ns"] = row["warmup"]["elapsed_ns"]


def series():
    rows = []
    for layout in PLAN["layouts"]:
        for row in boundary():
            if row["workload"] != "v2":
                instrument(row, layout)
                rows.append(row)
    return rows


class IncrementalTests(unittest.TestCase):
    def test_budget(self):
        rows = series()
        r = report(rows, PLAN)
        self.assertTrue(r["within_limits"], r["failures"])
        self.assertFalse(r["passed"])
        self.assertEqual(12, len(r["groups"]))
        self.assertEqual(6 * 24_000_000, r["groups"]["stock/ordinary/warm"]["candidate"]["db_cpu_ns"])
        rows[1]["rss_bytes"] += 1
        self.assertIn("stock/ordinary/cold: rss_bytes", report(rows, PLAN)["failures"])

    def test_invalid(self):
        for name in ("commit", "read_profile", "gc_cycles", "layout", "db_events", "concurrency"):
            rows = series()
            del rows[1][name]
            with self.subTest(missing=name):
                self.assertFalse(report(rows, PLAN)["within_limits"])
        rows = series()
        for wrong in (dict(base="b"*40), dict(pairs=4), dict(candidate=BASE), dict(layouts=["stock"])):
            with self.subTest(plan=wrong):
                self.assertFalse(report(rows, PLAN | wrong)["within_limits"])
        self.assertFalse(report(rows[:-2], PLAN)["within_limits"])
        rows[10].pop("warmup")
        rows[10]["warmup_ns"] = 0
        self.assertFalse(report(rows, PLAN)["within_limits"])

    def test_changed_inputs(self):
        for bad in [dict(from_=1), dict(codes=digest(100)), dict(rows=1), dict(failed=True)]:
            rows = series()
            if "from_" in bad:
                bad["from"] = bad.pop("from_")
            rows[21]["reads"][0]["batches"][0].update(bad)
            with self.subTest(change=bad):
                self.assertFalse(report(rows, PLAN)["within_limits"])
        rows = series()
        rows[1]["counters"]["ordinary_unsorted"] -= 1
        self.assertFalse(report(rows, PLAN)["within_limits"])

    def test_resources(self):
        rows = series()
        s = rows[1]
        p = s["read_profile"]
        p["after"]["input"][1] += 1
        p["after"]["input"][0] += 1
        s.update(measure(p, s))
        self.assertIn("stock/ordinary/cold: temp_written_bytes", report(rows, PLAN)["failures"])
        rows = series()
        for s in rows[21:30]:
            if s["version"] == "candidate":
                p = s["read_profile"]
                for point in p["points"]:
                    point["cpu"] = point["cpu"] * 124 // 100
                s.update(measure(p, s))
        result = report(rows, PLAN)
        self.assertFalse(result["within_limits"])
        self.assertEqual(result["status"], "inconclusive")

    def test_trace_required_on_both_versions_and_preload(self):
        for name in ("actual_input_digest", "ordered_signal_digest", "ordered_trace_digest"):
            rows = series()
            for sample in [rows[0], rows[1], rows[10]["warmup"]]:
                sample.pop(name)
            with self.subTest(missing=name):
                self.assertFalse(report(rows, PLAN)["within_limits"])
            rows = series()
            for row in rows:
                row.pop(name, None)
                if row.get("warmup"):
                    row["warmup"].pop(name, None)
            with self.subTest(no_trace=name):
                self.assertFalse(report(rows, PLAN)["within_limits"])
        rows = series()
        rows[10]["warmup"]["actual_input_digest"] = digest("changed")
        self.assertFalse(report(rows, PLAN)["within_limits"])

    def test_concurrency_must_match_worker_measurements(self):
        rows = series()
        for row in rows:
            row["concurrency"] = 2
            if row.get("warmup"):
                row["warmup"]["concurrency"] = 2
        concurrent = PLAN | dict(concurrency=2)
        self.assertFalse(report(rows, concurrent)["within_limits"])
        for row in rows:
            for r in [row] + ([row["warmup"]] if row.get("warmup") else []):
                for p in r["read_profile"]["points"]:
                    p["rss"]["2"] = 10
                r.update(measure(r["read_profile"], r))
        self.assertTrue(report(rows, concurrent)["within_limits"])

    def test_reconstruct_pool_instead_of_trusting_tags(self):
        for field in ("ordered", "requested"):
            rows = series()
            rows[21]["reads"][0][field] = digest("wrong")
            with self.subTest(field=field):
                self.assertFalse(report(rows, PLAN)["within_limits"])
        rows = series()
        a, b = rows[21]["reads"][0]["batches"][:2]
        for k in ("codes", "planned"):
            a[k], b[k] = b[k], a[k]
        self.assertFalse(report(rows, PLAN)["within_limits"])
        rows = series()
        a, b = rows[21]["reads"][0]["batches"][:2]
        a["rows"] += 100
        b["rows"] -= 100
        self.assertFalse(report(rows, PLAN)["within_limits"])
        rows = series()
        rows[1]["counters"].update(direct_queries=0, empty_queries=880)
        self.assertFalse(report(rows, PLAN)["within_limits"])

class WindowIncrement(unittest.TestCase):
    def setUp(self):
        self.rows = series()
        self.plan = PLAN | dict(window_v4={"segments": True},
                                files={side: digest(side) for side in ("base", "candidate")})
        for row in self.rows:
            for r in [row] + ([row["warmup"]] if "warmup" in row else []):
                r.update(binary_sha256=digest(r["version"]), input_kind="synthetic",
                         raw_trial=False, without="")
                if r["version"] == "candidate" and r["workload"] != "ordinary":
                    n = r["reports"]
                    r["counters"].update(windows=22*n, window_detached=21*n, window_exact=105000*n,
                                         window_shares=109978*n, decode_materialized_rows=6820000*n,
                                         used=6820000*n, decode_segment_windows=21*n)

    def test_locked_worker_and_paths(self):
        self.assertTrue(report(self.rows, self.plan)["within_limits"])
        for key, wrong in (("base", "0fc5aa01d210d270466836cd9bd6fdb26d9ed660"),
                           ("window_v4", {}), ("window_v4", {"segments": False})):
            with self.subTest(key=key):
                self.assertFalse(report(self.rows, self.plan | {key: wrong})["within_limits"])
        single = next(r for r in self.rows if r["version"] == "candidate" and r["workload"] == "research" and "warmup" in r)
        for key, value in (("without", "share"), ("raw_trial", True), ("input_kind", "historical")):
            with self.subTest(key=key):
                saved = single["warmup"][key]
                single["warmup"][key] = value
                self.assertFalse(report(self.rows, self.plan)["within_limits"])
                single["warmup"][key] = saved
        for key in ("window_shares", "window_detached", "decode_materialized_rows", "window_exact"):
            with self.subTest(key=key):
                old = single["warmup"]["counters"].pop(key)
                self.assertFalse(report(self.rows, self.plan)["within_limits"])
                single["warmup"]["counters"][key] = old
        for r in self.rows:
            if r["version"] == "candidate":
                r["binary_sha256"]=digest("unreviewed")
                if "warmup" in r:
                    r["warmup"]["binary_sha256"]=r["binary_sha256"]
        self.assertFalse(report(self.rows, self.plan)["within_limits"])

    def test_broken_increment(self):
        for error in ("layout", "miss", "late", "cpu", "spool"):
            rows = copy.deepcopy(self.rows)
            with self.subTest(error=error):
                if error == "layout":
                    rows[0]["layout"] = "date"
                elif error == "miss":
                    next(r for r in rows if "warmup" in r).pop("warmup")
                elif error == "late":
                    rows[0]["read_profile"]["points"][1]["ns"] += 600_000_000
                else:
                    for row in rows:
                        if row["version"] != "candidate" or row["workload"] != "research" or row["state"] != "cold":
                            continue
                        if error == "cpu":
                            p = row["read_profile"]
                            for point in p["points"]:
                                point["cpu"] *= 2
                            row.update(measure(p, row))
                        else:
                            row["counters"]["spool_bytes"] *= 2
                            row["counters"]["stage_file_written_bytes"] *= 2
                result = report(rows, self.plan)
                self.assertFalse(result["within_limits"])
                if error in ("cpu", "spool"):
                    self.assertIn("stock/research/cold: " + ("db_cpu_ns" if error == "cpu" else "app_written_bytes"),
                                  result["failures"])
