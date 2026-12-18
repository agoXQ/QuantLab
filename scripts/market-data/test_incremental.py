import unittest
import datetime as dt
from pathlib import Path
class Incremental(unittest.TestCase):
    def test_timer(self):
        timer=Path('quantlab-verified.timer')
        self.assertTrue(timer.is_file())
        self.assertIn('Asia/Shanghai',timer.read_text())

    def test_calendar(self):
        from incremental import window
        today=dt.date(2026,12,18)
        with self.assertRaises(ValueError):
            window([dt.date(2026,11,13)],today)
        self.assertEqual(window([today,today-dt.timedelta(days=1)],today),(today-dt.timedelta(days=1),today))
