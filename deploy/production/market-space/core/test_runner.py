import unittest
from types import SimpleNamespace
from unittest.mock import patch, Mock
from pathlib import Path
import tempfile
import hashlib
import json

import runner
import safety
import moves

TABLES = list(moves.TABLES.values())
BEFORE = "\n".join(f"{name}|3:12|2026-12-01|2026-12-29" for name in TABLES)
AFTER = BEFORE.replace("3:12","4:13").replace("12-29","12-30")


class Command(unittest.TestCase):
    def test_only_verified_cleanup(self):
        self.assertFalse(runner.can_retire(4, BEFORE, AFTER, BEFORE))
        self.assertFalse(runner.can_retire(5, BEFORE, BEFORE, BEFORE))
        self.assertFalse(runner.can_retire(5, BEFORE, AFTER, BEFORE.replace("3:12", "3:11")))
        self.assertTrue(runner.can_retire(5, BEFORE, AFTER, BEFORE))

    def test_backup_identity(self):
        with tempfile.TemporaryDirectory() as root:
            target = Path(root).resolve()/'proof.json'
            target.write_bytes(b'{}')
            target.chmod(0o600)
            digest = hashlib.sha256(b'{}').hexdigest()
            self.assertEqual(runner.pinned(target,digest), {})
            target.write_bytes(b'[]')
            with self.assertRaises(ValueError):
                runner.pinned(target,digest)
            alias = target.parent/'alias'
            alias.symlink_to(target)
            with self.assertRaises(ValueError):
                runner.pinned(alias,hashlib.sha256(b'[]').hexdigest())

    def test_verify_actual_inventory(self):
        with patch.object(runner.host,'inventory',return_value=(
                {oid:1663 for oid in safety.OBJECTS}, {})):
            with self.assertRaises(ValueError):
                runner.confirm_position(1)

    def test_refuse_replayed_step(self):
        args = SimpleNamespace(action='apply', step=1)
        with patch.object(runner.host,'run_sql') as client:
            with self.assertRaises(ValueError):
                runner.migrate(args,1,{}, {},None,{})
            client.assert_not_called()

    def test_monitored_cancel(self):
        import subprocess
        from unittest.mock import MagicMock
        h=runner.host
        child=MagicMock()
        child.poll.return_value=None
        child.communicate.side_effect=[subprocess.TimeoutExpired("pg",1), (b"",b"")]
        with patch.object(h.sp, 'Popen',return_value=child), patch.object(h,'space',
                return_value=[8*safety.GIB,19*safety.GIB]), patch.object(h,'query',return_value='0'), patch.object(h,'cancel') as stop:
            with self.assertRaises(ValueError):
                h.run_sql("select 1", Mock(), {})
            stop.assert_called_once()
            self.assertTrue(stop.call_args[0][0].startswith("qlcore_"))

    def test_block_incomplete_predecessor(self):
        with tempfile.TemporaryDirectory() as d:
            directory = Path(d).resolve()
            proof = directory/'prior.json'
            args = SimpleNamespace(action='apply',step=3,acceptance=proof,
                                   backup_sha="h",base="b",artifact="a",run='test')
            p = dict(action='apply',prefix=2,backup_sha='h',base='b',
                     artifact='a',run='test',state='complete')
            with patch.object(runner,'migrate') as step, \
                 patch.object(runner,'pinned',side_effect=lambda path,sha:json.loads(path.read_text())), \
                 patch.object(runner.backup,'verify',return_value={}), \
                 patch.object(runner.host,'health'), patch.object(runner.host,'check_live'), \
                 patch.object(runner.host,'space',return_value=[20<<30,30<<30]), \
                 patch.object(runner.host,'quiet',return_value=[]), \
                 patch.object(runner.host,'inventory',return_value=(moves._layout(2),{})):
                (directory/'source').mkdir()
                (directory/'source'/'manifest.json').write_text('{}')
                for change in [dict(state='outcome-unknown'),dict(prefix=1),dict(base='wrong'),
                               dict(run='other'),dict(artifact='wrong'),dict(backup_sha='other')]:
                    proof.write_text(json.dumps(dict(p,**change)))
                    args.acceptance_sha=runner.digest(proof)
                    with self.subTest(change=change),self.assertRaises(ValueError):
                        runner.execute(args,None,directory,{})
                step.assert_not_called()
                proof.write_text(json.dumps(p))
                args.acceptance_sha=runner.digest(proof)
                runner.execute(args,None,directory,{})
                step.assert_called_once()

    def test_prior_backend_alive(self):
        from unittest.mock import patch
        with patch.object(runner.host,'run',return_value=''), \
             patch.object(runner.host,'query',return_value='0') as q, \
             patch.object(runner.host,'busy',return_value=False):
            with patch.object(runner.host,'slack',return_value=900), \
                 patch.object(runner.host,'run',side_effect=['quantlab-market-breadth.timer','']):
                runner.host.quiet(False)
            self.assertIn('application_name',q.call_args[0][0])

    def test_health_needs_actual_quote(self):
        import json
        for items in [[],[dict(code='600693.SH',close=None)],[dict(code='600694.SH',close=8)]]:
            with patch.object(runner.host,'run',side_effect=['{"status":"ok"}',
                     json.dumps(dict(code=0,data=dict(date='2026-12-29',items=items)))]), \
                 patch.object(runner.host,'query',return_value='t'),self.assertRaises(ValueError):
                runner.host.health()
