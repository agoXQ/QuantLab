import unittest
import os
import json
import subprocess
import monitor as m


class Monitor(unittest.TestCase):
    def test_pg(self):
        self.assertRegex(os.environ["QL_PG_TEST"], r"^ql-monitor-fixture-[0-9]+$")

        def sql(cmd):
            return subprocess.check_output(
                [
                    "docker",
                    "exec",
                    "-i",
                    os.environ["QL_PG_TEST"],
                    "psql",
                    "-XAtq",
                    "-v",
                    "ON_ERROR_STOP=1",
                    "-U",
                    "postgres",
                ],
                input=cmd,
                text=True,
            )

        sql(
            """CREATE TABLE IF NOT EXISTS trades(k int) PARTITION BY LIST(k);
        CREATE TABLE IF NOT EXISTS p1 PARTITION OF trades FOR VALUES IN(1);
        CREATE TABLE IF NOT EXISTS p2 PARTITION OF trades FOR VALUES IN(2);
        CREATE TABLE IF NOT EXISTS orders(k int);
        TRUNCATE trades; INSERT INTO trades VALUES (1),(2); ANALYZE trades;"""
        )
        rows = [json.loads(x) for x in sql(m.snapshot(True)).splitlines()]
        self.assertEqual({x["name"] for x in rows}, {"trades", "orders"})
        total = int(
            sql("select pg_total_relation_size('p1')+pg_total_relation_size('p2')")
        )
        self.assertGreater(total, 0)
        self.assertEqual(sum(x["bytes"] for x in rows if x["name"] == "trades"), total)
        self.assertNotIn("count(*)", m.snapshot(True).lower())
        self.assertNotIn("pg_table_size", m.snapshot(False))

    def test_single_size_read(self):
        self.assertNotIn("pg_total_relation_size", m.snapshot(True))
        self.assertEqual(m.snapshot(True).count("pg_table_size("), 1)
        self.assertEqual(m.snapshot(True).count("pg_indexes_size("), 1)

    def test_growth(self):
        self.assertEqual(m.capacity([(1, 8 << 30), (2, 10 << 30)]), 2 << 30)
        self.assertIsNone(m.capacity([(1, 1)]))

    def test_activity(self):
        points = [
            (
                60 * i,
                {
                    "a": [i, 2 * i, 3 * i, 0, 0],
                    "b": [i, 6 * i, 0, min(i, 12), min(i, 3)],
                },
            )
            for i in range(16)
        ]

        def rates(p):
            return m.activity(p, 15)[0]

        self.assertEqual(rates(points), [30, 120, 45, 12, 3])
        self.assertEqual(rates([(t, points[0][1]) for t, _ in points]), [0] * 5)
        for p in (
            points[1:],
            points[::-1],
            points[:8] + [(480, points[0][1])] + points[9:],
            points[:-1] + [(900, {})],
        ):
            self.assertIsNone(rates(p))
        self.assertIsNone(m.activity(points[:2] + points[3:], 15)[1][1][1])

    def test_slow(self):
        rows = [
            (i * 1000000, "f", us, None)
            for i, us in enumerate([999999, 1000000, 2000000, 4000000])
        ]
        result = m.slow(rows + [], 0, 3000000)
        self.assertEqual(len(result), 1)
        self.assertEqual(
            [result[0][k] for k in ("count", "totalMs", "avgMs", "maxMs")],
            [2, 3000, 1500, 2000],
        )
        self.assertEqual(m.slow(rows, 0, 1000000), [])

    def test_replay(self):
        db = m.open_db(":memory:")
        batch = [["epoch", 1, 1, "10", 1000000, 1]]
        for _ in range(2):
            m.ingest(db, "db", batch, 2)
        self.assertEqual(db.execute("select count(*) from events").fetchone()[0], 1)
        self.assertEqual(m.cursor(db, "db"), ("epoch", 1))

    def test_board(self):
        import board

        db = m.open_db(":memory:")
        for i in range(16):
            row = dict(
                tableId="1",
                name="orders",
                schema="public",
                epoch="x",
                leaf="1",
                rows=3,
                counters=[i, 0, 0, i, 0],
            )
            if i % 5 == 0:
                row.update(bytes=100 + i, indexBytes=20, dataBytes=80 + i)
            m.sample(db, "db", i * 60, i * 60, [row])
        data = board.read(db, ["db"], {}, 900)
        self.assertEqual(data["tables"][0]["growth"], "15")
        self.assertEqual(data["tables"][0]["scansPerMin"], 1)
        self.assertEqual(data["slow"]["state"], "unavailable")
        for q in (
            {"window": "2h"},
            {"database": "x"},
            {"sql": "raw"},
            {"tableSort": "sql"},
            {"tablePage": 0},
        ):
            with self.assertRaises(ValueError):
                board.read(db, ["db"], q, 900)
        db.execute("delete from samples where slot=300")
        data = board.read(db, ["db"], {}, 900)
        self.assertIsNone(data["tables"][0]["scansPerMin"])
        self.assertEqual(data["activity"]["state"], "partial")
        self.assertEqual(data["tables"][0]["bytes"], "115")

    def test_metrics(self):
        import board

        with self.assertRaises(ValueError):
            board.metrics({}, "arbitrary_sql")
        result = board.metrics(
            {"tables": [{"name": "a", "schema": "s", "bytes": "120", "tableId": "4"}]},
            "bytes",
        )
        self.assertEqual(result[0][1], 120)

    def test_pagination(self):
        import board

        db = m.open_db(":memory:")
        rows = [
            dict(
                tableId=str(i),
                name="a" + str(i),
                schema="public",
                epoch="x",
                leaf=str(i),
                rows=i,
                counters=[0] * 5,
                bytes=i,
                indexBytes=0,
                dataBytes=i,
            )
            for i in range(60)
        ]
        m.sample(db, "db", 0, 0, rows)
        r = board.read(db, ["db"], {"tablePage": 2}, 0)
        self.assertEqual([int(x["bytes"]) for x in r["tables"]], list(range(9, -1, -1)))
        r = board.read(db, ["db"], {"tableSort": "scans"}, 0)
        self.assertEqual(r["tables"], [])

    def test_overflow_restart(self):
        import board

        db = m.open_db(":memory:")
        m.ingest(db, "db", [["epoch", 0, 0, "0", 0, 0]], 0)
        for t in range(5, 905, 5):
            m.ingest(db, "db", [["epoch", t, t * 1000000, "0", 0, 0]], t * 1000000)
        self.assertEqual(board.read(db, ["db"], {}, 900)["slow"]["state"], "ok")
        m.ingest(db, "db", [["epoch", 901, 905000000, "0", 0, 1]], 905000000)
        self.assertEqual(board.read(db, ["db"], {}, 905)["slow"]["state"], "partial")
        m.ingest(db, "db", [["next", 0, 910000000, "0", 0, 0]], 910000000)
        self.assertEqual(m.cursor(db, "db"), ("next", 0))
        self.assertEqual(board.read(db, ["db"], {}, 950)["slow"]["state"], "partial")

    def test_reset(self):
        import board

        db = m.open_db(":memory:")
        for i in range(25):
            row = dict(
                tableId="1",
                name="orders",
                schema="public",
                epoch=str(int(i >= 9)),
                leaf="1",
                rows=3,
                counters=[i, 0, 0, i, 0],
                bytes=i,
                indexBytes=0,
                dataBytes=i,
            )
            m.sample(db, "db", 60 * i, 60 * i, [row])
        self.assertIsNone(board.read(db, ["db"], {}, 900)["tables"][0]["scansPerMin"])
        self.assertEqual(
            board.read(db, ["db"], {}, 1440)["tables"][0]["scansPerMin"], 1
        )
