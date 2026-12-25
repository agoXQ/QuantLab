import unittest
import tempfile
import sqlite3
import time
import service
import monitor
import board


class Faults(unittest.TestCase):
    def test_failed_commit_replay_and_retention(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = tmp + "/m.db"
            db = monitor.open_db(path)
            db.execute("PRAGMA max_page_count=16")
            rows = [["a", i, i, str(i), 1000000, 1] for i in range(1, 4000)]
            rows.append(["a", 4000, 5000, "0", 0, 0])
            with self.assertRaises(sqlite3.OperationalError):
                monitor.ingest(db, "db", rows, 5000)
            db.close()
            db = monitor.open_db(path)
            self.assertEqual(monitor.cursor(db, "db"), ("", 0))
            self.assertEqual(db.execute("select count(*) from events").fetchone()[0], 0)
            monitor.ingest(db, "db", rows, 5000)
            self.assertEqual(monitor.cursor(db, "db"), ("a", 4000))
            service.collect(db, [], 28 * 3600, True)
            self.assertEqual(db.execute("select count(*) from events").fetchone()[0], 0)

    def test_source_failure_recovery(self):
        db = monitor.open_db(":memory:")

        def no_data(*args):
            raise TimeoutError()

        service.collect(db, ["db"], 0, True, no_data)
        self.assertEqual(
            board.read(db, ["db"], {}, 0)["capacity"]["state"], "unavailable"
        )
        now = time.time()

        def healthy(name, sql):
            if "ql_events" in sql:
                return [["boot", 0, int(now * 1e6), "0", 0, 0]]
            return [
                dict(
                    tableId="4",
                    schema="public",
                    name="t",
                    leaf="4",
                    epoch="a",
                    rows=1,
                    bytes=8192,
                    dataBytes=8192,
                    indexBytes=0,
                    counters=[0] * 5,
                )
            ]

        service.collect(db, ["db"], now, True, healthy)
        self.assertEqual(
            board.read(db, ["db"], {}, time.time())["capacity"]["state"], "ok"
        )
        service.collect(db, ["db"], now + 360, True, no_data)
        data = board.read(db, ["db"], {}, now + 360)
        self.assertEqual(data["capacity"]["state"], "partial")
        self.assertEqual(data["tables"][0]["bytes"], "8192")
        self.assertEqual(data["slow"]["state"], "partial")

    def test_unsupported_chunks(self):
        self.assertIn("timescaledb", monitor.snapshot(True))
        self.assertIn("unsupported", monitor.snapshot(True))
        db = monitor.open_db(":memory:")
        monitor.sample(
            db,
            "db",
            0,
            0,
            [
                dict(
                    schema="public",
                    tableId="1",
                    name="chunked",
                    unsupported=True,
                    bytes=0,
                )
            ],
        )
        data = board.read(db, ["db"], {}, 0)
        self.assertIsNone(data["tables"][0]["bytes"])
        self.assertEqual(data["capacity"]["reason"], "UNSUPPORTED_CHUNKS")

    def test_measured_minutes(self):
        db = monitor.open_db(":memory:")
        for i in range(16):
            monitor.sample(
                db,
                "db",
                i * 60,
                i * 60 + (30 if i == 0 else 0),
                [
                    dict(
                        tableId="1",
                        schema="public",
                        name="x",
                        leaf="1",
                        epoch="v",
                        rows=1,
                        counters=[2 * i, 0, 0, 0, 0],
                    )
                ],
            )
        self.assertAlmostEqual(
            board.read(db, ["db"], {}, 900)["tables"][0]["scansPerMin"], 30 / 14.5
        )

    def test_lost_ring(self):
        db = monitor.open_db(":memory:")
        for t in range(0, 905, 5):
            monitor.ingest(db, "db", [["boot", t, t * 1000000, "0", 0, 0]], t * 1000000)
        monitor.ingest(
            db,
            "db",
            [["boot", 20000, 905000000, "0", 0, 18446744073709551615]],
            905000000,
        )
        self.assertEqual(board.read(db, ["db"], {}, 905)["slow"]["state"], "partial")

    def test_missing_middle(self):
        db = monitor.open_db(":memory:")
        for i in (0, 1, 2, 4, 5):
            monitor.sample(
                db,
                "db",
                i * 60,
                i * 60,
                [
                    dict(
                        schema="public",
                        name="t",
                        tableId="1",
                        leaf="a",
                        rows=1,
                        epoch="v",
                        counters=[i, 0, 0, 0, 0],
                    )
                ],
            )
        points = board.read(db, ["db"], {"tableId": "1"}, 300)["trend"]
        self.assertEqual([p["scansPerMin"] for p in points], [1, 1, None, 1])

    def test_missing_source(self):
        db = monitor.open_db(":memory:")
        monitor.ingest(db, "db", [["a", 0, 0, "0", 0, 0]], 0)
        for i in range(1, 181):
            monitor.ingest(db, "db", [["a", i, 5000000 * i, "0", 0, 0]], 5000000 * i)
        self.assertEqual(board.read(db, ["db"], {}, 900)["slow"]["state"], "ok")

        def timeout(*args):
            raise TimeoutError()

        service.collect(db, ["db"], 905, False, timeout)
        self.assertEqual(board.read(db, ["db"], {}, 906)["slow"]["state"], "partial")
        monitor.ingest(db, "db", [["a", 182, 910000000, "0", 0, 0]], 910000000)
        self.assertEqual(board.read(db, ["db"], {}, 911)["slow"]["state"], "ok")
