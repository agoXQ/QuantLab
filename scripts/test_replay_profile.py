import copy
import os
import tempfile
import unittest

from replay_profile import measure
from test_replay_bench import sample


def point(i):
    return dict(ns=100_000_000 * i, cpu=10_000 * i, user=7_000 * i, system=3_000 * i,
                throttled=0, throttled_us=0, current=800, kernel_peak=900,
                anon=[40, 20, 10, 10][i], shmem=[3, 8, 50, 20][i],
                file=100, swap=0, reclaimed=i, high=0, limit=0, oom=0, kills=0,
                temp={"base": [0, 4, 0, 0][i], "other": [0, 5, 7, 0][i]},
                rss={"1": [5, 40, 10, 20][i], "2": [3, 5, 27, 10][i]},
                anonymous=[0, 15, 7, 0][i], anonymous_blocks=[0, 16, 8, 0][i])


def resources():
    return dict(points=[point(i) for i in range(4)], settled=True,
                before={"input": [2, 6, 23], "output": [3, 7, 19]},
                after={"input": [3, 16, 23], "output": [6, 27, 19]})


def worker():
    s = sample()
    s.update(elapsed_ns=300_000_000, rss_bytes=45, gc_cycles=3)
    s["stages"]["preparation"] = 100_000_000
    s["counters"]["spool_bytes"] = 30
    return s


class ProfileTests(unittest.TestCase):
    def test_accounting(self):
        s = measure(resources(), worker())
        self.assertTrue(s["sampling_complete"])
        self.assertEqual(s["db_anon_shmem_peak"], 60)
        self.assertEqual(s["db_kernel_peak"], 900)
        self.assertEqual(s["db_peak_bytes"], 800)
        self.assertEqual(s["db_cpu_ns"], 30_000_000)
        self.assertEqual(s["db_preparation_cpu_ns"], 10_000_000)
        self.assertEqual(s["app_sampled_rss_bytes"], 45)
        self.assertEqual(s["app_anonymous_peak"], 15)
        self.assertEqual(s["app_anonymous_blocks_peak"], 16)
        self.assertEqual(s["temp_peak_bytes"], 9)
        self.assertEqual(s["temp_written_bytes"], 30)
        self.assertEqual(s["temp_files"], 4)

    def test_incomplete(self):
        p = resources()
        for field, value in [("ns", 900_000_001), ("swap", 1), ("oom", 1), ("kills", 1),
                             ("cpu", 0), ("reclaimed", 0), ("rss", {"1": 1})]:
            with self.subTest(field=field):
                broken = copy.deepcopy(p)
                broken["points"][-1][field] = value
                self.assertFalse(measure(broken, worker())["sampling_complete"])
        for bad in [dict(settled=False), dict(after={"input": [3, 8, 24]}),
                    dict(after={"input": [3, 8, 22], "output": [6, 27, 19]}),
                    dict(after={"input": [3, 3, 23], "output": [6, 27, 19]})]:
            self.assertFalse(measure(p | bad, worker())["sampling_complete"])
        self.assertFalse(measure(p, worker() | dict(elapsed_ns=280_000_000))["sampling_complete"])
        no_reads = copy.deepcopy(p)
        no_reads["points"][-1]["ns"] = 700_000_001
        self.assertFalse(measure(no_reads, worker() | dict(elapsed_ns=700_000_001))["sampling_complete"])

    def test_unlinked(self):
        from replay_profile import application
        pid = os.getpid()
        before = application([pid, pid])
        with tempfile.TemporaryFile() as f:
            f.write(b"x" * 4096)
            f.flush()
            with os.fdopen(os.dup(f.fileno()), "rb"):
                loaded = application([pid, pid])
                self.assertEqual(set(loaded["rss"]), {str(pid)})
                self.assertEqual(loaded["anonymous"] - before["anonymous"], 4096)
        self.assertEqual(application([pid])["anonymous"], before["anonymous"])


    def test_short_spill(self):
        p = resources()
        for point in p["points"]:
            point["temp"] = {"base": 0}
        result = measure(p, worker())
        self.assertEqual(result["temp_peak_bytes"], 0)
        self.assertEqual(result["temp_written_bytes"], 30)
        self.assertEqual(result["temp_files"], 4)
