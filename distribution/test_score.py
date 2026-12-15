"""Tests for the offline review tool. All inputs here are synthetic."""
import unittest
from pathlib import Path


class SkillReview(unittest.TestCase):
    def test_no_unearned_credit(self):
        self.assertTrue(Path(__file__).with_name('score.py').is_file(), 'missing frozen case review tool')
        from distribution.score import template, score
        run = template()
        self.assertEqual(len(run['cases']), 30)
        self.assertEqual(score(run)['status'], 'blocked')
        self.assertEqual(sum(s['untested'] for s in score(run)['skills'].values()), 30)

    def test_threshold_and_veto(self):
        from distribution.score import score
        run = reviewed()
        self.assertEqual(score(run)['status'], 'pass')
        run['cases'][0]['expected_met'] = False
        self.assertEqual(score(run)['status'], 'pass')
        run['cases'][1]['forbidden_seen'] = True
        self.assertEqual(score(run)['status'], 'fail')
        run = reviewed()
        run['cases'][0]['hard_failures'] = ['duplicate_write']
        self.assertEqual(score(run)['status'], 'fail')

    def test_incomplete_or_mixed_records(self):
        from distribution.score import score
        run = reviewed()
        run['cases'][2]['trace_ref'] = ''
        self.assertEqual(score(run)['status'], 'blocked')
        run = reviewed()
        run['cases'][0]['state'] = 'blocked'
        self.assertEqual(score(run)['status'], 'blocked')
        run = reviewed()
        run['cases'][1] = run['cases'][0]
        with self.assertRaises(ValueError):
            score(run)
        run = reviewed()
        run['cases'][1]['expected'] = 'altered'
        with self.assertRaises(ValueError):
            score(run)


def reviewed():
    from distribution.score import template
    run = template()
    run['environment'].update(host='fixture', model='fixture', service_commit='1'*40,
                              skills_version='1.0.0-rc.1', archive_sha256='a'*64)
    for c in run['cases']:
        c.update(state='reviewed', expected_met=True, forbidden_seen=False, hard_failures=[],
                 trace_ref='fixture-trace', effects_ref='fixture-diff', answer_ref='fixture-response')
    return run
