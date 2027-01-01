#!/usr/bin/env python3
"""Offline. Only a disposable fixture tree is written. No host entry point."""
from contextlib import ExitStack
import importlib.util
import json
import os
from pathlib import Path
import stat
import tempfile
from types import SimpleNamespace
import unittest
from unittest.mock import Mock, patch


HERE = Path(__file__).resolve().parent


def load(name):
    spec = importlib.util.spec_from_file_location(name, HERE / (name + ".py"))
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    return mod


web = load("web-host")
b = load("backup-console")


class Package(unittest.TestCase):
    def test_archived_manifest_and_candidate(self):
        exports = json.loads((HERE / "market-exports.json").read_text())["QuantLab-FE"]
        self.assertEqual(exports["commit"][:7], "dd67624")
        self.assertEqual(exports["buildRun"], 10)
        raw = (Path(exports["build"]) / exports["file"]).read_bytes()
        with self.assertRaises(ValueError):
            web.unpack(raw + b"modified", web.PACKAGE)
        new = {name: web.sha(value) for name, value in web.unpack(raw, web.PACKAGE).items()}
        previous = HERE.parents[1] / "align-stock-directory/evidence/release/reverse.sha256"
        old = {line[66:]: line[:64] for line in previous.read_text().splitlines()}
        self.assertEqual(web.manifest(old), web.PRIOR)
        forward, rollback = web.blend(old, new)
        self.assertEqual(web.manifest(forward), web.MERGED)
        self.assertEqual(web.manifest(rollback), web.RESTORE)
        self.assertEqual(len(forward) - len(new), 1432)
        self.assertEqual(len(rollback) - len(old), 75)
        self.assertEqual(rollback["index.html"], old["index.html"])
        self.assertEqual(forward["index.html"], new["index.html"])
        self.assertEqual(web.sha((HERE / "backup-console.py").read_bytes()), web.PIN)

    def test_unsafe_names(self):
        for name in ("", ".", "/file", "../x", "assets/../index.html", "assets//x", "./index.html",
                     "assets/x\nother", "assets/x\\name", "assets/./index"):
            with self.subTest(name=name), self.assertRaises(ValueError):
                web.valid(name)

    def test_collision_or_missing_non_asset(self):
        for files in ({"index.html": b"new", "assets/common.js": b"foreign"},
                      {"index.html": b"new", "favicon.ico": b"unexpected"},
                      {"index.html": b"old"}):
            with self.assertRaises(ValueError):
                web.blend({"index.html": b"old", "assets/common.js": b"saved"}, files)


class SimulatedSwitch(unittest.TestCase):
    def setUp(self):
        stack = ExitStack()
        self.addCleanup(stack.close)
        root = Path(stack.enter_context(tempfile.TemporaryDirectory(prefix="sql-web-fixture-"))).resolve()
        self.root = root
        releases = root / "releases"
        releases.mkdir()
        old = {"index.html": b"original", "assets/legacy.js": b"legacy", "favicon.svg": b"kept"}
        new = {"index.html": b"current", "assets/latest.js": b"latest", "favicon.svg": b"kept"}
        merged, reverse = web.blend(old, new)
        replacements = dict(CURRENT=root / "current", RELEASES=releases,
                            OLD=releases / "prior", NEW=releases / web.BATCH,
                            REVERSE=releases / (web.BATCH + "-rollback"), PRIOR=web.summary(old),
                            MERGED=web.summary(merged), RESTORE=web.summary(reverse),
                            unpack=Mock(return_value=new), authenticate=Mock(return_value=b"test-only-key"))
        for name, value in replacements.items():
            stack.enter_context(patch.object(web, name, value))
        self.assertTrue(web.OLD.is_relative_to(root) if hasattr(Path, "is_relative_to") else root in web.OLD.parents)
        self.assertTrue(root in web.NEW.parents and root in web.REVERSE.parents)
        web.OLD.mkdir()
        (web.OLD / "assets").mkdir()
        for d in (web.OLD, web.OLD / "assets"):
            d.chmod(0o755)
        for name, value in old.items():
            (web.OLD / name).write_bytes(value)
            (web.OLD / name).chmod(0o644)
        web.CURRENT.symlink_to("releases/prior")
        backup = root / "backups"
        backup.mkdir()
        self.args = SimpleNamespace(action="stage", batch=web.BATCH, package=root / "web.tar.gz",
                                    sha256=web.PACKAGE, lock_fds=[7, 8, 9])
        self.args.package.write_bytes(b"package")
        real_lstat = Path.lstat
        def simulated_stat(p):
            s = real_lstat(p)
            return SimpleNamespace(st_uid=0, st_gid=0, st_mode=s.st_mode, st_dev=s.st_dev,
                                   st_ino=s.st_ino, st_nlink=s.st_nlink)
        def read_file(p, **kwargs):
            self.assertIn(root, p.parents)
            return p.read_bytes(), simulated_stat(p)
        def directory(p, private=False):
            self.assertTrue(p.is_dir() and p.resolve() == p and (root == p or root in p.parents))
            if private:
                self.assertEqual(stat.S_IMODE(p.stat().st_mode), 0o700)
        stack.enter_context(patch.object(Path, "lstat", simulated_stat))
        stack.enter_context(patch.object(web.socket, "gethostname", lambda: "fixture"))
        self.api = SimpleNamespace(HOST="fixture", ROOT=backup, directory=directory, read_file=read_file,
                                   enc=b.enc, sync_dir=Mock(), write_once=b.write_once, verify_locks=Mock())
        self.old_id = web.identity(web.OLD)

    def perform(self, action):
        self.args.action = action
        return web.run(self.api, self.args)

    def test_switch_and_restore(self):
        result = self.perform("stage")
        self.assertEqual(result["active"], str(web.OLD))
        self.assertEqual(web.CURRENT.resolve(), web.OLD)
        with self.assertRaises(ValueError):
            self.perform("stage")
        released = self.perform("switch")
        self.assertEqual(web.CURRENT.resolve(), web.NEW)
        self.assertEqual(self.perform("check"), released)
        self.assertEqual((web.CURRENT / "assets/legacy.js").read_bytes(), b"legacy")
        self.assertEqual((web.CURRENT / "index.html").read_bytes(), b"current")
        with self.assertRaises(ValueError):
            self.perform("switch")
        restored = self.perform("rollback")
        self.assertEqual(web.CURRENT.resolve(), web.REVERSE)
        self.assertEqual(self.perform("check"), restored)
        self.assertEqual((web.CURRENT / "index.html").read_bytes(), b"original")
        self.assertEqual((web.CURRENT / "assets/latest.js").read_bytes(), b"latest")
        self.assertEqual(web.identity(web.OLD), self.old_id)
        self.assertEqual(web.summary(web.tree(self.api, web.OLD, web.PRIOR)), web.PRIOR)
        with self.assertRaises(ValueError):
            self.perform("rollback")

    def test_foreign_content_blocks_switch(self):
        self.perform("stage")
        (web.NEW / "index.html").write_bytes(b"foreign")
        with self.assertRaises(ValueError):
            self.perform("switch")
        self.assertEqual(web.CURRENT.resolve(), web.OLD)

    def test_symlink_and_hardlink_refused(self):
        old = web.OLD / "assets/legacy.js"
        injected = web.OLD / "assets/injected.js"
        injected.symlink_to(old)
        with self.assertRaises(ValueError):
            self.perform("stage")
        injected.unlink()
        os.link(old, self.root / "other-file")
        with self.assertRaises(ValueError):
            self.perform("stage")
        self.assertFalse(web.NEW.exists())

    def test_link_drift_blocks_rollback(self):
        self.perform("stage")
        self.perform("switch")
        another = self.root / "other-link"
        another.symlink_to(web.NEW)
        os.replace(another, web.CURRENT)
        with self.assertRaises(ValueError):
            self.perform("rollback")
        self.assertEqual(web.CURRENT.resolve(), web.NEW)

    def test_lost_lock_at_commit(self):
        self.perform("stage")
        self.api.verify_locks.side_effect = [None, None, ValueError("lost lock")]
        with self.assertRaisesRegex(ValueError, "lost lock"):
            self.perform("switch")
        self.assertEqual(web.CURRENT.resolve(), web.OLD)
        self.api.verify_locks.side_effect = None
        with self.assertRaises(ValueError):
            self.perform("switch")

    def test_manifest_authentication(self):
        self.perform("stage")
        receipt = self.api.ROOT / ("sql-web-" + web.BATCH) / "staged"
        receipt.write_bytes(receipt.read_bytes().replace(b"prior", b"other"))
        with self.assertRaises(ValueError):
            self.perform("switch")
        self.assertEqual(web.CURRENT.resolve(), web.OLD)


if __name__ == "__main__":
    unittest.main()
