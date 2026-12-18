import unittest
from stages import pair

class TestStages(unittest.TestCase):
    def test_pair(self):
        a=dict(can_submit=True,capital=100000,strategy_id="11",version_id="15",
               data_quality_mode="research",task_count=1,requested_universe_count=5585,
               universe_count=4201,excluded_count=1384,universe_digest="a",
               start="2020-01-01",end="2020-01-31")
        b=dict(a,strategy_id="13",version_id="17")
        self.assertTrue(pair([a,b]))
        for bad in (dict(capital=1000000),dict(universe_digest="b"),dict(excluded_count=0),dict(version_id="15")):
            self.assertFalse(pair([a,dict(b,**bad)]))
