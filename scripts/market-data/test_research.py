import unittest
from pathlib import Path
class Tests(unittest.TestCase):
    def test_overlap(self):
        self.assertIn("pair.versions",Path("deploy/breadth-input/guard.sql").read_text())
    def test_packed(self):
        self.assertIn("frozenLimits",Path("app/market/infrastructure/postgres/wide_limits.go").read_text())
    def test_queue(self):
        from queue_ingest import render,timeouts
        for name in timeouts:
            src=Path("deploy/quantlab-"+name+".service").read_text()
            text=render(src,name)
            cmd=next(v[10:] for v in src.splitlines() if v.startswith("ExecStart="))
            self.assertIn("/opt/quantlab/.ingest-queue "+cmd+"\n",text)
            with self.assertRaises(ValueError):render(src+src,name)
