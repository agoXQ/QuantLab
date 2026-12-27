"""AC-5.1. Exercise actual Codex processes against loopback-only OAuth/MCP."""

import os
import time
import unittest
from concurrent.futures import ThreadPoolExecutor

from codex_fixture import isolated_client


CLI = os.environ.get("CODEX_FIXTURE_CLI", "codex")
DESKTOP = os.environ.get("CODEX_FIXTURE_DESKTOP", CLI)


class RenewalTests(unittest.TestCase):
    def test_cross_process(self):
        with isolated_client() as site:
            # Avoid a second immediate renewal due to the client expiry buffer.
            site.first_refresh_ttl = 65
            site.login(CLI)
            site.wait_for_expiry()
            self.assertTrue(site.discover(DESKTOP), "cannot reuse CLI grant after expiry")
            self.assertEqual(site.rotations, 1)
            self.assertTrue(site.has_binding())
            site.wait_for_expiry()
            self.assertTrue(site.call(CLI), "updated credentials were not persisted")
            self.assertEqual(site.rotations, 2)
            self.assertTrue(site.has_binding())
            self.assertEqual(site.grants, 1)
            self.assertEqual(site.replays, 0)

    def test_parallel_discovery(self):
        with isolated_client() as site:
            site.login(DESKTOP)
            site.wait_for_expiry()
            with ThreadPoolExecutor(2) as pool:
                outcomes = list(pool.map(site.discover, (CLI, DESKTOP)))
            self.assertEqual(outcomes, [True, True], "both processes should discover the tools")
            self.assertEqual(site.rotations, 1)
            self.assertEqual(site.refresh_attempts, 1)
            self.assertTrue(site.has_binding())
            self.assertTrue(site.call(DESKTOP), "a fresh process cannot use the winning token")
            self.assertEqual(site.grants, 1)
            self.assertEqual(site.replays, 0)

    def test_issuer_change(self):
        with isolated_client() as site:
            site.login(CLI)
            site.wait_for_expiry()
            site.changed_issuer = True
            self.assertFalse(site.discover(DESKTOP))
            self.assertEqual(site.refresh_attempts, 0, "sent credential after issuer change")

    def test_missing_issuer(self):
        with isolated_client() as site:
            site.login(CLI)
            site.remove_fixture_issuer()
            site.wait_for_expiry()
            self.assertFalse(site.discover(DESKTOP))
            self.assertEqual(site.refresh_attempts, 0, "used unbound credential")

    def test_lost_write(self):
        with isolated_client() as site:
            site.login(CLI)
            before = site.synthetic_credentials.read_bytes()
            site.wait_for_expiry()
            self.assertTrue(site.discover(CLI))
            self.assertEqual(site.rotations, 1)
            # A failed save leaves the previous generation in storage.
            site.synthetic_credentials.write_bytes(before)
            time.sleep(0.3)
            self.assertFalse(site.call(DESKTOP))
            self.assertEqual(site.replays, 1)


if __name__ == "__main__":
    unittest.main()
