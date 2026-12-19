"""Exercise the real collector against a disposable schema in a local PostgreSQL container."""
import json
import os
from pathlib import Path
import subprocess
import unittest
import uuid

from backtest_snapshot import SQL, render
from backtest_window import window


@unittest.skipUnless(os.getenv('QL_DASHBOARD_PG_CONTAINER'), 'set a disposable PostgreSQL container')
class Collector(unittest.TestCase):
    def test_replay_and_heartbeat(self):
        db = os.environ['QL_DASHBOARD_PG_CONTAINER']
        schema = "qa_" + uuid.uuid4().hex
        def execute(sql):
            return subprocess.check_output(
                ["docker", "exec", "-i", db, "psql", "-XqAt", "-v", "ON_ERROR_STOP=1", "-U", "postgres"],
                input=f"SET search_path TO {schema};\n" + sql, text=True)
        migrations = Path('../../../app/backtest/migrations')
        execute(f'CREATE SCHEMA {schema};')
        self.addCleanup(execute, f'DROP SCHEMA {schema} CASCADE;')
        for path in sorted(migrations.glob('*.sql')):
            execute(path.read_text())
        execute("""
        INSERT INTO backtest_worker_health VALUES ('primary',3,3,now()),('other',1,0,now()),('old',1,1,now()-interval '1 minute');
        INSERT INTO backtest_job(user_id,formula,universe,initial_capital,start_date,end_date,status,created_at,started_at)
        SELECT 7,'sensitive_token',array_fill('a'::text,ARRAY[1200]),100,current_date,current_date,
        CASE WHEN i=4 THEN 'QUEUED' ELSE 'RUNNING' END,now()-interval '301 seconds',now()-interval '10 seconds'
        FROM generate_series(1,12) i;
        UPDATE backtest_job SET finished_at=now()-CASE WHEN id>9 THEN interval '2 hours' ELSE interval '2 seconds' END,
         status=CASE WHEN id in (8,11) THEN 'FAILED' WHEN id in (9,12) THEN 'CANCELLED' ELSE 'COMPLETED' END,
         config='{"execution":{"error_code":"WORKER_LEASE_EXPIRED","stage":"MATCHING","duration_ns":{"MATCHING":500000000}}}'
         WHERE id>=5;
        UPDATE backtest_job SET status=status WHERE id>=5;
        """)
        for _ in range(2):
            sample = json.loads(execute(SQL))
            text = render(*sample)
            self.assertNotIn('sensitive_token', text)
            self.assertNotIn('worker_instance="old"', text)
            for token in ['workers_active{worker_instance="primary"} 3','workers_configured{worker_instance="other"} 1',
                          'queued{pool_type="wide"} 1','delayed{pool_type="wide"} 1','running{pool_type="wide"} 3',
                          'running{pool_type="fixed"} 0','stage="MATCHING",le="0.5"} 8','stage="MATCHING",le="0.1"} 0']:
                self.assertIn(token, text)
            end = sample[5]*1000
            self.assertEqual(window(sample[2],end-3600000,end,'wide'),
                             dict(completed=3,failed=1,cancelled=1,success_ratio=.75))
        execute("UPDATE backtest_job SET config='{\"execution\":{\"duration_ns\":null}}',status='FAILED' WHERE id=1")
        self.assertEqual(execute("SELECT count(*) FROM backtest_outcome").strip(),'9')
        execute("ALTER TABLE backtest_outcome RENAME TO unavailable; UPDATE backtest_job SET status='FAILED' WHERE id=2; ALTER TABLE unavailable RENAME TO backtest_outcome")
        self.assertEqual(execute('SELECT status FROM backtest_job WHERE id=2').strip(), 'FAILED')
