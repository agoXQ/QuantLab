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
