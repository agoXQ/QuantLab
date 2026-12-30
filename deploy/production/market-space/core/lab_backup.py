"""Run AC-07 against a disposable, networkless Postgres 16 fixture, never production."""
import json
from pathlib import Path
import secrets
import subprocess as sp
import tempfile
import time
import unittest
from unittest.mock import patch

import backup as b


class PostgresBackupLab(unittest.TestCase):
    def test_backup_roundtrip(self):
        container = "ql-backup-lab-" + secrets.token_hex(8)
        with tempfile.TemporaryDirectory() as tmp:
            base = Path(tmp).resolve()
            self.assertNotEqual(base.stat().st_dev, Path("/dev").stat().st_dev)
            cid = sp.check_output(
                ["docker", "run", "-d", "--pull=never", "--rm", "--network", "none",
                 "--name", container, "--tmpfs", "/var/lib/postgresql/data:rw,size=256m",
                 "-e", "POSTGRES_HOST_AUTH_METHOD=trust", "-e", "POSTGRES_USER=quantlab",
                 "-e", "POSTGRES_DB=quantlab_market_data", "postgres:16"],
                text=True).strip()
            self.addCleanup(sp.run, ["docker", "stop", "-t", "2", cid], check=True)
            with patch.multiple(b, CONTAINER=container, BACKUPS=base, TARGET=Path("/dev")):
                self._exercise(container, base)

    def _exercise(self, container, base):
        psql = ["docker", "exec", "-i", container, "psql", "-XqAt", "-v", "ON_ERROR_STOP=1", *b.DB]
        for _ in range(90):
            # The docker entrypoint also runs a temporary bootstrap server.
            ready = sp.run(["docker", "exec", container, "sh", "-c",
                            "test \"$(cat /proc/1/comm)\" = postgres && "
                            "pg_isready -q -U quantlab -d quantlab_market_data"])
            if ready.returncode == 0:
                break
            time.sleep(0.5)
        else:
            self.fail("Postgres lab did not start")
        ddl = ["CREATE SCHEMA market_ingest", "CREATE SCHEMA breadth_feed"]
        for name, idx in b.TABLES.items():
            table = "market_ingest." + name
            ddl.extend([f"CREATE TABLE {table} (id integer PRIMARY KEY, n text, d date)",
                        f"CREATE INDEX {idx} ON {table} (d, id) WHERE id > 1",
                        f"INSERT INTO {table} VALUES (1, E'one\\ntwo\\t', '2026-01-01'),"
                        r"(2, E'\\.', NULL), (3, NULL, '2026-12-03')",
                        f"CREATE VIEW breadth_feed.{name} AS SELECT id FROM {table}"])
        sp.run(psql, input=";\n".join(ddl) + ";\n", text=True, check=True)
        dest = base / "ready"
        digests = b.create(dest, 4 * 1024 * 1024)
        self.assertEqual(set(digests), set(b.TABLES))
        self.assertTrue(all(value.startswith("3:") for value in digests.values()))
        self.assertEqual(digests, b.verify(dest))
        layout = json.loads((dest / "manifest.json").read_text())["layout"]
        self.assertEqual(len(layout), 9)
        self.assertTrue(all(item["owner"] == "quantlab" and item["tablespace"] == "pg_default"
                            for item in layout.values()))
        with self.assertRaisesRegex(ValueError, "limit"):
            b.create(base / "limited", 100)
        self.assertFalse((base / "limited" / "manifest.json").exists())
        with (dest / "core.dump").open("r+b") as f:
            f.truncate(256)
        with self.assertRaisesRegex(ValueError, "checksum"):
            b.verify(dest)
        sp.run([*psql, "-c", "DROP INDEX market_ingest.idx_daily_price_symbol_date"], check=True)
        with self.assertRaisesRegex(ValueError, "missing index"):
            b.create(base / "missing", 4 * 1024 * 1024)
        self.assertFalse((base / "missing" / "manifest.json").exists())


if __name__ == "__main__":
    unittest.main()
