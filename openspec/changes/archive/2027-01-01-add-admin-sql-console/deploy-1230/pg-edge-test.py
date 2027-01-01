"""Offline fixtures exclusively. No Docker, network, private material or persistent writes."""
import importlib.util
import json
from pathlib import Path
from types import SimpleNamespace
import unittest
from unittest.mock import Mock, patch

HERE = Path(__file__).parent
spec = importlib.util.spec_from_file_location("edge", HERE / "pg-edge.py")
e = importlib.util.module_from_spec(spec)
spec.loader.exec_module(e)
b = e.load((HERE / "backup-console.py").read_bytes())
DB = "quantlab_strategy"
BATCH = "sql-abcdef0-1234567-01"
SYSTEM = "1234567890123456789"
ORIGINAL = {"postgresql.conf": b"# fixture\n", "pg_hba.conf": b"local all all trust\nhost all all all reject"}
DIGESTS = {k: e.sha(v) for k, v in ORIGINAL.items()}
NID, CID, EXEC = "1"*64, "2"*64, "3"*64


def plans():
    result = {db: [dict(database=db, kind="database", publicDatabase=[], delete=False)] for db in b.DBS}
    result[DB].append(dict(database=DB, schema="public", table="synthetic", delete=True))
    return result


class Offline(unittest.TestCase):
    def setUp(self):
        for name in ("run", "Popen"):
            guard = patch.object(e.subprocess, name, side_effect=AssertionError("no external commands"))
            guard.start()
            self.addCleanup(guard.stop)
        self.scope = e.profile(b, plans(), SYSTEM)
        self.changes = e.delta(b, BATCH, self.scope["writes"])
        self.old, self.new = e.versions(ORIGINAL, DIGESTS, self.changes)

    def test_scope(self):
        self.assertEqual(self.scope["writes"], [DB])
        self.assertEqual(self.scope["scope"], b.stable_digest(plans()))
        self.assertNotIn("synthetic", json.dumps(self.scope))
        for bad in ({}, {DB: []}, dict(plans(), quantlab_test=[]), dict(plans(), quantlab_mcp=[])):
            with self.assertRaises(ValueError):
                e.profile(b, bad, SYSTEM)
        with self.assertRaises(ValueError):
            e.delta(b, BATCH, ["unknown"])
        with self.assertRaises(b.Refused):
            e.delta(b, BATCH + "/../", [DB])
        with self.assertRaises(ValueError):
            e.load(b"unreviewed source")

    def test_first_match_hba(self):
        rows = [line.split() for line in self.changes[1].decode().splitlines()[1:]]
        roles = ["sql_ctl"] + ["sql_ro_" + db[9:] for db in b.DBS] + ["sql_rw_strategy"]
        self.assertEqual(len(rows), 18)
        for line, mode in zip(rows[:2] + rows[-4:-2], ("local", "local", "host", "host")):
            self.assertEqual(line[0], mode)
            self.assertCountEqual(line[2].split(","), roles)
            self.assertEqual(line[-1], "reject")
        self.assertEqual(rows[2], ["hostssl", e.CONTROL, "sql_ctl", e.CLIENT + "/32", "scram-sha-256"])
        for db, line in zip(b.DBS, rows[3:-4]):
            names = "sql_ro_" + db[9:] + (",sql_rw_strategy" if db == DB else "")
            self.assertEqual(line, ["hostssl", db, names, e.CLIENT + "/32", "scram-sha-256"])
        self.assertEqual(rows[-2:], [["host", kind, "all", e.SUBNET, "reject"]
                                    for kind in ("all", "replication")])
        self.assertTrue(self.new["pg_hba.conf"].endswith(ORIGINAL["pg_hba.conf"]))
        self.assertNotIn(b"max_connections", self.changes[0])

    def test_precise_reversal_and_drift(self):
        for names in ([], [e.FILES[0]], [e.FILES[1]], e.FILES):
            files = {k: self.new[k] if k in names else self.old[k] for k in e.FILES}
            self.assertEqual(e.versions(files, DIGESTS, self.changes), (self.old, self.new))
        for name in e.FILES:
            for raw in (self.new[name] + b" ", b"# added" + self.new[name], self.new[name][1:-1]):
                with self.assertRaises(ValueError):
                    e.versions({**self.new, name: raw}, DIGESTS, self.changes)

    def test_network_quarantine(self):
        net = dict(Id=NID, Name=e.NETWORK, Driver="bridge", Internal=True, EnableIPv6=False,
                   Labels={e.LABEL: BATCH}, IPAM={"Config": [{"Subnet": e.SUBNET, "Gateway": e.GW}]},
                   Containers={CID: {"IPv4Address": e.PGIP + "/29"}})
        e.network_info(net, BATCH, NID, {CID: e.PGIP})
        for field, value in (("Internal", False), ("Name", "other"), ("Id", EXEC), ("EnableIPv6", True),
                             ("Labels", {e.LABEL: "other"}), ("IPAM", {"Config": []})):
            with self.assertRaises(ValueError):
                e.network_info({**net, field: value}, BATCH, NID, {CID: e.PGIP})
        net["Containers"][EXEC] = {"IPv4Address": e.CLIENT + "/29"}
        with self.assertRaises(ValueError):
            e.network_info(net, BATCH, NID, {CID: e.PGIP})
        e.network_info(net, BATCH, NID, {CID: e.PGIP, EXEC: e.CLIENT})
        with patch.object(e.Path, "read_text", return_value=(
                "header\neth0 00FD1FAC 00000000 0001 0 0 0 F8FFFFFF 0 0 0\n")):
            with self.assertRaisesRegex(ValueError, "route overlap"):
                e.check_routes(b)

    def test_certificate_plan(self):
        steps = []

        def ssl(module, *args, **inputs):
            steps.append((args, inputs))
            return ("example" + str(len(steps))).encode()

        with patch.object(e, "openssl", ssl), patch.object(e.os, "urandom", return_value=b"a"*16):
            ca, leaf, key = e.certificates(b)
        self.assertEqual((ca, leaf, key), (b"example3", b"example5", b"example2"))
        self.assertEqual(steps[-1][0][steps[-1][0].index("-verify_hostname")+1], e.DNS)
        self.assertIn(b"subjectAltName=DNS:ql-sql-primary", steps[4][1]["ext"])
        self.assertNotIn(b"example1", (ca, leaf, key))

    def test_staged_order_and_guarded_rollback(self):
        edge = object.__new__(e.Edge)
        edge.b = Mock()
        edge.b.docker.return_value = NID.encode()
        edge.plan, edge.changes = self.scope, self.changes
        edge.batch, edge.state, edge.cid = BATCH, Mock(), CID
        edge.original = DIGESTS
        edge.preflight = lambda: (dict(start="first"), self.old)
        edge.snapshot = lambda: {"existing": {}}
        record, events = {}, []
        edge.mark = lambda k, v: record.update({k: v})
        edge.read = record.__getitem__
        edge.shell = Mock()
        edge.check = lambda: events.append("verified")
        edge.replace = lambda name, *args: events.append(name)
        edge.reload = lambda state, on: events.append("tls" if on else "off")
        edge.network = lambda nid, ends: events.append(("network", sorted(ends.values())))
        with patch.object(e, "certificates", return_value=(b"ca", b"cert", b"fixture")), \
             patch.object(e, "publish_ca"), patch.object(e, "check_routes"):
            edge.apply()
        self.assertEqual(events, ["postgresql.conf", "tls", "pg_hba.conf", "tls",
                                  ("network", []), "verified"])
        self.assertEqual(record["network"], NID)
        self.assertTrue(record["ready"])
        self.assertNotIn("fixture", str(record))
        edge.inspect = lambda field: {e.NETWORK: {}}
        edge.prior = lambda closed: (record["prepared"], {}, self.new, self.old, self.new)
        edge.current = lambda: self.old
        edge.state = Path("/synthetic")
        events.clear()
        with patch.object(e.os.path, "lexists", lambda p: p.name == "network"):
            edge.rollback()
        self.assertEqual(events, [("network", [e.PGIP]), "pg_hba.conf", "postgresql.conf", "off",
                                  ("network", [])])
        self.assertTrue(record["rolled-back"])
        edge.b.docker.assert_called_with("network", "rm", NID)

    def test_never_restart(self):
        edge = object.__new__(e.Edge)
        edge.cid = CID
        edge.b = Mock()
        edge.b.docker.return_value = b"t\n"
        edge.status = Mock(side_effect=[dict(start="initial", loaded=1), dict(start="changed", loaded=2)])
        with patch.object(e.time, "sleep"), self.assertRaisesRegex(ValueError, "reload mismatch"):
            edge.reload(dict(start="initial"), True)
        self.assertEqual(edge.b.docker.call_count, 1)
        self.assertEqual(edge.b.docker.call_args.kwargs["data"], b"SELECT pg_reload_conf();\n")

    def test_fixed_flock_identities(self):
        handles = [SimpleNamespace(st_mode=0o100600, st_dev=5, st_ino=i) for i in e.LOCKS]
        info = "pos:\t0\nlock:\t1: FLOCK  ADVISORY  WRITE 1537 00:31:95 0 EOF\n"
        with patch.object(b.os, "lstat", side_effect=lambda path: handles[b.LOCKS.index(path)]), \
                patch.object(b.os, "fstat", side_effect=lambda fd: handles[fd - 7]), \
                patch.object(e.Path, "read_text", return_value=info) as read:
            b.verify_locks(e.LOCKS)
            self.assertEqual(read.call_count, 3)
            with self.assertRaises(b.Refused):
                b.verify_locks([9, 8, 7])
            for raw in ("", info.replace("WRITE", "READ"), info.replace("FLOCK", "POSIX")):
                read.return_value = raw
                with self.assertRaises(b.Refused):
                    b.verify_locks(e.LOCKS)

    def test_internal_dns(self):
        edge = {e.NETWORK: dict(Aliases=["ql-sql-primary"], DNSNames=["ql-sql-primary", "extra"])}
        e.alias_ok(edge, False)
        with self.assertRaises(ValueError):
            e.alias_ok(edge, True)
        for entry in [dict(Aliases=[]), dict(Aliases=[e.DNS], DNSNames=["other"])]:
            with self.assertRaises(ValueError):
                e.alias_ok({e.NETWORK: entry}, False)
        e.alias_ok({e.NETWORK: dict(Aliases=None, DNSNames=["executor"])}, True)
        with self.assertRaises(ValueError):
            e.alias_ok({e.NETWORK: {}, "another": {}}, True)

    def test_real_settings_guard_with_tls_on(self):
        edge = object.__new__(e.Edge)
        edge.b, edge.plan, edge.cid, edge.sub = b, self.scope, CID, "edge-" + BATCH
        edge.inspect = lambda field: CID
        s = dict(server_version_num="160016", file_errors=1, hba_errors=0, pending=["max_connections"],
                 max_file=[dict(sourcefile=b.PGDATA+"/postgresql.conf", sourceline=65, name="max_connections",
                                setting="100", applied=False, error="setting could not be applied")],
                 max_live=dict(name="max_connections", setting="80", source="command line",
                               context="postmaster", pending_restart=True),
                 primary=True, preload="monitor", data=b.PGDATA, config=b.PGDATA+"/postgresql.conf",
                 hba=b.PGDATA+"/pg_hba.conf", start="original", ssl="on")
        info = dict(id=SYSTEM, listen="*", port="5432", override=False, open=False, tls_errors=0,
                    cert=edge.sub+"/server.crt", key=edge.sub+"/server.key", tls="TLSv1.2")
        with patch.object(b, "verify_locks"), patch.object(b, "catalog", return_value=[s, info]), \
                patch.object(b, "inventory", side_effect=AssertionError("unexpected ssl=off guard")):
            self.assertTrue(edge.tls(edge.status(True), True))
            with patch.dict(s, {"pending": ["max_connections", "port"]}), self.assertRaises(b.Refused):
                edge.status(True)
            with patch.dict(info, {"open": True}), self.assertRaises(ValueError):
                edge.status(True, reverting=True)
            with patch.dict(s, {"hba_errors": 1}):
                with self.assertRaises(b.Refused):
                    edge.status(True)
                edge.status(True, reverting=True)
            with patch.dict(s, {"file_errors": 2}), self.assertRaises(b.Refused):
                edge.status(True, reverting=True)


if __name__ == "__main__":
    unittest.main()

