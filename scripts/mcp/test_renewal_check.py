"""Public contract of the read-only renewal check."""
import os
import time
import unittest

from renewal_check import measure, probe, verified


class ProbeTest(unittest.TestCase):
    def test_one_thread_no_unscoped_listing(self):
        calls = []

        class Client:
            def call(self, method, params):
                calls.append((method, params))
                return {
                    "thread/start": {"thread": {"id": "t"}},
                    "mcpServerStatus/list": {"data": [
                        {"name": "quantlab-mcp", "tools": {"capabilities": {}}}]},
                    "mcpServer/tool/call": {"structuredContent": {
                        "available": ["capabilities"]}},
                }[method]

        probe(Client())
        self.assertEqual([m for m, _ in calls],
                         ["thread/start", "mcpServerStatus/list", "mcpServer/tool/call"])
        self.assertTrue(calls[0][1]["ephemeral"])
        self.assertEqual(calls[1][1]["threadId"], "t")
        self.assertEqual(calls[1][1]["serverName"], "quantlab-mcp")
        self.assertEqual(calls[2][1], {"threadId": "t", "server": "quantlab-mcp",
                                      "tool": "capabilities", "arguments": {}})

    def test_explicit_error_beats_payload(self):
        class Client:
            def call(self, method, params):
                return {"thread": {"id": "t"}, "data": [
                    {"name": "quantlab-mcp", "tools": {"capabilities": {}}}],
                    "isError": True, "structuredContent": {"available": ["capabilities"]}}

        with self.assertRaises(RuntimeError):
            probe(Client())


class EvidenceTest(unittest.TestCase):
    def setUp(self):
        item = {"grant": "redacted-01", "account_hint": "***22", "scopes": ["research:guide"],
                "expires_at": 605800, "access_until": 1900, "rotations": 1,
                "revoked": False, "logins": 1, "rotated_at": 1000,
                "start": 1010, "end": 1012, "pid": 1, "ok": True,
                "client_version": "0.180.0", "refresh_attempts": 0}
        after = dict(item, access_until=2806, rotated_at=1906, rotations=2,
                     start=1905, end=1907, pid=2, refresh_attempts=1)
        self.samples = [item, after, dict(after, start=1910, end=1912, pid=3, refresh_attempts=0)]

    def test_confirmed(self):
        self.assertTrue(verified(self.samples))

    def test_first_success_only(self):
        self.assertFalse(verified(self.samples[:1]))

    def test_missing_tracking_data(self):
        for field, value in [("logins", None), ("logins", 0), ("expires_at", float("inf")),
                             ("grant", 123), ("pid", None), ("account_hint", " ")]:
            with self.subTest(field=field):
                self.assertFalse(verified([dict(item, **{field: value}) for item in self.samples]))

    def test_false_positives(self):
        for index, fields in [
            (0, {"grant": ""}), (0, {"expires_at": 600000}),
            (1, {"ok": False}), (1, {"start": 1899}), (1, {"grant": "replaced"}),
            (1, {"logins": 2}), (1, {"rotations": 1}), (1, {"revoked": True}),
            (1, {"rotated_at": 1899}), (1, {"rotations": 3}),
            (1, {"account_hint": "***23"}), (1, {"scopes": []}),
            (1, {"access_until": 1900}), (1, {"access_until": 999999}),
            (2, {"pid": 2}), (2, {"revoked": True}), (2, {"rotations": 3}),
            (1, {"refresh_attempts": 0}), (1, {"refresh_attempts": 2}),
            (1, {"client_version": ""}), (2, {"refresh_attempts": 1}),
            (2, {"start": 1906}), (2, {"rotated_at": None}),
        ]:
            with self.subTest(index=index, changed=fields):
                items = self.samples.copy()
                items[index] = dict(items[index], **fields)
                self.assertFalse(verified(items))


class CodexJourneyTest(unittest.TestCase):
    def test_natural_expiry_and_new_process(self):
        from codex_fixture import isolated_client

        cli = os.environ.get("CODEX_FIXTURE_CLI", "codex")
        desktop = os.environ.get("CODEX_FIXTURE_DESKTOP", cli)
        with isolated_client() as site:
            # Long enough to issue an authenticated call before the client's
            # proactive refresh threshold. Only the simulation uses this TTL.
            site.login_ttl = 65
            site.login(cli)
            deadline = time.time() + 7 * 86400

            offset = time.time() - time.monotonic()

            def observe(binary):
                result = measure(binary, env=site.env, cwd=site.home)
                return dict(result, grant="fixture", logins=site.grants, expires_at=deadline,
                            revoked=bool(site.replays), rotations=site.rotations,
                            rotated_at=round(site.rotated + offset, 3) if site.rotations else None,
                            access_until=round(site.expires + offset, 3))

            first = observe(cli)
            self.assertEqual(first["rotations"], 0)
            site.wait_for_expiry()
            second = observe(desktop)
            third = observe(cli)
            self.assertTrue(verified([first, second, third]))
            self.assertTrue(site.has_binding())
