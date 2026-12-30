import copy
import hashlib
import os
from pathlib import Path
import stat
import tempfile
import unittest
from unittest.mock import patch

import cleanup


def record(path, role, purpose="release-1-program"):
    s = path.lstat()
    return dict(path=str(path), dev=s.st_dev, ino=s.st_ino, nlink=s.st_nlink,
                mode=stat.S_IMODE(s.st_mode), uid=s.st_uid, gid=s.st_gid,
                size=s.st_size, mtime_ns=s.st_mtime_ns, ctime_ns=s.st_ctime_ns,
                sha256=hashlib.sha256(path.read_bytes()).hexdigest(),
                purpose=purpose, role=role)


class Cleanup(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.base = Path(tmp.name).resolve()
        self.sys, self.data = self.base / 'system', self.base / 'data'
        for root in (self.sys, self.data):
            root.mkdir(mode=0o700)
        roots = {r: r.stat().st_dev for r in (self.sys, self.data)}
        self.enter(patch.object(cleanup, 'ROOTS', roots))
        links = '\n'.join(sorted('saved/' + str(i) for i in range(48)))
        self.enter(patch.object(cleanup, 'LINKS_SHA256', hashlib.sha256(links.encode()).hexdigest(),
                                create=True))
        if not hasattr(os, 'listxattr'):  # macOS Python fixture, target host is Linux
            self.enter(patch.object(os, 'listxattr', create=True, return_value=[]))
        self.refs = self.enter(patch.object(cleanup, '_references', return_value=set()))
        for i in range(48):
            p = self.file(self.data / 'saved' / str(i))
            link = self.sys / 'saved' / p.name
            link.parent.mkdir(exist_ok=True)
            link.symlink_to(p)
        self.src = self.file(self.sys / 'finished' / 'program')
        self.keep = self.file(self.data / 'retained' / 'program')
        self.manifest = {'items': [self.pair(self.src, self.keep)]}

    def enter(self, p):
        item = p.start()
        self.addCleanup(p.stop)
        return item

    def pair(self, src, keep):
        return {'copy': record(src, 'expired-copy'),
                'keep': record(keep, 'verified-replacement'),
                'review': 'release-1-closed', 'references': []}

    def file(self, path):
        path.parent.mkdir(exist_ok=True)
        path.write_bytes(b'payload')
        os.utime(path, ns=(1000000000, 1000000000))
        return path

    def test_no_verified_increment_no_deletion(self):
        for unverified in (None, False, 1, "yes"):
            r = cleanup.run(self.manifest, unverified, True)
            self.assertEqual(r['status'], 'blocked')
            self.assertTrue(self.src.exists())

    def test_preview_then_apply_single_duplicate(self):
        preview = cleanup.run(self.manifest, True)
        self.assertEqual(preview['status'], 'preview')
        self.assertEqual(preview['eligible'], [str(self.src)])
        self.assertTrue(self.src.exists())
        r = cleanup.run(self.manifest, True, True)
        self.assertEqual(r['status'], 'complete')
        self.assertEqual(r['removed'], [str(self.src)])
        self.assertFalse(self.src.exists())
        self.assertEqual(self.keep.read_bytes(), b'payload')
        for root in (self.sys, self.data):
            key = str(root)
            self.assertEqual(r['released'][key], r['after'][key] - r['before'][key])
            for i in range(48):
                p = root / 'saved' / str(i)
                self.assertIn(str(p), r['kept'])
                self.assertEqual(p.read_bytes(), b'payload')

    def test_empty_list_protects_all_and_reports_zero(self):
        r = cleanup.run({'items': []}, True, True)
        self.assertEqual(r['status'], 'complete')
        self.assertEqual(len(r['kept']), 98)
        self.assertEqual(r['removed'], [])

    def test_distinct_purposes_unknown_or_referenced(self):
        for mutation in (lambda p: p['keep'].update(purpose='another-release'),
                         lambda p: p.update(references=['restore']),
                         lambda p: p.update(review=''),
                         lambda p: p['copy'].update(role='latest'),
                         lambda p: p['copy'].update(role='failed'),
                         lambda p: p['copy'].update(role='unknown')):
            m = copy.deepcopy(self.manifest)
            mutation(m['items'][0])
            r = cleanup.run(m, True, True)
            self.assertFalse(r['removed'])
            self.assertTrue(self.src.exists())
        self.refs.return_value = {self.src}
        self.assertFalse(cleanup.run(self.manifest, True, True)['removed'])
        self.assertTrue(self.src.exists())

    def test_protected_links_targets_metadata_and_aliases(self):
        for src in (self.data / 'saved' / '2', self.sys / 'saved' / '2',
                    self.file(self.sys / 'current' / 'program'),
                    self.file(self.sys / 'finished' / 'options.conf'),
                    self.file(self.sys / 'finished' / 'market.dump'),
                    self.file(self.base / 'outside')):
            result = cleanup.run({'items': [self.pair(src, self.keep)]}, True, True)
            self.assertFalse(result['removed'], src)
            self.assertTrue(src.exists())
        os.link(self.src, self.sys / 'hard')
        self.assertFalse(cleanup.run({'items': [self.pair(self.src, self.keep)]},
                                     True, True)['removed'])
        self.assertTrue(self.src.exists())

    def test_absent_replacement_drift_and_incomplete_checks_stop_all(self):
        for field, value in [('mtime_ns', 0), ('sha256', '1' * 64), ('dev', 0),
                             ('mode', 0), ('uid', 10002), ('ino', 0)]:
            m = copy.deepcopy(self.manifest)
            m['items'][0]['keep'][field] = value
            self.assertEqual(cleanup.run(m, True, True)['status'], 'stopped')
            self.assertTrue(self.src.exists())
        self.keep.unlink()
        self.assertEqual(cleanup.run(self.manifest, True, True)['status'], 'stopped')
        self.assertTrue(self.src.exists())

    def test_replacement_never_becomes_a_deletion_target(self):
        other = self.file(self.sys / 'finished' / 'other')
        self.manifest['items'].append(self.pair(self.keep, other))
        self.assertEqual(cleanup.run(self.manifest, True, True)['status'], 'stopped')
        self.assertTrue(self.src.exists())
        self.assertTrue(self.keep.exists())

    def test_replaced_between_check_and_removal_keeps_other_files(self):
        other = self.file(self.sys / 'finished' / 'other')
        self.manifest['items'].append(self.pair(other, self.keep))
        rename = os.rename

        def swap(*args, **kwargs):
            self.src.unlink()
            self.src.write_bytes(b'new content')
            return rename(*args, **kwargs)

        with patch.object(os, 'rename', side_effect=swap):
            r = cleanup.run(self.manifest, True, True)
        self.assertEqual(r['status'], 'stopped')
        self.assertEqual(r['removed'], [])
        self.assertEqual(self.src.read_bytes(), b'new content')
        self.assertTrue(other.exists())

    def test_unknown_reference_scan_is_not_approval(self):
        self.refs.side_effect = PermissionError('scan unavailable')
        r = cleanup.run(self.manifest, True, True)
        self.assertEqual(r['status'], 'stopped')
        self.assertTrue(self.src.exists())

    def test_broken_protected_link_blocks_deletion(self):
        (self.data / 'saved' / '2').unlink()
        self.assertEqual(cleanup.run(self.manifest, True, True)['status'], 'stopped')
        self.assertTrue(self.src.exists())

    def test_substituted_recovery_link_cannot_pass_by_count(self):
        (self.sys / 'saved' / '0').unlink()
        new = self.data / 'saved' / 'new'
        (self.data / 'saved' / '0').rename(new)
        (self.sys / 'saved' / 'new').symlink_to(new)
        r = cleanup.run(self.manifest, True, True)
        self.assertEqual(r['status'], 'stopped')
        self.assertTrue(self.src.exists())

    def test_failed_after_one_retains_remaining_and_reports_removed(self):
        second = self.file(self.sys / 'finished' / 'second')
        last = self.file(self.sys / 'finished' / 'last')
        self.manifest['items'] += [self.pair(second, self.keep), self.pair(last, self.keep)]
        rename = os.rename

        def fail_second(src, *args, **kwargs):
            if src == second.name:
                raise OSError('cannot isolate second')
            return rename(src, *args, **kwargs)

        with patch.object(os, 'rename', side_effect=fail_second):
            r = cleanup.run(self.manifest, True, True)
        self.assertEqual(r['status'], 'stopped')
        self.assertEqual(r['removed'], [str(self.src)])
        self.assertTrue(second.exists())
        self.assertTrue(last.exists())
        self.assertTrue(self.keep.exists())
        self.assertNotEqual(r['kept'][str(second)], 'preview only')

    def test_replacement_underlying_metadata_must_match(self):
        os.chmod(self.keep, 0o600)
        os.chmod(self.src, 0o644)
        r = cleanup.run({'items': [self.pair(self.src, self.keep)]}, True, True)
        self.assertFalse(r['removed'])
        self.assertTrue(self.src.exists())

    def test_new_hardlink_stops_before_any_previous_candidate(self):
        other = self.file(self.sys / 'finished' / 'other')
        self.manifest['items'].append(self.pair(other, self.keep))
        os.link(other, self.sys / 'another')
        r = cleanup.run(self.manifest, True, True)
        self.assertEqual(r['status'], 'stopped')
        self.assertTrue(self.src.exists())
        self.assertTrue(other.exists())

    def test_extra_undeclared_state_rejected(self):
        self.manifest['items'][0]['copy']['state'] = 'failed'
        result = cleanup.run(self.manifest, True, True)
        self.assertEqual(result['status'], 'stopped')
        self.assertTrue(self.src.exists())
