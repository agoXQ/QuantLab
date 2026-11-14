import importlib.util
import json
from pathlib import Path
import shutil
import tempfile
import unittest
import yaml

ROOT = Path(__file__).resolve().parents[2]
spec = importlib.util.spec_from_file_location('production_config', ROOT / 'deploy/production/configure.py')
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)


class ProductionConfigTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        for service in module.SERVICES:
            path = self.root / 'app' / service
            path.mkdir(parents=True)
            shutil.copytree(ROOT / 'app' / service / 'etc', path / 'etc')
        (self.root / '.token.env').write_text('TUSHARE_TOKEN="test-only"\n')

    def test_small_host_configs_and_secret_reuse(self):
        module.configure(self.root)
        initial = json.loads((self.root / 'production-secrets.json').read_text())
        for service in module.SERVICES:
            path = self.root / 'config' / (service + '.yaml')
            data = yaml.safe_load(path.read_text())
            self.assertEqual(path.stat().st_mode & 0o777, 0o600)
            self.assertNotIn('quantlab_dev', path.read_text())
            if 'ListenOn' in data:
                self.assertTrue(data['ListenOn'].startswith('127.0.0.1:'))
            if 'Kafka' in data:
                self.assertEqual(data['Kafka']['Brokers'], [])
            if 'RedisCache' in data:
                self.assertEqual(data['RedisCache']['Pass'], initial['redis'])
        user = yaml.safe_load((self.root / 'config/user.yaml').read_text())
        gateway = yaml.safe_load((self.root / 'config/gateway.yaml').read_text())
        self.assertEqual(user['Token']['Keys'], gateway['Token']['Keys'])
        (self.root / 'market-sync.env').write_text('MARKET_SYNC_START=2020-01-01\nMARKET_SYNC_REQUEST_INTERVAL=3s\n')
        module.configure(self.root)
        self.assertEqual(initial, json.loads((self.root / 'production-secrets.json').read_text()))
        sync = (self.root / 'market-sync.env').read_text()
        self.assertIn('MARKET_SYNC_START=2020-01-01', sync)
        self.assertIn('MARKET_SYNC_REQUEST_INTERVAL=3s', sync)
        self.assertIn('MARKET_SYNC_DAILY_REQUEST_BUDGET=7800', sync)
        self.assertIn('TUSHARE_TOKEN="test-only"', (self.root / '.env').read_text())

    def test_unexpected_dsn_fails(self):
        path = self.root / 'app/user/etc/user.yaml'
        path.write_text(path.read_text().replace('quantlab_dev@localhost', 'other@elsewhere'))
        with self.assertRaisesRegex(ValueError, 'unexpected DSN'):
            module.configure(self.root)


if __name__ == '__main__':
    unittest.main()
