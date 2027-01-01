"""The three measurements must use a common business clock."""
import unittest

from scripts.pressure import MODES, compare


class PressureComparison(unittest.TestCase):
    def samples(self):
        return {mode: dict(StartUnixMS=12345000, TestExit=0, P95MS=2.0, TPS=50.0) for mode in MODES}

    def test_rejects_different_start_times(self):
        samples = self.samples()
        samples["write"]["StartUnixMS"] += 1
        with self.assertRaises(RuntimeError):
            compare(samples)

    def test_missing_clock_is_not_a_pass(self):
        samples = self.samples()
        for m in samples.values():
            del m["StartUnixMS"]
        with self.assertRaises(RuntimeError):
            compare(samples)

    def test_limits_unchanged(self):
        samples = self.samples()
        samples["read"].update(P95MS=2.1, TPS=47.5)
        samples["write"]["P95MS"] = 2.10001
        compare(samples)
        self.assertTrue(samples["read"]["WithinBudget"])
        self.assertFalse(samples["write"]["WithinBudget"])
        samples["write"].update(P95MS=2.0, TPS=47.49999)
        compare(samples)
        self.assertFalse(samples["write"]["WithinBudget"])
