import importlib.util
from pathlib import Path
import unittest

spec=importlib.util.spec_from_file_location('maintain',Path(__file__).with_name('maintain.py'))
m=importlib.util.module_from_spec(spec);spec.loader.exec_module(m)
class NormalizeTest(unittest.TestCase):
 def row(self):return {'code':'sh.600000','dividOperateDate':'2020-01-01','foreAdjustFactor':'0.5','backAdjustFactor':'2','adjustFactor':'1.2'}
 def test_valid(self):
  rows=m.normalize_events([self.row()],'sh.600000');self.assertEqual(str(rows[0][2]),'2')
 def test_invalid(self):
  for key,value in [('code','sz.000001'),('adjustFactor','NaN'),('backAdjustFactor','0'),('dividOperateDate','bad')]:
   row=self.row();row[key]=value
   with self.subTest(key=key),self.assertRaises(ValueError):m.normalize_events([row],'sh.600000')
  with self.assertRaises(ValueError):m.normalize_events([self.row(),self.row()],'sh.600000')
 def test_exchange_mapping(self):
  self.assertEqual(m.baocode('600000'),'sh.600000');self.assertEqual(m.baocode('000002'),'sz.000002');self.assertIsNone(m.baocode('920001'))
if __name__=='__main__':unittest.main()

class DeadlineTest(unittest.TestCase):
 def test_hanging_provider_is_interrupted(self):
  import time
  with self.assertRaises(m.ProviderDeadline):
   with m.deadline(0.01):
    time.sleep(0.1)
