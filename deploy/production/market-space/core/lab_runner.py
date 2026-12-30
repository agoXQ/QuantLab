"""Exercise the orchestrator against a disposable PG16 database, not a production host."""
import json
import tempfile
import unittest
from pathlib import Path
from types import SimpleNamespace
from unittest.mock import patch

import backup
import host
import lab_moves
import runner
import safety


class Workflow(lab_moves.Lab):
    def test_workflow(self):
        original_query, original_exec = host.query, host.run_sql
        invert = {v:k for k,v in self.ids.items()}

        def mapped(sql):
            result = original_query(self.fixture(sql))
            if 'json_build_array' in sql:
                rows = []
                for line in result.splitlines():
                    row = json.loads(line)
                    for i in (0,2,4):
                        row[i] = invert.get(row[i],row[i])
                    rows.append(json.dumps(row))
                return '\n'.join(rows)
            if result==str(self.ids[16385]):
                return '16385'
            return result

        def run_sql(sql, guard, receipt):
            return original_exec(self.fixture(sql), guard, receipt)

        with tempfile.TemporaryDirectory() as d:
            parent = Path(d).resolve()
            opts = SimpleNamespace(action="backup", step=None, base="ok", run="test", artifact="a")
            def save(receipt):
                receipt.update(action=opts.action,state='complete',base=opts.base,
                               artifact=opts.artifact,run=opts.run)
                opts.acceptance=parent/f'{opts.action}-{opts.step}.json'
                runner.log_file(opts.acceptance,receipt)
                opts.acceptance.chmod(0o600)
                opts.acceptance_sha=runner.digest(opts.acceptance)
            with patch.multiple(host, PG=self.cid, PSQL=self.cmd[3:],
                                run_sql=run_sql, query=mapped, disk=lambda:safety.UUID,
                                quiet=lambda:[], health=lambda:None, baseline=lambda:"ok",
                                space=lambda:[20*safety.GIB,35*safety.GIB], busy=lambda:False), \
                 patch.multiple(backup, CONTAINER=self.cid, DB=['-w','-U','postgres','-d','ql_moves_lab'],
                                BACKUPS=parent, TARGET=Path('/dev')), host.collector_guard() as guard:
                receipt = {}
                runner.execute(opts,guard,parent,receipt)
                save(receipt)
                opts.backup_sha = receipt['backup_sha']
                opts.action = 'apply'
                for step in range(1,6):
                    opts.step = step
                    receipt = {}
                    runner.execute(opts,guard,parent,receipt)
                    save(receipt)
                    self.assertEqual(receipt['prefix'],step)
                    self.assert_state(step)
                opts.action='verify'
                receipt={}
                runner.execute(opts,guard,parent,receipt)
                save(receipt)
                self.assertEqual(receipt['prefix'],5)
                self.query(lab_moves.ROWS.format(day='2026-01-02'))
                latest=self.witness()
                opts.action='reverse'
                for step in reversed(range(1,6)):
                    opts.step = step
                    receipt={}
                    runner.execute(opts,guard,parent,receipt)
                    save(receipt)
                    self.assert_state(step-1)
                self.assertEqual(self.witness(),latest)


if __name__=='__main__':
    unittest.main(defaultTest='Workflow.test_workflow')
