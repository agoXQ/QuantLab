import unittest
import datetime as dt
from decimal import Decimal as D
import history_audit as a

class Audit(unittest.TestCase):
    def test_ratio(self):
        self.assertEqual(a.compare(D('127.7841'),D('131.7878'),D('114.8259'),D('118.423499')), 'agree')
        self.assertEqual(a.compare(D('2'),D('3'),D('100'),D('150')), 'agree')
        self.assertEqual(a.compare(D('2'),D('3'),D('100'),D('120')), 'diverge')
        for x in (0,D('NaN'),D('Infinity')):
            self.assertEqual(a.compare(x,1,1,1),'invalid')
        self.assertEqual(a.compare(None,1,1,1),'unknown')

    def test_sessions(self):
        d=dt.date(2024,12,23)
        self.assertEqual(a.window([d,d+dt.timedelta(days=1)],(d,None)),[d,d+dt.timedelta(days=1)])
        self.assertEqual(a.window([d],(d+dt.timedelta(days=1),None)),[])
        self.assertEqual(a.window([d],(d,d)),[])
