import unittest
from compare_years import compare
class TestCompare(unittest.TestCase):
 def test_capital(self):
  with self.assertRaises(ValueError): compare({"config":{"initial_capital":100000}},{"config":{"initial_capital":1000000}})
unittest.main() if __name__=="__main__" else None
