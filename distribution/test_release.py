import hashlib
import json
import shutil
import subprocess
import sys
import unittest
import zipfile
from pathlib import Path
from tempfile import TemporaryDirectory

ROOT = Path(__file__).resolve().parent


class Release(unittest.TestCase):
    def test_packages(self):
        self.assertTrue((ROOT / 'release.py').is_file(), 'missing package builder')
        with TemporaryDirectory() as temp:
            base = Path(temp)
            for version in ['1.0.0-rc.1', '1.0.0-rc.2', '1.0.0-rc.1']:
                subprocess.run([sys.executable, ROOT / 'release.py', version, base], check=True)
            index = json.loads((base / 'releases.json').read_text())
            self.assertEqual(len(index['versions']), 2)
            self.assertEqual(index['current'], '1.0.0-rc.1')
            folder = base / index['current']
            packages = json.loads((folder / 'manifest.json').read_text())['packages']
            self.assertEqual(len(packages), 6)
            singles = {}
            cloud = base / 'asset'
            cloud.write_text('private')
            for pkg in packages:
                path = folder / pkg['file']
                self.assertEqual(hashlib.sha256(path.read_bytes()).hexdigest(), pkg['sha256'])
                with zipfile.ZipFile(path) as archive:
                    data = {n: archive.read(n) for n in archive.namelist()}
                    self.assertTrue(all(n.endswith('.md') and '..' not in n and not n.startswith('/') for n in data))
                    if pkg['name'] == 'all':
                        bundle = data
                        continue
                    self.assertIn(pkg['name']+'/SKILL.md', data)
                    self.assertTrue(pkg['tools'])
                    singles.update(data)
                    for version in index['versions'] + [index['current']]:
                        with zipfile.ZipFile(base / version / path.name) as install:
                            install.extractall(base / 'local')
                        self.assertIn(version, (base/'local'/pkg['name']/'INSTALL.md').read_text())
                    shutil.rmtree(base / 'local' / pkg['name'])
                    self.assertEqual(cloud.read_text(), 'private')
            self.assertEqual(bundle, singles)

    def test_reproducible_and_immutable(self):
        from distribution.release import build
        with TemporaryDirectory() as temp:
            first, second = Path(temp)/'first', Path(temp)/'second'
            version = '1.0.0-rc.1'
            for base in first, second:
                build(version, base)
            for path in first.rglob('*'):
                if path.is_file():
                    self.assertEqual(path.read_bytes(), (second/path.relative_to(first)).read_bytes())
            (first/version/'quantlab-skills.zip').write_bytes(b'changed')
            with self.assertRaises(ValueError):
                build(version, first)
            with self.assertRaises(ValueError):
                build('../bad', second)

    def test_rollback_checks_offline_artifacts_before_switching(self):
        from distribution import release
        self.assertTrue(hasattr(release, 'rollback'), 'missing verified release rollback')
        with TemporaryDirectory() as temp:
            base = Path(temp)
            old, current = '1.0.0-rc.1', '1.0.0-rc.2'
            release.build(old, base)
            release.build(current, base)
            index = base / 'releases.json'
            before = index.read_bytes()
            target = base / old / 'quantlab-skills.zip'
            original = target.read_bytes()
            target.write_bytes(b'truncated')
            with self.assertRaises(ValueError):
                release.rollback(old, base)
            self.assertEqual(index.read_bytes(), before)
            target.write_bytes(original)
            release.rollback(old, base)
            self.assertEqual(json.loads(index.read_text()), dict(current=old, versions=[old,current]))
            self.assertEqual(target.read_bytes(), original)
            release.rollback(current, base)
            self.assertEqual(index.read_bytes(), before)
            with self.assertRaises(ValueError):
                release.rollback('../escape', base)

    def test_unsafe_input(self):
        from distribution.release import validate
        for name, data in [('run.sh', 'echo unsafe'), ('../guide.md','hello'),
                           ('SKILL.md','Authorization: Bearer abcdefghijk'),
                           ('examples.md','[escape](../../private)'),
                           ('examples.md','alice@example.org')]:
            with self.assertRaises(ValueError):
                validate(name, data)
