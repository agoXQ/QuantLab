import unittest
import os
import tempfile
import json
import time
import subprocess
import monitor
from pathlib import Path


class Service(unittest.TestCase):
    def test_isolation(self):
        root = Path("../../deploy/production/logging")
        self.assertTrue(
            (root / "compose.db-monitor.yaml").is_file(), "missing isolated deployment"
        )
        self.assertTrue(
            (root / "dashboards/quantlab-database.json").is_file(),
            "missing Grafana dashboard",
        )
        import service

        with tempfile.TemporaryDirectory() as tmp:
            path = tmp + "/test.db"
            db = monitor.open_db(path)
            now = int(time.time())

            def pg(name, cmd):
                if name == "offline":
                    raise TimeoutError()
                return [
                    json.loads(s)
                    for s in subprocess.check_output(
                        [
                            "docker",
                            "exec",
                            "-i",
                            os.environ["QL_PG_TEST"],
                            "psql",
                            "-U",
                            "ql_monitor",
                            "-d",
                            "postgres",
                            "-XAtq",
                            "-v",
                            "ON_ERROR_STOP=1",
                        ],
                        input=cmd,
                        text=True,
                    ).splitlines()
                ]

            service.collect(db, ["offline", "postgres"], now, True, pg)
            data = service.query(
                path, ["offline", "postgres"], {"database": "postgres"}
            )
            self.assertEqual(data["slowTotal"], 1)
            self.assertEqual(data["slowRows"][0]["template"], "SELECT …")
            self.assertEqual(
                service.query(path, ["offline", "postgres"], {})["slow"]["state"],
                "unavailable",
            )
            self.assertNotIn("PRIVATE", json.dumps(data))
            self.assertEqual(
                service.prom(
                    path,
                    ["offline", "postgres"],
                    'ql_totalMs{db="postgres",window="15m"}',
                    None,
                )["result"][0]["value"][1],
                str(data["slowRows"][0]["totalMs"]),
            )
            with self.assertRaises(ValueError):
                service.prom(path, ["offline", "postgres"], "arbitrary_query", None)
