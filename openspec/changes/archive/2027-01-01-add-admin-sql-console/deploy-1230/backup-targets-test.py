"""Synthetic only. No credentials, network, service, live catalog or real backup."""
import copy
import importlib.util
import io
from pathlib import Path
from types import SimpleNamespace
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location("targets", Path(__file__).with_name("backup-targets.py"))
t = importlib.util.module_from_spec(spec)
spec.loader.exec_module(t)
b = t.base
DB = "quantlab_strategy"
BATCH = "targets-sql-abcdef0-7654321-01"
KEY = b"abcdef0123456789" * 4 + b"1234567890abcdef" * 4  # public test vector
ROW = dict(database=DB, schema="public", table="fixture", oid=20010, select=["id", "note"],
           insert=["id", "note"], update=["note"], delete=True, sequence=[], version="1" * 64)
ROOT = Path("/synthetic-only")
MARK = b"synthetic fixture body!"


def plans():
    return {db: [ROW.copy()] if db == DB else [] for db in b.DBS}


def toc(db, tables):
    text = f";     dbname: {db}\n;     Format: CUSTOM\n;     Dumped by pg_dump version: 16.16\n"
    for rel in tables:
        for kind in ("TABLE", "TABLE DATA"):
            oid = 20010 if rel == "public.fixture" else 4567
            text += f'124; 1259 {oid} {kind} {rel.replace(".", " ")} owner\n'
    if db == t.CONTROL:
        text += "88; 1259 45 SEQUENCE ql_console event_seq_seq owner\n"
        text += "89; 0 0 SEQUENCE SET ql_console event_seq_seq owner\n"
    return text.encode()


class Pipe:
    def __init__(self, reading, plain):
        self.stdout = io.BytesIO(plain if reading else b"")
        self.stdin = io.BytesIO()

    def __enter__(self):
        return self

    def __exit__(self, *exc):
        self.stdout.close()
        self.stdin.close()

    def poll(self):
        return 0

    def wait(self, **kw):
        return 0


class Synthetic(unittest.TestCase):
    def test_exact_d9_write_set(self):
        scope = t.approved(plans())
        self.assertEqual(set(t.selected(scope)), {t.CONTROL, DB})
        self.assertEqual(t.selected(scope)[DB],
                         ["public.fixture", "ql_console.instance", "ql_console.receipt"])
        for changes in (dict(schema="auth"), dict(table="backtest_evidence_access"),
                        dict(table="bad*"), dict(schema="mcp", table="clients"),
                        dict(select=["password"]), dict(version="wrong"), dict(delete=False),
                        dict(insert=["other"]), dict(database="other")):
            p = plans()
            p[DB][0].update(changes)
            with self.assertRaises(b.Refused):
                t.approved(p)
        with self.assertRaises(b.Refused):
            t.approved({DB: [ROW]})
        for names in ([], ["*"], ["public.*"], ["a.b\n"]):
            with self.assertRaises(b.Refused):
                t.dump_args(DB, names)
        args = t.dump_args(DB, t.selected(scope)[DB])
        self.assertEqual([x for x in args if x.startswith("--table=")],
                         ["--table=public.fixture", "--table=ql_console.instance", "--table=ql_console.receipt"])
        self.assertIn("--strict-names", args)

    def test_preflight_and_empty_receipts(self):
        scope = t.approved(plans())
        roles = ["sql_ro_" + db[9:] for db in b.DBS] + ["sql_ctl", "sql_rw_strategy"]
        status = dict(server="160016", primary=True, closed=True, roles=sorted(roles))
        actual = dict(scope[DB]["public.fixture"], name="public.fixture", bytes=1000)
        state = dict(empty=True, extra_schema=False)

        def catalog(db, sql):
            if sql == t.STATUS:
                return [status]
            self.assertIn("has_any_column_privilege", sql)
            if db == t.CONTROL:
                self.assertIn("ql_console.workspace", sql)
                return [dict(exists=True, tables=list(t.CONTROL_TABLES)), state["empty"]]
            if db == DB:
                self.assertIn("generation=1", sql)
                self.assertIn("ql_console.receipt", sql)
                return [dict(exists=True, tables=list(t.RECEIPTS)), state["empty"], copy.deepcopy(actual)]
            return [dict(exists=state["extra_schema"], tables=[])]

        with patch.object(t, "query", catalog):
            self.assertEqual(t.scan(scope), (status, 1000))
            for obj, changes in [(status, dict(primary=False, closed=False, roles=roles[:-1])),
                                 (actual, dict(oid=1, role="sql_rw_user", update=[], safe=False, delete=False)),
                                 (state, dict(empty=False, extra_schema=True))]:
                for k, v in changes.items():
                    with patch.dict(obj, {k: v}), self.assertRaises(b.Refused):
                        t.scan(scope)

    def test_toc_and_disk(self):
        names = t.selected(t.approved(plans()))[DB]
        good = toc(DB, names)
        t.check_toc(good, DB, names, [ROW])
        serial = [dict(ROW, sequence=[903])]
        with self.assertRaises(b.Refused):
            t.check_toc(good, DB, names, serial)
        t.check_toc(good + b"48; 1259 903 SEQUENCE public seq owner\n49; 0 0 SEQUENCE SET public seq owner\n",
                    DB, names, serial)
        for bad in (toc(DB, names[:-1]), toc(DB, names + ["other.unapproved"]),
                    toc(t.CONTROL, names), good.replace(b"TABLE DATA", b"OTHER"), good.replace(b"20010", b"20011"),
                    good.replace(b"16.16", b"15.1"), good + b"451; 0 0 BLOB 3 something\n"):
            with self.assertRaises(b.Refused):
                t.check_toc(bad, DB, names, [ROW])
        with patch.object(t.os, "statvfs", return_value=SimpleNamespace(f_bavail=t.RESERVE+100, f_frsize=1)):
            t.room(ROOT, 99)
            with self.assertRaises(b.Refused):
                t.room(ROOT, 100)

    def test_end_to_end_in_memory(self):
        files = {}
        approved = plans()
        wanted = t.selected(t.approved(approved))
        current = []
        status = dict(primary=True, start="test")
        directory = ROOT / BATCH

        def stream(args, reading):
            if reading:
                self.assertIn("pg_dump", args)
                name = args[args.index("-d")+1]
                self.assertEqual(args, t.dump_args(name, wanted[name]))
                return Pipe(True, name.encode() + b"\n" + MARK)
            self.assertEqual(args, ["-i", b.PG, "pg_restore", "--exit-on-error", "--file=/dev/null"])
            return Pipe(False, b"")

        def listing(*args, data):
            self.assertEqual(args, ("exec", "-i", b.PG, "pg_restore", "--list"))
            db = data.splitlines()[0].decode()
            current.append(db)
            return toc(db, wanted[db])

        def read(path, **kw):
            self.assertTrue(kw["private"])
            return files[path], None

        def write(path, data):
            self.assertNotIn(path, files)
            self.assertNotIn(MARK, data)
            files[path] = data

        for obj, method, fake in [(b, "directory", lambda *a, **kw: None), (b, "sync_dir", lambda *a: None),
                                  (b, "verify_locks", lambda fds: self.assertEqual(fds, [3, 4, 5])),
                                  (b, "read_file", read), (b, "write_once", write), (b, "docker", listing),
                                  (t, "location", lambda batch: (directory, KEY)),
                                  (t, "scan", lambda s: (status, 1)), (t, "stream", stream),
                                  (t, "room", lambda *a: None), (t.os.path, "lexists", lambda path: False),
                                  (t.Path, "mkdir", lambda *a, **kw: None)]:
            guard = patch.object(obj, method, fake)
            guard.start()
            self.addCleanup(guard.stop)
        report = t.create(BATCH, approved, [3, 4, 5])
        self.assertEqual(report["snapshot"], "per-database")
        self.assertEqual(current, [t.CONTROL, DB])
        self.assertEqual(t.verify(BATCH, approved), report)
        for path in ("auth", "complete", "index.enc", t.CONTROL + "-0000.enc"):
            with patch.dict(files, {directory / path: b"bad"}), self.assertRaises(b.Refused):
                t.verify(BATCH, approved)
        altered = plans()
        altered[DB][0]["version"] = "2" * 64
        with self.assertRaises(b.Refused):
            t.verify(BATCH, altered)
        with patch.object(t, "location", return_value=(directory, KEY[::-1])), self.assertRaises(b.Refused):
            t.verify(BATCH, approved)
        self.assertEqual(current, [t.CONTROL, DB] * 2)


if __name__ == "__main__":
    unittest.main()

