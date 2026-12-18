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

    def test_reconnect(self):
        import incremental as inc
        from unittest.mock import Mock,patch
        bs=Mock()
        bs.login.return_value.error_code='0'
        day=dt.date(2026,12,17)
        with patch.object(inc.r,'guard'),patch.object(inc.r,'plan',return_value={'sz.000070':[day]}), \
            patch.object(inc.r,'revisions',return_value=[]),patch.object(inc.r,'fetch',side_effect=[RuntimeError('expired'),{day:1}]), \
            patch.object(inc.time,'sleep'),patch.object(inc.r,'reconcile',return_value={'inserted':1}) as save:
            inc.refresh(None,bs,'gaps',day,day,{})
            self.assertEqual(bs.login.call_count,2)
            save.assert_called_once()
