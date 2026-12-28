"""Offline guardrails for the dedicated SQL service and reverse proxy."""
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

HERE = Path(__file__).resolve().parent


class DeploymentTest(unittest.TestCase):
    def test_no_sql_on_generic_proxy(self):
        text = (HERE.parent / "nginx.conf").read_text()
        prefix = "location ^~ /api/v1/admin/sql"
        self.assertIn(prefix, text, "SQL requests currently match /api/ and can be buffered and logged")
        self.assertLess(text.index(prefix), text.index("location /api/"))
        route = text.split(prefix, 1)[1].split("location /api/", 1)[0]
        for item in ("proxy_request_buffering off;", "proxy_buffering off;", "proxy_cache off;",
                     "proxy_next_upstream off;", "proxy_max_temp_file_size 0;", "client_max_body_size 128k;",
                     'Cache-Control "no-store" always;', "proxy_read_timeout 8s;", "if ($scheme != https)"):
            self.assertIn(item, route)
        self.assertNotIn("$request_body", text)
        self.assertNotIn("proxy_intercept_errors on", route)

    def test_closed_templates_and_build_boundary(self):
        cfg = json.loads((HERE / "config.example.json").read_text())
        self.assertFalse(cfg["enabled"])
        self.assertTrue(all(not t["writeEnabled"] for t in cfg["targets"]))
        self.assertNotIn("postgres://", json.dumps(cfg))
        self.assertIn("QUANTLAB_SQL_ENABLED=false", (HERE / "gateway.env.example").read_text())
        spec = (HERE / "compose.yaml").read_text()
        for expected in ("read_only: true", "cap_drop: [ALL]", "no-new-privileges:true", "internal: true"):
            self.assertIn(expected, spec)
        self.assertNotIn("ports:", spec)
        dockerfile = (HERE / "Dockerfile").read_text()
        for expected in ("GOWORK=off", "CGO_ENABLED=1", "-mod=readonly", "go mod verify"):
            self.assertIn(expected, dockerfile)
        self.assertTrue((HERE / "Dockerfile.dockerignore").read_text().startswith("**"))
        self.assertNotIn("COPY . .", dockerfile)
        self.assertNotIn("production.env", (HERE / "gateway.conf").read_text())

    def test_primary_witness_is_not_owned_by_writer(self):
        acl = (HERE / "demo-grants.sql").read_text()
        self.assertIn("INSERT INTO ql_console.instance(target,generation) VALUES('demo',1)", acl)
        self.assertEqual([line for line in acl.splitlines() if line.startswith("GRANT") and "ql_console.instance" in line],
                         ["GRANT SELECT ON ql_console.instance TO sql_rw;"])

    def test_invalid_deployment_not_enabled(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            cfg = json.loads((HERE / "config.example.json").read_text())
            target = cfg["targets"][0]
            cfg.update(enabled=True, origin="https://sql.invalid", gatewayUid=10001)
            target["admins"] = ["1"]
            target["readers"] = ["2"]
            rule = target["tables"][0]
            rule.update(primaryKey=["id"], structureVersion="1" * 64)

            def check(code):
                p = root / "config.json"
                p.write_text(json.dumps(cfg))
                proc = subprocess.run([sys.executable, str(HERE / "check.py"), str(p), "--secrets", temp],
                                      text=True, capture_output=True, check=False)
                self.assertEqual(proc.returncode, code, proc.stderr)
                self.assertNotIn("SENSITIVE_SQL_MARKER", proc.stdout + proc.stderr)

            def secret(name, value):
                p = root / Path(name).name
                p.write_text(value)
                p.chmod(0o600)

            def dsn(role, database, mode="verify-full"):
                return f"postgres://{role}:SENSITIVE_SQL_MARKER@postgresql/{database}?sslmode={mode}&sslrootcert=/run/secrets/ca.pem"

            secret(cfg["keyFile"], "0123456789abcdefghijklmnopqrstuvwxyzABCDEF")
            secret(cfg["controlFile"], dsn("ctl", "ql_console_control"))
            secret(target["readFile"], dsn("reader", target["database"]))
            secret(target["writeFile"], dsn("writer", target["database"]))
            secret("ca.pem", "managed CA fixture")
            check(0)
            target["writeEnabled"] = True
            check(0)
            for name, invalid in (("primaryKey", []), ("primaryKey", ["hidden"]), ("structureVersion", "stale"),
                                  ("structureVersion", "0" * 64), ("unexpected", True)):
                origin = rule.copy()
                rule[name] = invalid
                check(2)
                rule.clear()
                rule.update(origin)
            # Explicit direct mode authorizes one administrator, never a blanket
            # fallback for missing rules. Both modes keep the credential checks.
            direct = {**target, "directSql": True, "readers": []}
            del direct["tables"]
            readonly = {**direct, "writeEnabled": False}
            del readonly["writeFile"]
            for name, enabled, candidate, code in (
                ("direct closed", False, readonly, 0),
                ("direct read only", True, readonly, 0),
                ("direct write", True, direct, 0),
                ("direct empty rules", True, {**direct, "tables": []}, 0),
                ("legacy explicit", True, {**target, "directSql": False}, 0),
                ("legacy empty rules", True, {**target, "tables": []}, 2),
                ("implicit direct", True, {k: v for k, v in direct.items() if k != "directSql"}, 2),
                ("non-boolean", True, {**direct, "directSql": 1}, 2),
                ("mixed rules", True, {**direct, "tables": [rule]}, 2),
                ("null rules", True, {**direct, "tables": None}, 2),
                ("other admin", True, {**direct, "admins": ["2"]}, 2),
                ("extra admin", True, {**direct, "admins": ["1", "2"]}, 2),
                ("extra reader", True, {**direct, "readers": ["2"]}, 2),
                ("missing readers", True, {k: v for k, v in direct.items() if k != "readers"}, 2),
                ("write while closed", False, direct, 2),
                ("missing writer", True, {**readonly, "writeEnabled": True}, 2),
                ("shared credential", True, {**direct, "writeFile": direct["readFile"]}, 2),
                ("unexpected field", True, {**direct, "allTables": True}, 2),
            ):
                with self.subTest(name):
                    cfg.update(enabled=enabled, targets=[candidate])
                    check(code)
            cfg.update(enabled=True, targets=[target])
            for role, mode in (("reader", "verify-full"), ("writer", "disable"), ("postgres", "verify-full")):
                secret(target["writeFile"], dsn(role, target["database"], mode))
                check(2)
            secret(target["writeFile"], dsn("writer", target["database"]))
            cfg["gatewayUid"] = 0
            check(2)
            cfg["gatewayUid"] = 10001
            (root / Path(cfg["keyFile"]).name).chmod(0o644)
            check(2)


if __name__ == "__main__":
    unittest.main()
