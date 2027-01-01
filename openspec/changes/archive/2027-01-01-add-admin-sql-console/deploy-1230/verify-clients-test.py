"""Offline checks only. No live credentials, Docker, database or networking."""
import contextlib
import importlib.util
import io
import json
from pathlib import Path
import subprocess
from types import SimpleNamespace
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location("verify_clients", Path(__file__).with_name("verify-clients.py"))
v = importlib.util.module_from_spec(spec)
spec.loader.exec_module(v)
b = v.B
CID, NID = "a" * 64, "b" * 64
BATCH = "sql-abcdef0-1234567-01"
VECTOR = "0123456789abcdef" * 4  # public shape check only


class Offline(unittest.TestCase):
    def setUp(self):
        self.plan = {d: [dict(kind="database", database=d, delete=False)] for d in b.DBS}
        writers = list(b.DBS[:6])
        for db in writers:
            self.plan[db].append(dict(database=db, delete=True))
        self.manifest = dict(plan=b.stable_digest(self.plan), admins=["1"], generation=1, writable=writers,
                             roles=["sql_ctl"] + ["sql_ro_" + d[9:] for d in b.DBS] +
                                   ["sql_rw_" + d[9:] for d in writers])
        self.read, _ = v.roles("read", self.plan, self.manifest)
        self.write, _ = v.roles("write", self.plan, self.manifest)

    def test_phases(self):
        self.assertEqual(len(self.read), 12)
        self.assertEqual(len(self.write), 18)
        self.assertEqual(self.read["sql_ctl"], v.CTL)
        for db in b.DBS:
            self.assertEqual(self.read["sql_ro_" + db[9:]], db)
        for field, changed in (("admins", ["2"]), ("plan", "bad"), ("writable", []), ("roles", [])):
            with patch.dict(self.manifest, {field: changed}), self.assertRaises(b.Refused):
                v.roles("read", self.plan, self.manifest)
        with self.assertRaises(b.Refused):
            v.roles("other", self.plan, self.manifest)

    def test_input_rejection(self):
        args = ["read", BATCH, "--plan", "plan.json", "--lock-fds", "7", "8", "9"]
        for bad in ([], args + ["extra"], args[:-1] + ["8"], ["bad"] + args[1:],
                    ["read", "../wrong"] + args[2:]):
            with self.assertRaises(b.Refused):
                v.validate(bad)

    def test_url_contract_and_redaction(self):
        raw = (f"postgres://sql_ctl:{VECTOR}@ql-sql-primary:5432/ql_console_control"
               "?sslmode=verify-full&sslrootcert=/run/secrets/ca.pem").encode()
        self.assertEqual(v.credential(raw, "sql_ctl", v.CTL), b.sha(VECTOR.encode()))
        for bad in (raw.replace(b"sql_ctl", b"wrong"), raw.replace(b"verify-full", b"require"),
                    raw.replace(b"ql-sql-primary", b"other"), raw.replace(b"ca.pem", b"other"),
                    raw + b"&format=bad", raw + b"\n", raw.replace(b"0123", b"g")):
            with self.assertRaises(b.Refused) as error:
                v.credential(bad, "sql_ctl", v.CTL)
            self.assertNotIn(VECTOR, str(error.exception))

    def test_network_and_occupancy(self):
        pg = {"Id": CID, "Image": b.PG_IMAGE, "State.Running": True,
              "NetworkSettings.Networks": {v.NET: {"Aliases": [v.DNS]}}}
        net = dict(Name=v.NET, Id=NID, Internal=True, EnableIPv6=False, Driver="bridge",
                   Labels={"wang.quantlab.sql.batch": BATCH}, IPAM={"Config": [
                       dict(Subnet="172.31.253.0/29", Gateway="172.31.253.1")]},
                   Containers={CID: {"IPv4Address": v.ADDR + "/29"}})

        def inspect(*args):
            if args[0] == "network":
                self.assertEqual(args[1:], ("inspect", v.NET))
                return b.enc([net])
            self.assertEqual(args[0], "inspect")
            return b.enc(pg[args[3][8:-2]])

        with patch.object(b, "docker", inspect):
            v.network(BATCH, CID, NID)
            for obj, changes in [(pg, {"Id": NID, "Image": "wrong", "State.Running": False}),
                                 (net, {"Internal": False, "EnableIPv6": True, "Id": CID}),
                                 (pg["NetworkSettings.Networks"][v.NET], {"Aliases": []})]:
                for field, value in changes.items():
                    with patch.dict(obj, {field: value}), self.assertRaises(b.Refused):
                        v.network(BATCH, CID, NID)
            net["Containers"]["unexpected"] = {"IPv4Address": v.CLIENT + "/29"}
            with self.assertRaises(b.Refused):
                v.network(BATCH, CID, NID)

    def test_command_isolation_and_read_only(self):
        for targets in (self.read, self.write):
            cmd = v.command(targets, NID, "ql-client-" + "1"*16)
            for token in ("--rm", "--pull=never", "--read-only", "10003:10010", "--cap-drop=ALL",
                          "--security-opt=no-new-privileges:true", "--log-driver=none", b.PG_IMAGE):
                self.assertIn(token, cmd)
            self.assertEqual(cmd[cmd.index("--ip")+1], "172.31.253.3")
            self.assertEqual(cmd[cmd.index("--network")+1], NID)
            mounts = [cmd[i+1] for i, item in enumerate(cmd) if item == "--mount"]
            self.assertEqual(len(mounts), len(targets)+1)
            self.assertTrue(all(m.endswith(",readonly") and "hmac" not in m for m in mounts))
            if targets is self.read:
                self.assertNotIn("sql_rw_", " ".join(mounts))
            self.assertNotIn(VECTOR, " ".join(cmd))
            self.assertNotIn("PGPASSWORD=", " ".join(cmd))
            shell = cmd[cmd.index("-c") + 1]
            # Syntax only. No command from the generated script runs.
            subprocess.run(["/bin/sh", "-n"], input=shell.encode(), check=True, capture_output=True)
            for token in ("PGSSLMODE=verify-full", "PGHOST=ql-sql-primary", "BEGIN READ ONLY",
                          "default_transaction_read_only=on", "PGPASSFILE=/run/ql-check/absent",
                          "pg_hba.conf rejects connection", "no encryption", "SSL encryption",
                          "inet_client_addr()", "inet_server_addr()", "pg_stat_ssl", "session_user"):
                self.assertIn(token, shell)
            query = v.probe_sql(targets)
            self.assertNotRegex(query.upper(), r"\b(UPDATE|DELETE|INSERT|SET ROLE|CREATE|DROP)\b")
            self.assertNotIn("public.", query)
            for key, value in v.POLICY.items():
                self.assertIn(f"current_setting('{key}')='{value}'", query)

    def test_summary_and_rejection(self):
        args = ("read", BATCH, self.read, CID, NID)
        proc = SimpleNamespace(returncode=0, stdout=b"PASS 12\n", stderr=VECTOR.encode())
        out = io.StringIO()
        with patch.object(v, "validate", return_value=args), patch.object(v, "network") as network, \
                patch.object(v.subprocess, "run", return_value=proc), patch.object(b, "verify_locks") as locks, \
                contextlib.redirect_stdout(out):
            v.execute([])
            self.assertEqual(locks.call_count, 2)
            self.assertEqual(network.call_count, 2)
            self.assertEqual(json.loads(out.getvalue())["roles"], 12)
            for bad in (b"PASS 11\n", b"FAIL wrongdb 1\n", b"FAIL cleartext 2\n", VECTOR.encode()):
                proc.stdout = bad
                with self.assertRaises(b.Refused) as error:
                    v.execute([])
                self.assertNotIn(VECTOR, str(error.exception))
            self.assertNotIn(VECTOR, out.getvalue())


if __name__ == "__main__":
    unittest.main()

