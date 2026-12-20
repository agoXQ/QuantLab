import unittest
from verify_cutover import next_step

class Cutover(unittest.TestCase):
    def test_preflight(self):
        self.assertEqual(next_step(False, True, None), 'stop')
        self.assertEqual(next_step(True, False, None), 'stop')
        self.assertEqual(next_step(True, True, None), 'switch')
    def test_failed_smoke(self):
        self.assertEqual(next_step(True, True, False), 'rollback')
        self.assertEqual(next_step(True, True, True), 'resume')
