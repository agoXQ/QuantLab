"""No real credentials, database, Docker, production paths or host services are used."""
import hashlib
import importlib.util
import io
from pathlib import Path
import stat
import tarfile
import tempfile
import unittest
from unittest import mock

spec = importlib.util.spec_from_file_location("backup_console", Path(__file__).with_name("backup-console.py"))
b = importlib.util.module_from_spec(spec)
spec.loader.exec_module(b)
# Public deterministic vectors. Never provision these values or create a production key.
FIXTURE = b"0123456789abcdef" * 4 + b"fedcba9876543210" * 4
BATCH = "sql-abcdef0-1234567-01"
MOUNTPOINT = "/var/lib/docker/volumes/quantlab-production_postgres-data/_data"
DATA_MOUNT = {"Destination": b.PGDATA, "Source": MOUNTPOINT, "Type": "volume",
              "Name": "quantlab-production_postgres-data", "RW": True}


def settings():
    return dict(primary=True, data=b.PGDATA, ssl="off", roles=0, control=0,
                dbs=list(b.DBS), preload="monitor", server_version_num="160016",
                pending=["max_connections"], hba_errors=0, file_errors=1,
                max_live=dict(name="max_connections", setting="80", context="postmaster",
                              source="command line", pending_restart=True),
                max_file=[dict(sourcefile=b.PGDATA + "/postgresql.conf", sourceline=65,
                               name="max_connections", setting="100", applied=False,
                               error="setting could not be applied")])


class Synthetic(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name).resolve()
        self.source = self.root / "example"
        self.source.write_bytes(b"unique fixture marker\n" * 25)
        self.source.chmod(0o640)

    def bundle(self):
        w = b.Writer(BATCH)
        w.file(self.source, "host/example")
        w.record("meta/roles.json", b'{"active":false}\n')
        return w.finish()

    def test_roundtrip(self):
        plain = self.bundle()
        archive, receipt = b.seal(BATCH, FIXTURE, plain)
        self.assertNotIn(b"unique fixture marker", archive + receipt)
        result = b.unseal(BATCH, FIXTURE, archive, receipt)
        self.assertEqual(result["host/example"]["mode"], 0o640)
        self.assertEqual(result["host/example"]["sha256"], hashlib.sha256(self.source.read_bytes()).hexdigest())
        self.assertEqual(len(result), 2)

    def test_bad_input_rejected_before_decryption(self):
        archive, receipt = b.seal(BATCH, FIXTURE, self.bundle())
        with mock.patch.object(b, "cipher", side_effect=AssertionError("decrypted unauthenticated input")):
            for body, mac, batch, key in [
                (archive[:-1], receipt, BATCH, FIXTURE),
                (b"x" + archive[1:], receipt, BATCH, FIXTURE),
                (archive, receipt[:-3], BATCH, FIXTURE),
                (archive, receipt, BATCH + "x", FIXTURE),
                (archive, receipt, BATCH, FIXTURE[64:] + FIXTURE[:64]),
            ]:
                with self.assertRaises(b.Refused):
                    b.unseal(batch, key, body, mac)

    def test_members(self):
        for name in ("../bad", "/bad", ".", "file/..", "file//bad", "file/./bad", "file\\bad", "bad\nname"):
            with self.assertRaises(b.Refused):
                b.valid_name(name)
        w = b.Writer(BATCH)
        w.record("meta/test", b"foo")
        with self.assertRaises(b.Refused):
            w.record("meta/test", b"bar")
        w.finish()
        for name, kind in [("../escape", tarfile.REGTYPE), ("link", tarfile.SYMTYPE), ("link", tarfile.LNKTYPE)]:
            buf = io.BytesIO()
            with tarfile.open(fileobj=buf, mode="w:gz") as tf:
                m = tarfile.TarInfo(name)
                m.type = kind
                tf.addfile(m)
            with self.assertRaises(b.Refused):
                b.verify_manifest(BATCH, buf.getvalue())

    def test_manifest_mismatch(self):
        src = io.BytesIO(self.bundle())
        out = io.BytesIO()
        with tarfile.open(fileobj=src) as original, tarfile.open(fileobj=out, mode="w:gz") as tf:
            for m in original:
                body = original.extractfile(m).read()
                if m.name == "host/example":
                    body = b"z" * len(body)
                tf.addfile(m, io.BytesIO(body))
        with self.assertRaises(b.Refused):
            b.verify_manifest(BATCH, out.getvalue())

    def test_path_guards(self):
        link = self.root / "symlink"
        link.symlink_to(self.source)
        with self.assertRaises((OSError, b.Refused)):
            b.read_file(link)
        sub = self.root / "alias"
        sub.symlink_to(self.root)
        with self.assertRaises((OSError, b.Refused)):
            b.read_file(sub / self.source.name)
        for batch in ("../sql", "/tmp/example", "sql-abcdef0-1234567-00/../", ""):
            with self.assertRaises(b.Refused):
                b.valid_batch(batch)
        copy = self.root / "copy"
        b.write_once(copy, b"public marker")
        self.assertEqual(stat.S_IMODE(copy.stat().st_mode), 0o600)
        with self.assertRaises(FileExistsError):
            b.write_once(copy, b"altered")
        self.assertEqual(copy.read_bytes(), b"public marker")
        self.assertEqual(b.valid_material(FIXTURE + b"\n"), FIXTURE)
        for value in (b"aa", b"A"*128, b"1"*128, FIXTURE[:64]*2):
            with self.assertRaises(b.Refused):
                b.valid_material(value)

    def test_known_startup_difference_only(self):
        pg = settings()
        b.validate_settings(pg)
        for obj, changes in [
            (pg, dict(server_version_num="160015", pending=["max_connections", "port"],
                      file_errors=2, hba_errors=1, max_file=pg["max_file"] * 2)),
            (pg["max_live"], dict(setting="100", context="sighup", name="port",
                                  source="configuration file", pending_restart=False)),
            (pg["max_file"][0], dict(setting="80", sourcefile="/tmp/other", sourceline=66,
                                     applied=True, name="port", error="bad line")),
            (pg, dict(file_errors=0, max_file=[], pending=None))
        ]:
            for field, value in changes.items():
                with self.subTest(field=field, new=value), mock.patch.dict(obj, {field: value}):
                    with self.assertRaises(b.Refused):
                        b.validate_settings(pg)
        args = ["postgres", "-c", "shared_buffers=128MB", "-c", "max_connections=80"]
        self.assertEqual(b.startup_metadata(args)["index"], 4)
        for broken in (args + args, args + ["-N100"], [], ["-c", "max_connections=100"],
                       args + ["-c", "max-connections=90"], ["max_connections=80"]):
            with self.assertRaises(b.Refused):
                b.startup_metadata(broken)

    def test_inventory_with_no_external_commands(self):
        pg = settings()
        seen = set()

        def catalog(db, query):
            if query == b.SETTINGS:
                return [pg]
            if query == b.GLOBAL:
                return [{"spcname": "ql_market", "location": "/ql-market/space"}]
            seen.add(db)
            return [{"schema": "fixture", "acl": None}] if query == b.OBJECTS else [True]

        def docker(*args):
            if args[:2] == ("network", "ls"):
                return b"quantlab-pg-monitor\nquantlab-production_default\n"
            if args[:2] == ("volume", "inspect"):
                self.assertEqual(args[-1], DATA_MOUNT["Name"])
                return b.enc(MOUNTPOINT)
            if args[:2] == ("network", "inspect"):
                value = [dict(Id="example", Name=args[-1], Driver="bridge", Internal=True, IPAM={})]
            else:
                self.assertEqual(args[:3], ("inspect", "--type=container", "-f"))
                field = args[-2][8:-2]
                value = {
                    "State.Running": True, "Image": b.PG_IMAGE, "Id": "fixture",
                    "Args": ["postgres", "-c", "max_connections=80"],
                    "Mounts": [DATA_MOUNT,
                               {"Destination": "/ql-market", "Source": "/srv/quantlab-data/pg-market",
                                "RW": True}],
                    "NetworkSettings.Networks": {"quantlab-pg-monitor": {}, "quantlab-production_default": {}}
                }[field]
            return b.enc(value)

        with mock.patch.object(b, "catalog", catalog), mock.patch.object(b, "docker", docker):
            result = b.inventory()
            self.assertEqual(set(b.DBS), seen)
            self.assertEqual(len(result["networks"]), 2)
            for field, value in (("roles", 1), ("primary", False), ("control", 1), ("ssl", "on")):
                with mock.patch.dict(pg, {field: value}), self.assertRaises(b.Refused):
                    b.inventory()

    def test_volume_source_and_name(self):
        with mock.patch.object(b, "docker", return_value=b.enc(MOUNTPOINT)) as docker:
            self.assertEqual(b.pg_volume([DATA_MOUNT])["mountpoint"], MOUNTPOINT)
            docker.assert_called_once_with("volume", "inspect", "-f", "{{json .Mountpoint}}", b.PG_VOLUME)
            for field, value in (("Name", "other"), ("Destination", "/tmp"), ("RW", False),
                                 ("Source", "/other"), ("Type", "bind")):
                with self.subTest(field=field), self.assertRaises(b.Refused):
                    b.pg_volume([{**DATA_MOUNT, field: value}])
            for mounts in ([], [DATA_MOUNT, DATA_MOUNT]):
                with self.assertRaises(b.Refused):
                    b.pg_volume(mounts)
            for path in ("/unsafe/../other", "//test", "relative", "/"):
                docker.return_value = b.enc(path)
                with self.assertRaises(b.Refused):
                    b.pg_volume([dict(DATA_MOUNT, Source=path)])

    def test_environment_digests_only(self):
        paths = ["/opt/quantlab/.env", "/etc/quantlab-forward/common.env", "/etc/quantlab-mcp/gateway.env"]
        refs = ["EnvironmentFiles=" + p + " (ignore_errors=no)" for p in paths]
        b.environment_files("\n".join(refs))
        for drift in (refs[:-1], refs[::-1], refs * 2, refs + ["EnvironmentFiles=/tmp/more"]):
            with self.assertRaises(b.Refused):
                b.environment_files("\n".join(drift))
        visited = []

        def read(path, **kwargs):
            visited.append(str(path))
            return self.source.read_bytes(), self.source.stat()

        with mock.patch.object(b, "read_file", read):
            original = b.environment_metadata()
            self.assertEqual(visited, paths)
            self.assertNotIn(b"unique fixture marker", b.enc(original))
            self.assertEqual(original[paths[0]]["sha256"], b.sha(self.source.read_bytes()))
            self.assertEqual(original[paths[0]]["mode"], 0o640)
            self.source.chmod(0o600)
            self.assertNotEqual(b.environment_metadata(), original)
            self.source.write_bytes(b"changed")
            self.assertNotEqual(b.environment_metadata()[paths[1]]["sha256"], original[paths[1]]["sha256"])

    def test_compare_authentication_and_drift(self):
        items = {name: b"synthetic" for name in b.required_members()}
        w = b.Writer(BATCH)
        for path, value in items.items():
            w.record(path, value)
        archive, receipt = b.seal(BATCH, FIXTURE, w.finish())
        memory = {"config.tar.gz.enc": archive, "auth.json": receipt,
                  "complete": (b.sha(receipt) + "\n").encode()}
        items["meta/timers"] = b"volatile countdown"

        def capture(probe):
            self.assertIsNone(probe.tar)
            self.assertIsNone(probe.buf)
            for path, value in items.items():
                probe.record(path, value)

        def read(path, **kwargs):
            self.assertTrue(kwargs["private"])
            return memory[path.name], None

        def run():
            return b.compare(BATCH, self.root, FIXTURE, [5, 6, 7])

        with mock.patch.object(b, "directory"), mock.patch.object(b, "read_file", read), \
                mock.patch.object(b, "capture", side_effect=capture) as live, \
                mock.patch.object(b, "verify_locks") as locks, \
                mock.patch.object(b, "write_once", side_effect=AssertionError("compare wrote a file")):
            with mock.patch.dict(memory, {"config.tar.gz.enc": archive[:-1]}), self.assertRaises(b.Refused):
                run()
            live.assert_not_called()
            locks.reset_mock()
            self.assertEqual(set(run()), b.required_members())
            self.assertEqual(locks.call_count, 2)
            for name in ("pg/pg_hba.conf", "meta/environment.json", "meta/containers.json", "meta/web.json",
                         "host/opt/quantlab/bin/gateway", "web/index.html", "web/added.js"):
                with self.subTest(name=name), mock.patch.dict(items, {name: b"unexpected"}):
                    with self.assertRaisesRegex(b.Refused, "^source metadata drift$"):
                        run()

    def test_pg_settings_and_guards(self):
        pg = {"hba": b.PGDATA + "/pg_hba.conf", "config": b.PGDATA + "/postgresql.conf",
              "ident": b.PGDATA + "/pg_ident.conf", "sources": []}
        contents = b"synthetic\n"

        def docker(*args):
            self.assertIn(args[4], ("cat", "sh"))
            return (contents if args[4] == "cat"
                    else f"70 70 600 {len(contents)} 0 42\n".encode())

        with mock.patch.object(b, "docker", docker):
            w = b.Writer(BATCH)
            b.pg_configuration(w, pg)
            result = b.verify_manifest(BATCH, w.finish())
            self.assertIn("pg/pg_hba.conf", result)
            for patch in ({"sources": ["/etc/other"]}, {"config": b.PGDATA + "/../test.conf"}):
                w = b.Writer(BATCH)
                with mock.patch.dict(pg, patch), self.assertRaises(b.Refused):
                    b.pg_configuration(w, pg)
                w.finish()
            contents = b"include_dir 'hba.d'\n"
            w = b.Writer(BATCH)
            with self.assertRaises(b.Refused):
                b.pg_configuration(w, pg)
            w.finish()

    def test_readback_requires_complete_authenticated_members(self):
        w = b.Writer(BATCH)
        required = b.required_members()
        self.assertTrue({"meta/acl-quantlab_platform.json", "meta/gateway.unit", "meta/user.properties",
                         "pg/pg_hba.conf", "host/opt/quantlab/logging/compose.db-monitor.yaml",
                         "host/etc/nginx/conf.d/quantlab.conf"}.issubset(required))
        for name in sorted(required):
            w.record(name, b"synthetic")
        archive, receipt = b.seal(BATCH, FIXTURE, w.finish())
        memory = {"config.tar.gz.enc": archive, "auth.json": receipt,
                  "complete": (b.sha(receipt) + "\n").encode()}

        def read(path, **kwargs):
            self.assertTrue(kwargs["private"])
            return memory[path.name], None

        incomplete = self.bundle()
        with mock.patch.object(b, "directory"), mock.patch.object(b, "read_file", read):
            self.assertEqual(set(b.readback(BATCH, self.root, FIXTURE, complete=True)), required)
            memory["complete"] = b"partial"
            with self.assertRaises(b.Refused):
                b.readback(BATCH, self.root, FIXTURE, complete=True)
            memory["config.tar.gz.enc"], memory["auth.json"] = b.seal(BATCH, FIXTURE, incomplete)
            with self.assertRaises(b.Refused):
                b.readback(BATCH, self.root, FIXTURE)


    def test_synthetic_metadata(self):
        # Fail on a role, table or network change before the backup is published.
        self.assertEqual(b.stable_digest({"b": 1, "a": 2}), b.stable_digest({"a": 2, "b": 1}))
        with self.assertRaises(b.Refused):
            b.match_state({"hba": 1}, {"hba": 2})
        for fdlist in ([], [1, 2, 3], [5, 5, 6]):
            with self.assertRaises(b.Refused):
                b.verify_locks(fdlist)


if __name__ == "__main__":
    unittest.main()
