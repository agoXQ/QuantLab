import unittest
from unittest.mock import patch
from pathlib import Path

import safety as s


class Preflight(unittest.TestCase):
    def setUp(self):
        self.rows = [[oid, *obj, 1663, True, 1024] for oid, obj in s.OBJECTS.items()]

    def test_catalog(self):
        self.assertEqual(len(s.catalog(16385, s.UUID, self.rows)), 9)
        for db, uuid, rows in [
            (0, s.UUID, self.rows), (16385, 'bad', self.rows),
            (16385, s.UUID, self.rows + [[0, 'extra', 0, '', 1663, True, 100]]),
            (16385, s.UUID, self.rows[:-1]),
        ]:
            with self.subTest(db=db, uuid=uuid, n=len(rows)), self.assertRaises(ValueError):
                s.catalog(db, uuid, rows)
        for col, bad in [(1, "other"), (2, 0), (3, 'different predicate'),
                         (4, 0), (5, False), (6, -100)]:
            with self.subTest(col=col), self.assertRaises(ValueError):
                rows = [r[:] for r in self.rows]
                rows[-1][col] = bad
                s.catalog(16385, s.UUID, rows)

    def test_authority(self):
        plan = ['apply','01','a'*64,'b'*64,'a'*64,'b'*64]
        s.authority(*plan)
        for i, bad in [(0,'custom'),(1,'..'),(2,'c'*64),(3,''),(4,'e'*64),(5,'f'*64)]:
            with self.subTest(i=i), self.assertRaises(ValueError):
                args = plan[:]
                args[i] = bad
                s.authority(*args)


class Budget(unittest.TestCase):
    def test_forward_reverse_and_unreclaimed_wal(self):
        sizes = {i: s.GIB // 2 for i in s.OBJECTS}
        sizes[18721] = 4*s.GIB
        # Last two large indexes and table are committed separately.
        cap = s.backup_cap(16*s.GIB, 35*s.GIB, sizes)
        self.assertEqual(cap, 3*s.GIB)
        for free, data, step, reverse in [(12,35,1,False), (13,35,3,False),
                                          (17,35,3,True), (25,13,3,False)]:
            with self.subTest(step=step, reverse=reverse), self.assertRaises(ValueError):
                s.budget(free*s.GIB, data*s.GIB, sizes, step, reverse)
        s.budget(19*s.GIB, 35*s.GIB, sizes, 3, True)
        with self.assertRaises(ValueError):
            s.backup_cap(12*s.GIB, 13*s.GIB, sizes)

    def test_quiet_window(self):
        s.window(665, False, 1.0)
        for when, busy, load in [(660,False,1), (800,True,1), (800,False,3)]:
            with self.assertRaises(ValueError):
                s.window(when,busy,load)

    def test_flock(self):
        import tempfile
        with tempfile.TemporaryDirectory() as d:
            file = Path(d)/'lock'
            file.touch()
            with s.locked([file]):
                with self.assertRaises(BlockingIOError):
                    with s.locked([file]):
                        self.fail("second entrant")
            with s.locked([file]):
                self.assertTrue(file.is_file())

    def test_observation(self):
        s.watch(1, 16*s.GIB, 33*s.GIB, 0)
        for a in [(481,16,33,0),(2,10,30,0),(2,16,10,0),(2,11,22,1)]:
            with self.assertRaises(ValueError):
                s.watch(a[0],a[1]*s.GIB,a[2]*s.GIB,a[3]*s.GIB)
