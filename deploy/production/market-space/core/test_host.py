import unittest
from unittest.mock import patch
import host
import safety


class HostTests(unittest.TestCase):
    def test_cancel_is_ours_only(self):
        with patch.object(host, "query", return_value="t") as q:
            host.cancel("qlcore_"+"1"*32)
            statement = q.call_args[0][0]
            for constraint in ("pg_cancel_backend", "application_name=", "datname=current_database()",
                               "usename=current_user", "backend_type='client backend'", "1"*32):
                self.assertIn(constraint, statement)
            self.assertNotIn("terminate", statement)
            with self.assertRaises(ValueError):
                host.cancel("other-session")

    def test_window(self):
        self.assertEqual(host.slack([0, 1201, 1555], 1000),201)
        with self.assertRaises(ValueError):
            host.slack([],1000)

    def test_receipt_order(self):
        for pos, step, reverse, should in [(0,1,False,True),(1,1,True,True),
                                             (3,4,False,True),(2,5,False,False),
                                             (0,1,True,False),(4,3,False,False)]:
            with self.subTest(step=step):
                if should:
                    host.sequence(pos,step,reverse)
                else:
                    with self.assertRaises(ValueError):
                        host.sequence(pos,step,reverse)

    def test_rollback_headroom(self):
        sizes = {oid: 64*1024**2 for oid in safety.OBJECTS}
        with self.assertRaises(ValueError):
            host.capacity(10*safety.GIB+800*1024**2, 25*safety.GIB,sizes,5,False)
        host.capacity(16*safety.GIB,25*safety.GIB,sizes,1,False)
