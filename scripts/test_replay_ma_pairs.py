"""Exercise the V2 measurement protocol without building an engine."""
import io
import json
import unittest
from contextlib import nullcontext, redirect_stdout
from unittest.mock import patch

import replay_ma_pairs as v2
from replay_bench import COUNTERS, STAGES, pairs


class Warmup(unittest.TestCase):
    def test_both_executors_preheated_once_before_first_measured_pair(self):
        workers = iter(range(12))
        calls = []

        def observe(process, mode):
            calls.append((process, mode))
            counters = dict.fromkeys(COUNTERS, 0)
            counters.update(converted_bars=int(mode == "series"), fast_evals=int(mode == "native"))
            return dict(ok=True, failures=[], duplicate_charges=0, input_digest="inputs",
                        output_digest="results", resource_digest="limits", process=str(process),
                        submitted=1, reports=1, operation_ids=[str(len(calls))],
                        elapsed_ns=100+len(calls), rss_bytes=5, allocated_bytes=8,
                        counters=counters, stages=dict.fromkeys(STAGES, 1),
                        workload_size=3000, start="2024-01-01", end="2024-04-29")

        builds = dict(base=("local", "series", "sha"), candidate=("local", "native", "sha"))
        log = io.StringIO()
        with patch.object(v2, "worker", lambda _: nullcontext(next(workers))), \
             patch.object(v2, "observe", observe):
            v2.run_pairs(log, builds)
        rows = [json.loads(line) for line in log.getvalue().splitlines()]
        pairs(rows, ["v2"], diagnostic=True)
        self.assertEqual(len(calls), 22)
        self.assertEqual(calls[10:12], calls[12:14])
        self.assertEqual([r["warmup_ns"] for r in rows], [0]*10 + [111, 112] + [0]*8)
        for i, row in enumerate(rows[10:12]):
            self.assertEqual(row["warmup"]["process"], row["process"])
            self.assertEqual(row["warmup"]["operation_ids"], [str(11+i)])
            self.assertEqual(row["elapsed_ns"], 113+i)
            self.assertEqual(row["elapsed_with_warmup_ns"], 224+2*i)

        stdout = io.StringIO()
        with redirect_stdout(stdout):
            v2.report(rows)
        warm = json.loads(stdout.getvalue().splitlines()[1])
        self.assertEqual(warm["base"].get("active_ns"), 117)
        self.assertEqual(warm["base"].get("elapsed_ns"), 120)
        self.assertEqual(warm["base"].get("warmup_ns"), 111)
