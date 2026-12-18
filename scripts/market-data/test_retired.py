import unittest
from retired import check_factor, classify, same_pool
class HistoricalTests(unittest.TestCase):
    def test_scale(self):
        self.assertEqual(check_factor((1,2),(2,4)), 'match')
        self.assertEqual(check_factor((1,2),(2,3)), 'conflict')
    def test_stop(self):
        row=['2020-01-02','sh.600000','2','2','2','2','2','','','0','3']
        self.assertEqual(classify(row,'S'),'dual')
        self.assertEqual(classify(row,None),'single')
        row[9]='1'
        self.assertEqual(classify(row,'S'),'conflict')
    def test_fixed(self):
        self.assertTrue(same_pool(['000001'],['000001']))
        self.assertFalse(same_pool(['000001'],['000002']))

class HaltTests(unittest.TestCase):
    def test_exception(self):
        from retired import exception
        r=['2022-06-09','sz.002013']+['11.22']*5+['','','0','3']
        args=['S',(11.32,0),11.22,(22.648533,29.4431),(22.850390,29.7055),0.10]
        self.assertEqual(exception(r,*args),'cash')
        self.assertIsNone(exception(r,*args[:-1],0))
        r[7]='100'
        self.assertEqual(exception(r,'S',(11.22,100),11.22,None,None,0),'repeat')
        self.assertIsNone(exception(r,'S',(11.22,101),11.22,None,None,0))
        self.assertIsNone(exception(r,None,(11.22,100),11.22,None,None,0))
