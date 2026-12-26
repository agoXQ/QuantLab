"""Offline checks for the single-host release bundle."""
import unittest
from pathlib import Path

here = Path(__file__).resolve().parent


class Release(unittest.TestCase):
    def test_public(self):
        public = (here / 'public.inc').read_text() if (here / 'public.inc').exists() else ''
        for literal in ('location = /mcp ', 'text/html', 'GET', 'Vary Accept',
                        'proxy_buffering off', 'proxy_read_timeout 180s',
                        '/oauth/', '/.well-known/oauth-protected-resource/mcp',
                        '/.well-known/oauth-authorization-server', '/api/v1/mcp/',
                        'access_log off', 'no-store', 'X-Frame-Options DENY'):
            self.assertIn(literal, public)

    def test_bridge(self):
        bridge = (here / 'internal.conf').read_text() if (here / 'internal.conf').exists() else ''
        self.assertEqual(4, bridge.count('listen 127.0.0.1:'))
        self.assertEqual(4, bridge.count('ssl_verify_client on;'))
        self.assertEqual(4, bridge.count('location / { return 403; }'))
        self.assertNotIn('Register ', bridge)
        for service in ('user','strategy','formula','backtest'):
            self.assertIn('/'+service+'.crt',bridge)

    def test_history_timeout(self):
        bridge = (here / "internal.conf").read_text()
        long_routes = [line.strip() for line in bridge.splitlines() if "grpc_read_timeout" in line]
        self.assertEqual(len(long_routes), 3)
        for method in ("Preflight", "PreflightBatch", "CreateFromPreview"):
            self.assertIn("location = /backtest.BacktestService/" + method +
                          " { grpc_read_timeout 180s; grpc_pass grpc://127.0.0.1:8092; }", long_routes)

        self.assertIn("location = /backtest.BacktestService/AcknowledgePreview "
                      "{ grpc_pass grpc://127.0.0.1:8092; }", bridge)

    def test_preview_delivery_migration(self):
        bootstrap = (here / 'bootstrap.sh').read_text()
        rehearsal = (here / 'test-bootstrap.sh').read_text()
        instructions = (here / 'README.md').read_text()
        previous = '0003_mcp.sql'
        delivery = '0006_preflight_delivery.sql'
        apply = 'pg quantlab_backtest -1 -f - < '
        self.assertIn(apply + delivery, bootstrap)
        self.assertLess(bootstrap.index(apply + previous), bootstrap.index(apply + delivery))
        self.assertIn('app/backtest/migrations/' + delivery, rehearsal)
        self.assertIn('select delivery from backtest_preflight', rehearsal)
        self.assertIn(delivery, instructions)

    def test_unit(self):
        unit = here / 'quantlab-mcp.service'
        self.assertTrue(unit.exists())
        self.assertIn('ExecStart=/opt/quantlab/bin/mcp\n', unit.read_text())
        self.assertNotIn(' -f ',unit.read_text())
        self.assertIn('User=quantlab',unit.read_text())
        self.assertIn('EnvironmentFile=/etc/quantlab-mcp/mcp.env',unit.read_text())


if __name__ == '__main__':
    unittest.main()
