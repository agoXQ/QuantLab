"""Local file rehearsal only. No network, service execution, or production changes."""
from hashlib import sha256
import json
from pathlib import Path
import os
import re
import shutil
import tempfile

if not __debug__:
    raise RuntimeError('Run checks without Python optimization')
here = Path(__file__).resolve().parent
change = here.parent.parent
def build(spec, repo):
    delivery = json.loads((spec / 'gates.json').read_text())['deliveries'][repo]
    exports = json.loads((spec / 'isolation.json').read_text())['repos'][repo]['exports']
    export, = [x for x in exports if x['run'] == delivery['buildRun']]
    return Path(export['path']) / 'dist'


def digest(path):
    return sha256(path.read_bytes()).hexdigest()


def manifest(path):
    return {s[66:]: s[:64] for s in path.read_text().splitlines()}


def tree(folder):
    return {str(p.relative_to(folder)): digest(p) for p in folder.rglob('*') if p.is_file()}


import tarfile
prior = Path.home()/'.devflow/test-runs/filter-1231-01'
old_files = {k:prior/'BE6-build/bundle/bin'/k for k in ('market','gateway')}
old_sha = {'market':'4e035fc98ae5afc315166295447115090cdf191bf1cabefba1ce097c46a51908',
           'gateway':'159e2e548946c495626fead705a2693b393642a7b9dc34fe2d3a17fc583d2afe'}
new_files = {k:build(change,'QuantLab')/k for k in old_files}
old_web = prior/'FE4-build/dist'
new_web = build(change,'QuantLab-FE')
assert digest(here/'current.sha256')=='32610d430ced8df21ced87d7e1d24e0259b79b70fe41d10b6f97b70ed9041291'
live = manifest(here/'current.sha256')
old = tree(old_web)
assert all(live.get(k)==h for k,h in old.items())
assert all(k.startswith('assets/') for k in live.keys()-old.keys())
def record(name,data):
    content=''.join(data[k]+'  '+k+'\n' for k in sorted(data)).encode()
    p=here/(name+'.sha256')
    if not p.exists():
        with p.open('xb') as out: out.write(content)
    assert p.read_bytes()==content
    print(name,len(data),sha256(content).hexdigest())
def package(repo):
    d=json.loads((change/'gates.json').read_text())['deliveries'][repo]
    root=build(change,repo).parent
    p=root/d['file']
    assert not p.is_symlink() and digest(p)==d['artifact']
    print(repo,d['commit'],p.stat().st_size,d['artifact'])
    files={}
    with tarfile.open(p) as tar:
        for m in tar:
            assert not Path(m.name).is_absolute() and '..' not in Path(m.name).parts
            if m.isdir():continue
            assert m.isfile() and not m.name.startswith('./')
            if repo=='QuantLab':
                assert m.name in old_files and m.mode & 0o777 == 0o755
                key=m.name
            else:
                assert m.name.startswith('dist/')
                key=m.name[5:]
            assert key not in files
            files[key]=sha256(tar.extractfile(m).read()).hexdigest()
    return files
new_sha=package('QuantLab')
new=package('QuantLab-FE')
assert tree(new_web)==new and new_sha=={k:digest(p) for k,p in new_files.items()}
record('services',new_sha)
record('web',new)
assert {k for k in live.keys()|new.keys() if not k.startswith('assets/') and live.get(k)!=new.get(k)}=={'index.html'}
for name,a,b in [('merged',new,live),('reverse',live,new)]:
    both=dict(a)
    for k,h in b.items():
        if k.startswith('assets/'):assert both.setdefault(k,h)==h
    record(name,both)
assert tree(old_web) == old and tree(new_web) == new
assert {k: digest(v) for k, v in old_files.items()} == old_sha
assert {k: digest(v) for k, v in new_files.items()} == new_sha
print('local inputs validated, services 2+2, web', len(old), len(new))
for direction, a, b in [('merged', new, manifest(here / 'current.sha256')),
                        ('reverse', manifest(here / 'current.sha256'), new)]:
    result = dict(a)
    for key, value in b.items():
        if key.startswith('assets/'):
            assert result.setdefault(key, value) == value
    assert result == manifest(here / (direction + '.sha256'))
    print(direction, 'full manifest only', len(result), 'PASS')


with tempfile.TemporaryDirectory(prefix='ql-asd-local-drill-', dir='/private/tmp') as tmp:
    root = Path(tmp)
    site, fresh, fallback = [root / k for k in ['previous', 'fresh', 'fallback']]
    current = root / 'current'
    for target, source, extra, hashes in [(site, old_web, None, {}),
                                          (fresh, new_web, old_web, old),
                                          (fallback, old_web, new_web, new)]:
        shutil.copytree(source, target)
        for name, expected in hashes.items():
            if not name.startswith('assets/'):
                continue
            path = target / name
            if not path.exists():
                path.parent.mkdir(parents=True, exist_ok=True)
                shutil.copyfile(extra / name, path)
            assert digest(path) == expected
        if extra:
            index = new if target == fresh else old
            combined = dict(index)
            combined.update({k: v for k, v in hashes.items() if k.startswith('assets/')})
            assert tree(target) == combined
            for entry in (site, fresh):
                for ref in re.findall(r'(?:href|src)="(/[^"]+\.(?:js|css))"', (entry / 'index.html').read_text()):
                    assert digest(target / ref[1:]) == digest(entry / ref[1:])
            print('physical', target.name, len(combined), 'files, both entry asset sets PASS')

    def switch(expected, target):
        if current.resolve() != expected:
            return False
        link = root / 'next'
        link.symlink_to(target)
        os.replace(link, current)
        assert current.resolve() == target
        return True

    def install(key, source, expected):
        stage = root / (key + '.next')
        shutil.copy(source, stage)
        assert digest(stage) == expected and os.access(stage, os.X_OK)
        os.replace(stage, root / key)
        assert digest(root / key) == expected

    current.symlink_to(site)
    for key in old_files:
        install(key, old_files[key], old_sha[key])
    for stop in ['market', 'gateway', 'web', 'complete']:
        assert current.resolve() == site
        for key in old_files:
            install(key, new_files[key], new_sha[key])
            if stop == key:
                break
        if stop in ['web', 'complete']:
            assert switch(site, fresh)
            assert digest(current / 'index.html') == new['index.html']
            assert not switch(site, fallback) and current.resolve() == fresh
        if stop == 'complete':
            assert {k: digest(root / k) for k in old_files} == new_sha
            print('file activation and stale-link refusal PASS')
            break
        restored = []
        if current.resolve() == fresh:
            assert switch(fresh, fallback)
            restored.append('web')
        for key in reversed(list(old_files)):
            if digest(root / key) == new_sha[key]:
                install(key, old_files[key], old_sha[key])
                restored.append(key)
        assert {k: digest(root / k) for k in old_files} == old_sha
        assert digest(current / 'index.html') == old['index.html']
        print('simulated stop after', stop, 'restored', ','.join(restored), 'PASS')
        if current.resolve() == fallback:
            assert switch(fallback, site)
print('Only local files tested. No service restart, concurrent lock test, live database recovery or production smoke.')
