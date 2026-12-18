from pathlib import Path
import unittest
class Checks(unittest.TestCase):
    def test_storage(self):
        s=Path("deploy/production/market-space/guard.py").read_text()
        self.assertIn('create_host_path: false',s)
        self.assertIn('PG_VERSION',s)
    def test_proof(self):
        s=Path("app/market/infrastructure/postgres/coverage.go").read_text()
        self.assertIn('historyPack(',s)
    def test_stale(self):
        from capacity import accept
        self.assertFalse(accept([('10','14',100000,1455,True,'a',0.4,0.4)]*6))
    def test_reports(self):
        from capacity import accept
        rows=[(str(i),str(i+4),100000,1455,True,'pool',0.5,0.5) for i in range(10,16)]
        self.assertTrue(accept(rows))
        rows[0]=(*rows[0][:-1],0.7)
        self.assertFalse(accept(rows))
