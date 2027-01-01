import unittest
from reset_policy import compile_policy, SOURCES


class PolicyTest(unittest.TestCase):
    def test_requires_all_sources(self):
        for name in SOURCES:
            with self.assertRaises(ValueError):
                compile_policy({key: False for key in SOURCES if key != name})

    def test_union(self):
        sources = dict(zip(SOURCES, ['3', '4,5', '5,6', {
            'enabled': True, 'targets': [{'admins': ['7'], 'readers': ['8']}]}]))
        self.assertEqual(compile_policy(sources)['protected_ids'], [1,3,4,5,6,7,8])
        for malformed in ['', '0', '1x', '1,', -1]:
            with self.assertRaises(ValueError):
                compile_policy({**sources, SOURCES[1]: malformed})
