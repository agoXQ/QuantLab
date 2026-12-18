import unittest
from pack_limits import encode

class Prices(unittest.TestCase):
    def test_fields(self):
        good = dict(ts_code="600000.SH",trade_date="20200102",up_limit=12.35,down_limit=8)
        self.assertEqual(encode(good,"20200102"),(b"600000",1235,800))
        for row in (dict(good,down_limit=0),dict(good,down_limit=20),dict(good,up_limit=11.111)):
            self.assertIsNone(encode(row,"20200102"))
        with self.assertRaises(ValueError):
            encode(good,"20200103")
