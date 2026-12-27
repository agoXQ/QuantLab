"""Offline history protocol. Generated counters only, no market database."""
import copy
import hashlib
import json
import unittest
from contextlib import redirect_stdout
from io import StringIO
from unittest.mock import patch

import replay_bench
import replay_history
from replay_profile import measure
from test_replay_bench import boundary, plan
from test_replay_profile import resources


HISTORICAL = "0e16491f55694ee0b64c53e0c6fc9b7fefcc60b9"
CANDIDATE = "b" * 40
PROTOCOL = "read-history-v3"


def digest(name):
    return hashlib.sha256(str(name).encode()).hexdigest()


def reading():
    batches = []
    for i in range(0, 5166, 91):
        j = min(5166, i + 91)
        rows = 1000 * (j - i) if i else 0  # first segment has no bars
        batches.append({"from": i, "to": j, "codes": digest(i), "planned": digest(i),
                        "rows": rows, "bytes": rows*20 + 6*(j-i), "canonical": rows*20,
                        "begin_ns": i+1, "end_ns": i+2, "failed": False})
    return dict(requested=digest("pool"), ordered=digest("ordered"), start="2020-10-09",
                end="2025-12-31", mode="strict", version="history", batches=batches,
                count=5166, path="packed", complete=True)


def fixture(formal=True):
    profile = "acceptance" if formal else "diagnostic"
    export = dict(commit=CANDIDATE, generation=1, tree="c"*40, digest=digest("reviewed"))
    exports = dict(test=export | dict(path="/test-9", run=9),
                   build=export | dict(path="/build-10", run=10))
    cfg = plan() | dict(profile=profile, protocol=PROTOCOL, candidate=CANDIDATE, exports=exports)
    if not formal:
        cfg["base"] = HISTORICAL
        cfg["workloads"].pop("v2")
    for w, spec in cfg["workloads"].items():
        for k in ("input_digest", "resource_digest", "observer_digest"):
            spec[k] = digest(k)
        for v in replay_bench.VERSIONS:
            spec[v] = dict(binary_sha256=digest(v), artifact_manifest_digest=digest("manifest"+v))
        if w == "v2":
            continue
        spec.update(workload_size=5166, actual_input_digest=digest("actual"))
        if w == "ordinary":
            spec["daily"] = dict(windows=21, rows=5664134, empty_queries=2)
        else:
            source = reading()
            spec["pool"] = {k:source[k] for k in ("requested", "ordered", "mode", "start", "end", "version")}
            spec["pool"]["batches"] = [[b[k] for k in ("from","to","codes","rows")] for b in source["batches"]]

    def fill(row):
        w, v = row["workload"], row["version"]
        spec = cfg["workloads"][w]
        row.update(profile=profile, protocol=PROTOCOL, commit=cfg[v], **spec[v])
        row.update(ordered_signal_digest=digest("signals"), ordered_trace_digest=digest("trace"))
        row.update({k:spec[k] for k in ("input_digest", "resource_digest", "observer_digest")})
        if v == "candidate":
            row.update(test_run=9, candidate_digest=export["digest"])
        if w != "v2":
            row.update(workload_size=5166, gc_cycles=12, actual_input_digest=spec["actual_input_digest"])
            c = row["counters"]
            if w == "ordinary":
                c.update(source_scans=0, source_rows=0, source_bytes=0, ordinary_rows=5664134,
                         batch_calls=861, direct_queries=859, empty_queries=2)
                if v == "candidate":
                    c.update(ordinary_streams=861, ordinary_sql=861, ordinary_unsorted=861,
                             ordinary_projected=861, ordinary_filled=861, ordinary_stream_rows=5664134)
            elif v == "candidate":
                s = reading()
                row["reads"] = [s]
                c.update(source_completed=1, source_codes=5166, source_sql=len(s["batches"]),
                         source_path_packed=1, source_proof_queries=1, metadata_queries=1,
                         source_rows=5075000, source_bytes=101500000, source_canonical_bytes=101500000,
                         source_field_bytes=101530996, stage_file_live_bytes=0, spool_bytes=15,
                         stage_file_peak_bytes=15, stage_file_written_bytes=15)
            else:
                c["spool_bytes"] = 15
            if not formal:
                profile_data = resources()
                profile_data["after"] = copy.deepcopy(profile_data["before"])
                row.update(elapsed_ns=300_000_000, concurrency=1, layout="historical")
                for p in profile_data["points"]:
                    p["rss"].pop("2")
                    p["temp"] = {"base": 0}
                    if w == "ordinary":
                        p.update(anonymous=0, anonymous_blocks=0)
                    if v == "candidate":
                        p["cpu"] = p["cpu"]*8//10
                row.update(measure(profile_data, row))
        if row.get("warmup"):
            fill(row["warmup"])
            row["warmup_ns"] = row["warmup"]["elapsed_ns"]

    rows = [r for r in boundary() if r["workload"] in cfg["workloads"]]
    for r in rows:
        fill(r)
    return rows, cfg


class HistoryProtocol(unittest.TestCase):
    def test_separate_modes(self):
        rows, cfg = fixture()
        out = replay_bench.report(rows, manifest=cfg)
        self.assertTrue(out["passed"], out["failures"])
        self.assertEqual(len(out["groups"]), 8)
        self.assertFalse(replay_history.report(rows, cfg)["within_limits"])
        samples, diagnostic = fixture(False)
        trial = replay_history.report(samples, diagnostic)
        self.assertTrue(trial["within_limits"], trial["failures"])
        self.assertEqual(len(trial["groups"]), 6)
        self.assertFalse(trial["passed"])
        self.assertFalse(replay_bench.report(samples, manifest=diagnostic)["passed"])
        self.assertFalse(replay_history.report(samples[:-2], diagnostic)["within_limits"])

    def test_no_protocol_downgrade(self):
        rows, cfg = fixture()
        cfg.pop("protocol")
        for row in rows:
            row.pop("protocol")
            if row.get("warmup"):
                row["warmup"].pop("protocol")
        self.assertFalse(replay_bench.report(rows, manifest=cfg)["passed"])
        rows, cfg = fixture()
        cfg["candidate"] = HISTORICAL
        for r in rows:
            if r["version"] == "candidate":
                r["commit"] = HISTORICAL
                if r.get("warmup"):
                    r["warmup"]["commit"] = HISTORICAL
        self.assertFalse(replay_bench.report(rows, manifest=cfg)["passed"])

    def test_commit_and_exports(self):
        for key, value in (("commit", HISTORICAL), ("run",9), ("path","/test-9"),
                           ("path","/test-9/nested"), ("tree","a"*40), ("digest",digest("wrong"))):
            rows, cfg = fixture()
            cfg["exports"]["build"][key] = value
            with self.subTest(key=key):
                self.assertFalse(replay_bench.report(rows, manifest=cfg)["passed"])
        rows, cfg = fixture()
        rows[11]["warmup"]["test_run"] = 8
        self.assertFalse(replay_bench.report(rows, manifest=cfg)["passed"])

    def test_missing_or_mislabeled_evidence(self):
        for name in ("protocol", "actual_input_digest", "ordered_signal_digest", "reads",
                     "test_run", "candidate_digest"):
            rows, cfg = fixture()
            rows[21].pop(name)
            with self.subTest(missing=name):
                self.assertFalse(replay_bench.report(rows, manifest=cfg)["passed"])
        rows, cfg = fixture()
        cfg["workloads"]["ordinary"]["input_kind"] = "synthetic"
        self.assertFalse(replay_bench.report(rows, manifest=cfg)["passed"])
        rows, cfg = fixture()
        rows[21]["reads"][0]["batches"].pop()
        self.assertFalse(replay_bench.report(rows, manifest=cfg)["passed"])
        rows, cfg = fixture()
        rows[21]["reads"][0]["batches"][0].update(codes=digest("forged"), planned=digest("forged"))
        self.assertFalse(replay_bench.report(rows, manifest=cfg)["passed"])

    def test_disable_wrong_counts_and_wrong_baseline(self):
        for field in ("ordinary_projected", "ordinary_unsorted", "ordinary_filled", "direct_queries"):
            rows, cfg = fixture()
            rows[1]["counters"][field] = 0
            with self.subTest(field=field):
                self.assertFalse(replay_bench.report(rows, manifest=cfg)["passed"])
        rows, cfg = fixture()
        cfg["base"] = HISTORICAL
        self.assertFalse(replay_bench.report(rows, manifest=cfg)["passed"])
        rows, cfg = fixture(False)
        cfg["workloads"]["batch"]["pool"]["batches"].pop()
        self.assertFalse(replay_history.report(rows, cfg)["within_limits"])

    def test_formal_limits_unchanged(self):
        for work, field in [("batch","preparation"), ("v2","elapsed_ns"),
                            ("research","elapsed_ns"), ("ordinary","rss_bytes")]:
            rows, cfg = fixture()
            for r in rows:
                if r["version"] == "candidate" and r["workload"] == work:
                    (r["stages"] if field == "preparation" else r)[field] += 1
            with self.subTest(work=work):
                out = replay_bench.report(rows, manifest=cfg)
                self.assertEqual(out["status"], "failed", out)

    def test_failure_and_absence(self):
        rows, cfg = fixture()
        rows[0].update(ok=False, failures=["worker failed"])
        self.assertEqual(replay_bench.report(rows, manifest=cfg)["status"], "failed")
        self.assertEqual(replay_bench.report([], manifest=cfg)["status"], "blocked")
        self.assertEqual(replay_history.report([], cfg)["status"], "blocked")


V3 = "0fc5aa01d210d270466836cd9bd6fdb26d9ed660"
V4 = "read-history-v4"


def v4_fixture(formal=True, candidate=CANDIDATE):
    rows, cfg = fixture(formal)
    cfg.update(protocol=V4, candidate=candidate, history_manifest_digest=digest("reviewed source"))
    for export in cfg["exports"].values():
        export["commit"] = candidate
    seal = digest(json.dumps(cfg, sort_keys=True, separators=(",", ":"), ensure_ascii=False))
    for row in rows:
        for s in (row, row.get("warmup")):
            if s is None:
                continue
            s.update(protocol=V4, mode="plain", plan_digest=seal)
            if s["version"] == "candidate":
                s["commit"] = candidate
            if s["workload"] == "v2":
                continue
            s.update(layout="historical", concurrency=1,
                     history_manifest_digest=cfg["history_manifest_digest"])
            if formal:
                s["elapsed_ns"] *= 2_000_000
                s["stages"] = dict(s["stages"], preload=0)
                s["stages"]["preparation"] = 50_000_000 if s["version"] == "base" else 35_000_000
                p = resources()
                for i, tick in enumerate(p["points"]):
                    tick["rss"].pop("2")
                    tick["ns"] = s["elapsed_ns"] * i // 3
                s.update(measure(p, s))
        if row.get("warmup"):
            row["warmup_ns"] = row["warmup"]["elapsed_ns"]
    return rows, cfg


def judge(rows, cfg, *, formal=True, candidate=CANDIDATE):
    return replay_history.report_v4(rows, cfg, formal=formal, candidate=candidate)


class HistoryV4(unittest.TestCase):
    def test_reviewed_version_and_distinct_reports(self):
        rows, cfg = v4_fixture()
        out = judge(rows, cfg)
        self.assertTrue(out["passed"], out["failures"])
        self.assertEqual(8, len(out["groups"]))
        self.assertEqual(out.get("protocol"), V4)
        self.assertEqual(out["candidate"], CANDIDATE)
        self.assertEqual(out["history_manifest_digest"], cfg["history_manifest_digest"])
        self.assertEqual((out["test_run"], out["build_run"]), (9, 10))
        inc, separate = v4_fixture(False)
        trial = judge(inc, separate, formal=False)
        self.assertTrue(trial["within_limits"], trial["failures"])
        self.assertFalse(trial["passed"])
        self.assertEqual(6, len(trial["groups"]))
        self.assertEqual(trial["base"], HISTORICAL)
        self.assertEqual(out["base"], replay_bench.BASELINE)
        self.assertFalse(judge(inc, separate)["passed"])
        self.assertFalse(judge(rows, cfg, formal=False)["within_limits"])

    def test_no_v2_or_v3_relabel(self):
        for label, (rows, cfg) in [("legacy", (boundary(), plan())),
                                   ("v3", fixture()), ("v3 development", fixture(False))]:
            with self.subTest(label=label):
                self.assertFalse(judge(rows, cfg)["passed"])
        self.assertFalse(judge(*fixture(False), formal=False)["within_limits"])
        rows, cfg = v4_fixture(candidate=V3)
        self.assertFalse(judge(rows, cfg, candidate=V3)["passed"])

    def test_wrong_candidate_or_edited_export(self):
        rows, cfg = v4_fixture()
        self.assertFalse(judge(rows, cfg, candidate="f" * 40)["passed"])
        for key, value in (("commit", V3), ("run", 17), ("path", "/another-build")):
            changed = copy.deepcopy(cfg)
            changed["exports"]["build"][key] = value
            with self.subTest(key=key):
                self.assertFalse(judge(rows, changed)["passed"])

    def test_no_synthetic_or_missing_inputs(self):
        for key, value in (("layout", "date"), ("mode", "natural"), ("protocol", "window-v4"),
                           ("history_manifest_digest", digest("synthetic")), ("plan_digest", digest("old"))):
            rows, cfg = v4_fixture()
            rows[11]["warmup"][key] = value
            with self.subTest(key=key):
                self.assertFalse(judge(rows, cfg)["passed"])
        for key in ("history_manifest_digest", "actual_input_digest", "read_profile"):
            rows, cfg = v4_fixture()
            del rows[0][key]
            with self.subTest(missing=key):
                self.assertFalse(judge(rows, cfg)["passed"])
        rows, cfg = v4_fixture()
        rows[0]["read_profile"]["points"][1]["swap"] += 1
        self.assertFalse(judge(rows, cfg)["passed"])
        self.assertFalse(judge([], cfg)["passed"])

    def test_unrounded_formal_thresholds(self):
        for workload, k in (("batch", "preparation"), ("v2", "elapsed_ns"),
                            ("ordinary", "elapsed_ns"), ("research", "rss_bytes")):
            rows, cfg = v4_fixture()
            for row in rows:
                if row["version"] == "candidate" and row["workload"] == workload:
                    (row["stages"] if k == "preparation" else row)[k] += 1
                    if workload != "v2":
                        row.update(measure(row["read_profile"], row))
            with self.subTest(workload=workload):
                self.assertEqual(judge(rows, cfg)["status"], "failed")

    def test_old_entrypoints_cannot_skip_external_commit(self):
        rows, cfg = v4_fixture()
        self.assertFalse(replay_bench.report(rows, manifest=cfg)["passed"])
        inc, separate = v4_fixture(False)
        self.assertFalse(replay_history.report(inc, separate)["within_limits"])

    def test_summary_objects_and_synthetic_logs_are_not_samples(self):
        rows, cfg = v4_fixture()
        old_rows, old_plan = fixture()
        for previous in (replay_bench.report(boundary(), manifest=plan()),
                         replay_bench.report(old_rows, manifest=old_plan),
                         replay_history.report(*fixture(False)),
                         {"protocol": "window-v4", "passed": True}):
            self.assertFalse(judge([previous], cfg)["passed"])
        for r in rows:
            r["input_kind"] = "synthetic"
        self.assertFalse(judge(rows, cfg)["passed"])

    def test_cli_reports(self):
        def run(rows, cfg, *flags):
            contents = {"plan": json.dumps(cfg),
                        "rows": "\n".join(json.dumps(row) for row in rows)}
            output = StringIO()
            with patch("sys.argv", ["history", *flags, "plan", "rows"]), \
                 patch("builtins.open", lambda path, **_: StringIO(contents[path])), \
                 redirect_stdout(output):
                try:
                    replay_history.main()
                except SystemExit as exc:
                    return exc.code, json.loads(output.getvalue())
            return 0, json.loads(output.getvalue())

        for formal, option in ((True, "--formal-v4"), (False, "--increment-v4")):
            rows, cfg = v4_fixture(formal)
            code, result = run(rows, cfg, option, CANDIDATE)
            self.assertEqual(code, 0, result["failures"])
            self.assertEqual(result["passed"], formal)
            self.assertEqual(result["protocol"], V4)
            self.assertEqual(run(rows, cfg, option, V3)[0], 1)
            self.assertEqual(run(*fixture(formal), option, CANDIDATE)[0], 1)
        self.assertEqual(run(*fixture(False))[0], 0)
