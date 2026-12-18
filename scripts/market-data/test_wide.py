import unittest
from wide import classify

class WideTest(unittest.TestCase):
    def test_absence_is_not_zero(self):
        row=['2020-01-02','sz.000004','5','5','5','5','5','','','0','3']
        self.assertEqual(classify(row,None),'gap')
        row[7:9]=['0','0']
        self.assertEqual(classify(row,'S'),'dual')
        self.assertEqual(classify(row,'R'),'conflict')

    def test_anchored_status(self):
        from wide import anchored
        r=['2020-01-02','sz.000004','5','5','5','5','5','','','0','3']
        self.assertEqual(anchored(r,None,(5,10),None),'single')
        self.assertEqual(anchored(r,None,(4,10),None),'gap')
        self.assertEqual(anchored(r,'R',(5,10),None),'gap')
        r[7:9]=['10','0']
        self.assertEqual(anchored(r,'S',(5,10),5),'dual')
        self.assertEqual(anchored(r,'S',(5,10),6),'conflict')
