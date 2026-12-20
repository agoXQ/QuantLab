import tempfile
import unittest
from pathlib import Path

import yaml

from configure import configure


class ProductionQueueTest(unittest.TestCase):
    def test_release_keeps_two_workers_and_small_host_limits(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / 'app').symlink_to(Path(__file__).resolve().parents[2] / 'app')
            (root / '.token.env').write_text('TUSHARE_TOKEN=test-only\n')
            configure(root)
            queue = yaml.safe_load((root / 'config/backtest.yaml').read_text())['Queue']
            self.assertTrue(queue['Enabled'])
            self.assertEqual(queue['Workers'], 2)
            self.assertEqual(queue['Buffer'], 16)
            self.assertEqual(queue['JobTimeoutSeconds'], 600)
