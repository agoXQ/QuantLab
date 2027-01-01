#!/usr/bin/env python3
"""Offline fixtures only. No host controller, subprocess, network or filesystem writes."""
import hashlib
from contextlib import ExitStack
import importlib.util
import io
import json
from pathlib import Path
import tarfile
from types import SimpleNamespace
import unittest
from unittest.mock import Mock, patch


spec = importlib.util.spec_from_file_location("edge_host", Path(__file__).with_name("edge-host.py"))
edge = importlib.util.module_from_spec(spec)
spec.loader.exec_module(edge)
b = edge.module("backup-console.py")
render = edge.module("render-edge.py")


def fixture(new=False):
    root = edge.DEST if new else edge.MCP
    return dict(edge.COMMON, **{k: str(root / v) for k, v in edge.TLS.items()},
                GOMEMLIMIT="96MiB", GOMAXPROCS="1", FORWARD_ENABLED="true",
                FORWARD_RPC_SECRET="fictional-test-only-" + "A" * 32,
                QUANTLAB_GRAFANA_ENABLED="true", QUANTLAB_GRAFANA_EDITOR_IDS="1",
                QUANTLAB_OPS_VIEWER_IDS="1", QUANTLAB_OPS_ORIGIN="https://quantlab.wang",
                MCP_QUOTA_ADMIN_ID="1")


class Settings(unittest.TestCase):
    def test_forward_and_mcp_only(self):
        old = dict(fixture(), TUSHARE_TOKEN="market-only", GIN_MODE="release",
                   MCP_SAVE_SECRET="not-for-gateway")
        env, flags = edge.config(old, False)
        current = dict(x.split("=", 1) for x in env.decode().splitlines())
        self.assertEqual(set(current), set(edge.COMMON) | set(edge.TLS) |
                         {"FORWARD_ENABLED", "FORWARD_RPC_SECRET"})
        self.assertEqual(old["FORWARD_RPC_SECRET"], current["FORWARD_RPC_SECRET"])
        self.assertNotIn("market-only", env.decode())
        self.assertNotIn("not-for-gateway", env.decode())
        for k, name in edge.TLS.items():
            self.assertEqual(current[k], str(edge.DEST / name))
        self.assertEqual(edge.config(fixture(True), True), (env, flags))
        self.assertEqual(render.FACING, str(edge.DEST))
        self.assertNotIn("FORWARD_RPC_SECRET", edge.gate(True).decode())
        self.assertEqual(edge.gate(False).replace(b"=false", b"=true"), edge.gate(True))

    def test_unsafe_environment(self):
        for k, v in (("MCP_CONTROL_CERT", "/etc/other.crt"), ("QUANTLAB_OPS_SOCKET", "/tmp/socket"),
                     ("MCP_PUBLIC_ORIGIN", "http://quantlab.wang"), ("FORWARD_ENABLED", "true\nNEW=1"),
                     ("FORWARD_RPC_SECRET", "short"), ("FORWARD_RPC_SECRET", "X" * 36 + "\nNEW=1"),
                     ("QUANTLAB_GRAFANA_ENABLED", ""), ("QUANTLAB_HTTP_HOST", "0.0.0.0"),
                     ("MCP_CONTROL_ADDR", "0.0.0.0:18100")):
            with self.subTest(key=k), self.assertRaises(ValueError):
                edge.config({**fixture(), k: v}, False)
        with self.assertRaises(ValueError):
            edge.config(dict(fixture(True), TUSHARE_TOKEN="forbidden"), True)

    def test_legacy_setting_or_rpc_rotation_changes_fingerprint(self):
        _, prior = edge.config(fixture(), False)
        for name, change in (("FORWARD_RPC_SECRET", "Z" * 42), ("MCP_QUOTA_ADMIN_ID", "2"),
                             ("QUANTLAB_OPS_VIEWER_IDS", "1,2"), ("GOMEMLIMIT", "200MiB")):
            _, altered = edge.config({**fixture(True), name: change}, True)
            self.assertNotEqual(b.stable_digest(prior), b.stable_digest(altered))


def archive(commit, *, corrupt=False, duplicate=False, enabled=False):
    blobs = {"bin/gateway": b"gateway-only", "bin/user": b"never-installed",
             "deploy/production/nginx.conf": b"nginx",
             "deploy/production/sql-console/gateway.conf": b"drop-in",
             "candidate.json": json.dumps({"change": "add-admin-sql-console", "commit": commit,
                                            "platform": "linux/amd64",
                                            "enabledByDefault": enabled}).encode()}
    blobs.update({"unused-" + str(i): b"fixture" for i in range(14)})
    blobs["SHA256SUMS"] = "".join(b.sha(v) + "  " + k + "\n" for k, v in blobs.items()).encode()
    if corrupt:
        blobs["bin/gateway"] += b"bad"
    buf = io.BytesIO()
    with tarfile.open(fileobj=buf, mode="w:gz") as tf:
        for name, data in blobs.items():
            m = tarfile.TarInfo(name)
            m.size = len(data)
            tf.addfile(m, io.BytesIO(data))
            if duplicate and name == "bin/gateway":
                tf.addfile(m, io.BytesIO(data))
    return buf.getvalue()


class Release(unittest.TestCase):
    def test_only_gateway_site_and_unit(self):
        commit = "1" * 40
        raw = archive(commit)
        self.assertEqual(edge.package(b, raw, b.sha(raw), commit), (b"gateway-only", b"nginx", b"drop-in"))
        for bad in (archive(commit, corrupt=True), archive(commit, duplicate=True),
                    archive(commit, enabled=True), archive("f" * 40)):
            with self.assertRaises(ValueError):
                edge.package(b, bad, b.sha(bad), commit)
        with self.assertRaises(ValueError):
            edge.package(b, raw, "0" * 64, commit)

    def test_journal_uses_same_pair_backup_and_package(self):
        key = hashlib.sha256(b"synthetic").digest()
        scope = dict(backend="a", frontend="b", receipt="c", sha256="d", batch="e")
        state = dict(binding=scope, plan={"example": "hash"})
        raw = edge.ticket(b, state, key)
        self.assertEqual(state, edge.authenticate(b, raw, key, scope))
        for field in scope:
            with self.assertRaises(ValueError):
                edge.authenticate(b, raw, key, {**scope, field: "other"})
        with self.assertRaises(ValueError):
            edge.authenticate(b, raw.replace(b"hash", b"else"), key, scope)
        with self.assertRaises(ValueError):
            edge.authenticate(b, raw, b"other", scope)

    def test_authentication_before_decryption(self):
        fake = Mock()
        fake.ROOT, fake.KEYS = Path("/tmp/a"), Path("/tmp/b")
        fake.read_file.side_effect = [(b"not-a-key", None), (b"tampered", None),
                                      (b"checksum\n", None), (b"ciphertext", None)]
        fake.sha.return_value = "checksum"
        fake.receipt_for.return_value = b"expected"
        with self.assertRaisesRegex(ValueError, "authentication"):
            edge.recovery(fake, "dummy")
        fake.cipher.assert_not_called()

    def test_precise_restarts(self):
        api = Mock()
        args = Mock(lock_fds=[7, 8, 9])
        with patch.object(edge.time, "sleep"), patch.object(edge, "gateway", return_value=(123, None, None)):
            edge.restart(api, args, {}, False, "prior", 100, True)
        self.assertEqual([x.args for x in api.command.call_args_list],
                         [(edge.CTL, "daemon-reload"), (edge.CTL, "restart", edge.UNIT)])
        api.reset_mock()
        api.verify_locks.side_effect = ValueError("no exclusive lock")
        with self.assertRaises(ValueError):
            edge.restart(api, args, {}, False, "prior", 100, True)
        api.command.assert_not_called()


class Rollback(unittest.TestCase):
    def setUp(self):
        self.old = {edge.GATEWAY: edge.mark(b, b"prior", 0o755), edge.SITE: edge.mark(b, b"old", 0o644)}
        self.stage = {edge.GATEWAY: edge.mark(b, b"build", 0o755), edge.SITE: edge.mark(b, b"new", 0o644),
                      edge.DROP: edge.mark(b, b"unit", 0o644), edge.GATE: edge.mark(b, edge.gate(False), 0o600),
                      edge.DEST / "gateway.key": edge.mark(b, b"dummy", 0o640, 10001)}
        self.plan = {str(k): v for k, v in self.stage.items()}

    def state(self, contents):
        return edge.classify(b, self.plan, self.old, contents.get)

    def test_closed_then_open_then_close(self):
        closed = self.state(self.stage)
        opened = self.state({**self.stage, edge.GATE: edge.mark(b, edge.gate(True), 0o600)})
        edge.allowed("enable", closed, True, False)
        edge.allowed("close", opened, True, False)
        edge.allowed("rollback", closed, True, False)
        for args in (("enable", opened, True, False), ("close", closed, True, False),
                     ("enable", closed, False, False), ("rollback", opened, True, False),
                     ("enable", closed, True, True), ("rollback", closed, True, True)):
            with self.assertRaises(ValueError):
                edge.allowed(*args)

    def test_partial_changes_can_only_revert(self):
        partial = self.state({**self.old, edge.SITE: self.stage[edge.SITE]})
        self.assertEqual(partial[edge.GATEWAY], "old")
        self.assertEqual(partial[edge.SITE], "new")
        edge.allowed("rollback", partial, False, False)
        with self.assertRaises(ValueError):
            edge.allowed("enable", partial, True, False)
        self.assertEqual(set(self.state(self.old).values()), {"old"})

    def test_foreign_change_including_permissions_stops(self):
        for path, value in self.stage.items():
            for alteration in ({"sha256": "foreign"}, {"uid": 10001}, {"gid": 123}, {"mode": 0o777}):
                with self.subTest(path=str(path), alteration=alteration), self.assertRaises(ValueError):
                    self.state({**self.stage, path: {**value, **alteration}})
        fake = Mock()
        with patch.object(edge, "info", return_value={"changed": True}), self.assertRaises(ValueError):
            edge.swap(fake, [7, 8, 9], edge.SITE, self.stage[edge.SITE], self.old[edge.SITE], b"old")
        fake.write_once.assert_not_called()


class Controller(unittest.TestCase):
    """Exercise run() against a purely in-memory host and intercepted I/O."""

    def test_disabled_enable_close_revert(self):
        backend, frontend = "1" * 40, "2" * 40
        raw = archive(backend)
        args = SimpleNamespace(action="preflight", backend=backend, frontend=frontend, lock_fds=[7, 8, 9],
                               batch="sql-1111111-2222222-01", package=Path("/fixture"), sha256=b.sha(raw))
        old = {edge.GATEWAY: b"original", edge.SITE: b"site", edge.ORIGINAL: b"configuration",
               edge.USER: b"unchanged"}
        entries = {"host" + str(p): edge.mark(b, content, 0o755 if p in (edge.USER, edge.GATEWAY)
                                              else 0o644) for p, content in old.items()}
        files = {p: entries["host" + str(p)] for p in old}
        original = dict(files)
        owner = {**{k: b.sha(v) for k, v in old.items()}}
        saved = {edge.GATEWAY: old[edge.GATEWAY], edge.SITE: old[edge.SITE]}
        backups = (entries, saved, {"MainPID": "42"}, "receipt", b"journal-key")
        private = {args.package: raw, edge.ORIGINAL: old[edge.ORIGINAL]}
        directories = set()
        restarts, switches = [], []
        def write_once(p, value):
            self.assertNotIn(p, private)
            private[p] = value
        def swap(api, fds, path, before, after, value=None):
            self.assertIn(path, {edge.GATE, edge.BASE, edge.DROP, edge.GATEWAY, edge.SITE,
                          edge.DEST / "gateway.yaml", *(edge.DEST / f for f in edge.TLS.values())})
            self.assertTrue(edge.match(files.get(path), before))
            switches.append(path)
            if after is None:
                del files[path]
            else:
                self.assertEqual(b.sha(value), after["sha256"])
                files[path] = after
        api = SimpleNamespace(ROOT=b.ROOT, HOST=b.HOST, MAX_TOTAL=b.MAX_TOTAL, MAX_FILE=b.MAX_FILE,
                              stable_digest=b.stable_digest, enc=b.enc, sha=b.sha, valid_batch=b.valid_batch,
                              valid_name=b.valid_name, directory=Mock(), sync_dir=Mock(), verify_locks=Mock(),
                              command=Mock(), write_once=write_once, read_file=lambda p, **kwargs: (private[p], None))
        proxy = Mock()
        proxy.render.return_value = (b"site + SQL", b"drop-in")
        keyfiles = {edge.DEST / name: name.encode() for name in edge.TLS.values()}
        def fake_restart(api, args, orig, enabled, prior, pid, reload_units):
            restarts.append((enabled, reload_units))
        def exists(p):
            return p in files or p in directories or p in private
        with ExitStack() as stack:
            def replace(obj, attr, value):
                stack.enter_context(patch.object(obj, attr, value))
            replace(edge, "OLD", owner)
            replace(edge, "module", lambda name: api if name == "backup-console.py" else proxy)
            replace(edge.socket, "gethostname", lambda: b.HOST)
            replace(edge, "identity", Mock())
            replace(edge, "credentials", lambda b: keyfiles)
            replace(edge, "recovery", lambda b, batch: backups)
            replace(edge, "active", lambda *args: (89, {}, []))
            replace(edge, "gateway", lambda *args: (42, b"env", "inherited"))
            replace(edge, "proc", lambda *args: ({"MainPID": "42", "ActiveState": "active"}, []))
            replace(edge, "info", lambda b, p: files.get(p))
            replace(edge, "swap", swap)
            replace(edge, "restart", fake_restart)
            replace(edge, "nginx", Mock())
            replace(edge.os.path, "lexists", exists)
            replace(edge.os, "chown", Mock())
            replace(edge.os, "chmod", Mock())
            replace(Path, "mkdir", lambda self, **kwargs: directories.add(self))
            replace(Path, "rmdir", lambda self: directories.remove(self))
            replace(Path, "is_dir", lambda self: True)
            replace(Path, "resolve", lambda self: self)
            replace(Path, "stat", lambda self: SimpleNamespace(st_gid=10001, st_mode=0o750))
            replace(Path, "iterdir", lambda self: (p for p in files if p.parent == self))
            replace(Path, "read_bytes", lambda p: b"original" if p.name == "exe" else b"")
            self.assertEqual(edge.run(args)["package"], args.sha256)
            self.assertFalse(switches)
            args.action = "stage"
            self.assertEqual(edge.run(args)["gate"], "closed")
            self.assertLess(switches.index(edge.SITE), switches.index(edge.GATEWAY))
            with self.assertRaises(ValueError):
                edge.run(args)
            args.package = None
            args.action = "enable"
            with self.assertRaisesRegex(ValueError, "executor unavailable"):
                edge.run(args)
            directories.add(edge.SOCK)
            self.assertEqual(edge.run(args)["gate"], "enabled")
            args.action = "status"
            self.assertEqual(edge.run(args)["files"][str(edge.GATE)], "enabled")
            args.action = "rollback"
            with self.assertRaisesRegex(ValueError, "close gateway first"):
                edge.run(args)
            args.action = "close"
            self.assertEqual(edge.run(args)["gate"], "closed")
            args.action = "rollback"
            with self.assertRaisesRegex(ValueError, "executor still present"):
                edge.run(args)
            directories.remove(edge.SOCK)
            self.assertEqual(edge.run(args)["gate"], "old")
            self.assertEqual(files, original)
            self.assertEqual(restarts, [(False, True), (True, False), (False, False), (None, True)])
            self.assertNotIn(edge.USER, switches)
            with self.assertRaisesRegex(ValueError, "already reverted"):
                edge.run(args)


if __name__ == "__main__":
    unittest.main()
