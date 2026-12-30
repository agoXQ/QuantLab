"""Small, disposable, offline PG16 integration fixture. Run directly with Python."""
import re
import secrets
import subprocess as sp
import time
import unittest

import moves
from test_moves import TABLES, locations


INIT = """
CREATE TABLESPACE ql_market LOCATION '/ql-market/space';
CREATE SCHEMA market_ingest;
CREATE SCHEMA breadth_feed;
SET search_path=market_ingest;
CREATE TABLE stock_daily_metric(source text, trade_date date, ts_code text, pe numeric,
 PRIMARY KEY(source,trade_date,ts_code));
CREATE INDEX idx_stock_daily_metric_symbol_date ON stock_daily_metric(source,ts_code,trade_date DESC);
CREATE TABLE daily_price(source text,dataset text,trade_date date,ts_code text,close numeric,
 PRIMARY KEY(source,dataset,trade_date,ts_code));
CREATE INDEX idx_daily_price_symbol_date ON daily_price(source,dataset,ts_code,trade_date DESC);
CREATE TABLE sector_member(source text,trade_date date,ts_code text,con_code text,name text,
 PRIMARY KEY(source,trade_date,ts_code,con_code));
CREATE INDEX idx_sector_member_chart_day_cover ON sector_member(con_code,trade_date,source,ts_code)
 WHERE source='daoshare';
CREATE VIEW breadth_feed.sector_member AS SELECT trade_date,ts_code FROM sector_member;
CREATE VIEW breadth_feed.daily_price AS SELECT trade_date,ts_code FROM daily_price;
"""
ROWS = """
SET search_path=market_ingest;
INSERT INTO stock_daily_metric VALUES ('daoshare','{day}','A',10.2);
INSERT INTO daily_price VALUES ('daoshare','daily','{day}','A',5.25);
INSERT INTO sector_member VALUES ('daoshare','{day}','S','A',
 (SELECT string_agg(md5(i::text),'') FROM generate_series(1,800) i));
"""
OBJECTS = {17073:'stock_daily_metric',17078:'stock_daily_metric_pkey',
           17080:'idx_stock_daily_metric_symbol_date',17064:'daily_price',
           17070:'daily_price_pkey',17072:'idx_daily_price_symbol_date',
           17118:'sector_member',17123:'sector_member_pkey',18721:'idx_sector_member_chart_day_cover'}


def docker(*args, **kwargs):
    return sp.run(["docker", *args], text=True, capture_output=True, timeout=40, **kwargs)


class Lab(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.name = "ql-core-moves-" + secrets.token_hex(6)
        launch = docker("run", "--pull=never", "--rm", "-d", "--network", "none",
                        "--name", cls.name, "--memory=512m", "--cpus=1",
                        "--tmpfs", "/ql-market:rw,size=48m", "--tmpfs",
                        "/var/lib/postgresql/data:rw,size=196m",
                        "-e", "POSTGRES_HOST_AUTH_METHOD=trust", "-e", "POSTGRES_DB=ql_moves_lab",
                        "postgres:16", "-c", "shared_buffers=16MB", check=True)
        cls.cid = launch.stdout.strip()
        cls.addClassCleanup(docker, "stop", "-t", "5", cls.cid, check=True)
        for _ in range(120):
            if not docker("exec", cls.cid, "pg_isready", "-h", "127.0.0.1", "-U", "postgres").returncode:
                break
            time.sleep(.25)
        else:
            raise RuntimeError("PG16 lab did not start")
        docker("exec", cls.cid, "install", "-d", "-m", "700", "-o", "postgres", "-g", "postgres",
               "/ql-market/space", check=True)
        cls.cmd = ["exec", "-i", cls.cid, "psql", "-XqAt", "-v", "ON_ERROR_STOP=1",
                   "-U", "postgres", "-d", "ql_moves_lab"]

    def query(self, body, error=None):
        result = docker(*self.cmd, input=body)
        if error is None:
            self.assertEqual(result.returncode, 0, result.stderr)
        else:
            self.assertNotEqual(result.returncode, 0, "expected refusal: " + error)
            self.assertIn(error, result.stderr)
        return result.stdout.strip()

    def setUp(self):
        self.query("DROP SCHEMA IF EXISTS breadth_feed, market_ingest CASCADE; "
                   "DROP TABLESPACE IF EXISTS ql_market;\n" + INIT + ROWS.format(day="2026-01-01"))
        self.ids = {}
        for row in self.query("""SELECT oid,relname,reltoastrelid FROM pg_class
            WHERE relnamespace='market_ingest'::regnamespace""").splitlines():
            oid, name, toast = row.split("|")
            prod = next(k for k, v in OBJECTS.items() if v == name)
            self.ids[prod] = int(oid)
            if name in TABLES:
                self.ids[dict(zip(TABLES, (17076,17068,17121)))[name]] = int(toast)
        self.ids[16385] = int(self.query("SELECT oid FROM pg_database WHERE datname=current_database();"))
        self.ids[25822] = int(self.query("SELECT oid FROM pg_tablespace WHERE spcname='ql_market';"))
        self.expected = self.witness()

    def fixture(self, code):
        # Only test SQL in a disposable container receives the lab catalog identities.
        names = code.replace("quantlab_market_data", "ql_moves_lab")
        return re.sub(r"\b\d{5}\b", lambda m: str(self.ids.get(int(m[0]), m[0])), names)

    def witness(self):
        return {name: self.query("SELECT count(*)::text||':'||"
                "coalesce(sum(hashtextextended(r::text,42)::numeric),0)::text FROM market_ingest."
                + name + " r;") for name in TABLES}

    def assert_state(self, prefix):
        rows = self.query("""SELECT oid,CASE WHEN reltablespace=0 THEN 1663 ELSE reltablespace END
                              FROM pg_class WHERE relnamespace='market_ingest'::regnamespace""")
        actual = dict(tuple(map(int, r.split("|"))) for r in rows.splitlines())
        self.assertEqual(actual, {self.ids[k]:self.ids.get(v,v) for k,v in locations(prefix).items()})

    def move(self, step, reverse=False):
        return self.fixture(moves.sql(step, reverse, self.expected))

    def test_steps(self):
        self.assert_state(0)
        for step in range(1, 6):
            self.query(self.move(step))
            self.assert_state(step)
            self.assertEqual(self.witness(), self.expected)

    def test_atomic(self):
        for n, name in enumerate(("idx_stock_daily_metric_symbol_date", "idx_daily_price_symbol_date"),1):
            sql = self.move(n)
            self.assertIn("ALTER INDEX market_ingest." + name, sql)
            self.query(sql.replace("ALTER INDEX market_ingest." + name,
                                   "ALTER INDEX market_ingest.intentional_failure"), "intentional_failure")
            self.assert_state(n-1)
            self.query(sql)

    def test_guard(self):
        self.query(moves.sql(1, False, self.expected), "target mismatch")
        self.query(self.move(2), "catalog mismatch")
        self.query("UPDATE market_ingest.stock_daily_metric SET pe=17;")
        self.query(self.move(1), "data mismatch")
        self.assert_state(0)

    def test_busy(self):
        with sp.Popen(["docker", *self.cmd], stdin=sp.PIPE, stdout=sp.PIPE, text=True) as reader:
            try:
                reader.stdin.write("BEGIN; SELECT count(*) FROM market_ingest.stock_daily_metric;\n")
                reader.stdin.flush()
                self.assertEqual(reader.stdout.readline().strip(), "1")
                self.query(self.move(1), "could not obtain lock")
            finally:
                reader.stdin.close()
                reader.wait(timeout=8)
        self.assert_state(0)

    def verify(self, prefix, prior=None):
        result = self.query(self.fixture(moves.verify_sql(prefix, prior)))
        self.assertEqual(len(result.splitlines()), 3)
        self.assertEqual([s.split("|")[0] for s in result.splitlines()], list(TABLES))
        return result

    def test_increment(self):
        baseline = self.verify(0)
        self.assertFalse(moves.increment(baseline, baseline))
        for step in range(1, 6):
            result = self.query(self.move(step))
            self.assertEqual(len(result.split("|")), 8)
            self.assertEqual(self.verify(step), baseline)
        self.query(ROWS.format(day="2026-01-02"))
        updated = self.verify(5)
        self.assertTrue(moves.increment(baseline, updated))
        self.assertEqual(self.verify(5, {t: "2026-01-01" for t in TABLES}), baseline)
        self.query("DROP VIEW breadth_feed.daily_price;")
        self.query(self.fixture(moves.verify_sql(5)), "daily_price")

    def test_catalog_drift(self):
        self.query("CREATE INDEX unexpected ON market_ingest.daily_price(close);")
        self.query(self.fixture(moves.verify_sql(0)), "catalog mismatch")

    def test_reverse(self):
        for step in range(1, 6):
            self.query(self.move(step))
        self.query(ROWS.format(day="2026-01-02"))
        latest = self.verify(5)
        try:
            stale = self.move(5, True)
        except ValueError:
            self.fail("approved reverse action unavailable")
        self.query(stale, "data mismatch")
        self.assert_state(5)
        self.expected = self.witness()
        self.query(self.move(4, True), "catalog mismatch")
        for step in reversed(range(1, 6)):
            self.query(self.move(step, True))
            self.assert_state(step - 1)
            self.assertEqual(self.verify(step - 1), latest)
            self.assertEqual(self.witness(), self.expected)

    def test_connection_lost(self):
        # Disconnect only our own disposable session. The caller cannot infer commit
        # from a psql non-zero exit and must use a new connection to examine placement.
        disconnect = "SELECT pg_terminate_backend(pg_backend_pid());"
        baseline = self.verify(0)
        self.query(self.move(1).replace("COMMIT;", disconnect), "terminating connection")
        self.assertEqual(self.verify(0), baseline)
        self.query(self.move(1) + disconnect, "terminating connection")
        self.assertEqual(self.verify(1), baseline)
        self.query(self.move(1), "catalog mismatch")
        self.assert_state(1)
        self.query(self.move(2))
        self.query(self.move(3))
        self.query(self.move(4).replace("COMMIT;", disconnect), "terminating connection")
        self.assertEqual(self.verify(3), baseline)
        self.assert_state(3)


if __name__ == "__main__":
    unittest.main(verbosity=2)
