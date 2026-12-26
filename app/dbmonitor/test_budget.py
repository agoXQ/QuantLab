import os
import subprocess
import json
import unittest
import monitor


class Budget(unittest.TestCase):
    def test_relation_reads(self):
        # No aggregate or sort of all index statistics just to get scans.
        fixture = os.environ["QL_PG_TEST"]
        self.assertRegex(fixture, r"^ql-monitor-fixture-\d+$")
        cmd = [
            "docker",
            "exec",
            "-i",
            fixture,
            "psql",
            "-U",
            "postgres",
            "-XAtq",
            "-v",
            "ON_ERROR_STOP=1",
        ]
        sql = """BEGIN;
        CREATE TABLE measured(a int primary key);
        INSERT INTO measured SELECT generate_series(1,5000);
        ANALYZE measured;
        SET enable_seqscan=off;
        SELECT a FROM measured WHERE a=2;
        SELECT pg_stat_force_next_flush();
        COMMIT;
        """
        subprocess.run(cmd, input=sql, text=True, stdout=subprocess.DEVNULL, check=True)
        try:
            for size in [True, False]:
                statement = monitor.snapshot(size)
                rows = subprocess.check_output(cmd, input=statement, text=True)
                row = next(
                    r
                    for r in map(json.loads, rows.splitlines())
                    if r["name"] == "measured"
                )
                self.assertEqual(row["counters"][1], 1)
                self.assertEqual(row["rows"], 5000)
                if size:
                    self.assertGreater(row["indexBytes"], 0)
                    self.assertEqual(
                        row["bytes"],
                        int(
                            subprocess.check_output(
                                cmd,
                                input="select pg_total_relation_size('measured')",
                                text=True,
                            )
                        ),
                    )
                plan = json.loads(
                    subprocess.check_output(
                        cmd, input="EXPLAIN (FORMAT JSON) " + statement, text=True
                    )
                )
                nodes = []

                def walk(p):
                    nodes.append(p["Node Type"])
                    for child in p.get("Plans", []):
                        walk(child)

                walk(plan[0]["Plan"])
                self.assertNotIn("Aggregate", nodes)
        finally:
            subprocess.run(cmd, input="DROP TABLE measured;", text=True, check=True)

    def test_interval_attribution(self):
        import load_sample

        self.assertTrue(
            hasattr(load_sample, "summarize"),
            "pgbench summary is missing collection times and schedule lag",
        )
        rows = ["0 1 2000 0 100 1 1500", "0 2 1000 0 101 1 200"]
        result = load_sample.summarize(rows, [(99999998, 100000050, "size")])
        self.assertEqual(result["groups"]["size"]["count"], 1)
        self.assertEqual(result["groups"]["other"]["count"], 1)
        self.assertEqual(result["groups"]["size"]["execution_p95_us"], 500)
        self.assertEqual(result["groups"]["size"]["p95_us"], 2000)
        self.assertEqual(result["p95_us"], 2850)

    def test_idle_ring_read(self):
        from pathlib import Path

        body = (
            Path("pg/monitor.c")
            .read_text()
            .split("Datum ql_events(PG_FUNCTION_ARGS) {")[1]
        )
        self.assertNotIn(
            "palloc(sizeof(Event) * CAP)",
            body.split("LWLockAcquire")[0],
            "empty polls should not allocate the entire ring",
        )

    def test_multiple_indexes(self):
        db = monitor.open_db(":memory:")
        monitor.sample(
            db,
            "test",
            0,
            0,
            [
                dict(
                    schema="public",
                    name="books",
                    tableId="1",
                    leaf="1",
                    epoch="0",
                    rows=20,
                    counters=[2, 4, 6, 8, 1, 2, 3],
                )
            ],
        )
        row = json.loads(db.execute("select payload from samples").fetchone()[0])["1"]
        self.assertEqual(row["leaves"]["0#1"], [2, 18, 1, 2, 3])

    def test_rollback_waits_for_container_removal(self):
        # A stop acknowledgement does not mean --rm has released the data volume.
        from pathlib import Path
        import tempfile

        with tempfile.TemporaryDirectory() as tmp:
            fake = Path(tmp) / "docker"
            fake.write_text(
                """#!/bin/sh
case "$1 $2" in
  "volume create") echo temp ;;
  "volume rm") test ! -e "$FIXTURE/attached" ;;
  "run "*) test ! -e "$FIXTURE/attached" || exit 1
           touch "$FIXTURE/attached"; echo fixture ;;
  "rm "*) mv "$FIXTURE/attached" "$FIXTURE/removed" ;;
  "exec "*) case "$*" in
       *'count(*) from ql_events'*) echo 2 ;;
       *'count(*)>0'*|*to_regprocedure*) echo t ;;
       *'select marker'*) echo 123 ;;
       esac ;;
esac
"""
            )
            fake.chmod(0o700)
            result = subprocess.run(
                ["sh", "pg/rollback.sh"],
                env=dict(os.environ, PATH=tmp + ":" + os.environ["PATH"], FIXTURE=tmp),
                capture_output=True,
            )
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertFalse((Path(tmp) / "attached").exists())
