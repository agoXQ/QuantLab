from pathlib import Path
import tarfile, hashlib, json, re
import sys

base = Path(__file__).resolve().parent
spec = base.parent
out = json.loads((spec/'isolation.json').read_text())['repos']
prior = spec.parent/'archive/2026-12-29-show-market-overview-date/release-evidence'
def digest(buf):
    return hashlib.sha256(buf).hexdigest()

def manifest(files):
    return ''.join(f'{files[p]}  {p}\n' for p in sorted(files, key=lambda name:name.encode())).encode()

def load_prior(path):
    return {p:sha for sha,p in [line.split('  ', 1) for line in path.read_text().splitlines()]}

def verify(repo, run, name, folder):
    item = next(r for r in out[repo]['exports'] if r['run']==run)
    root = Path(item['path'])
    archive = root/name
    files = {}
    with tarfile.open(archive, 'r:gz') as tar:
        for entry in tar:
            assert not entry.name.startswith('/') and '..' not in Path(entry.name).parts
            if entry.isdir():
                continue
            p = str(Path(entry.name))
            assert entry.isfile() and p not in files
            if repo=='QuantLab':
                assert entry.mode & 0o111
            files[p]=digest(tar.extractfile(entry).read())
    dist = root/folder
    assert not any(p.is_symlink() for p in dist.rglob('*'))
    assert files == {str(p.relative_to(dist)):digest(p.read_bytes()) for p in dist.rglob('*') if p.is_file()}
    print(repo,item['commit'],len(files),name,archive.stat().st_size,digest(archive.read_bytes()))
    return dist,files

backend,services=verify('QuantLab',4,'fund-services.tar.gz','out')
assert set(services)=={'market','gateway'}
print(services)
web,files=verify('QuantLab-FE',8,'fund-web.tar.gz','dist')
refs=re.findall(r'(?:src|href)="(/[^"]+)"',(web/'index.html').read_text())
assert len(refs)>=3 and all(ref[1:] in files for ref in refs)
print('local HTML references',refs)
js='\n'.join(p.read_text() for p in (web/'assets').glob('*.js'))
assert 'baseURL:"/api/v1"' in js and '/markets/' in js and '"funds/rankings"' in js
assert not re.search(r'https?://(?:localhost|127\.0\.0\.1)(?::\d+)?/api|-----BEGIN (?:RSA |EC |OPENSSH )?PRIVATE KEY-----|AKIA[A-Z0-9]{16}',js)
assert '市场宽度' in next((web/'assets').glob('MarketCenter-*.js')).read_text()
old=load_prior(prior/'7e7b1b1.sha256')
for p,sha in load_prior(prior/'live-ba9bc15.sha256').items():
    if p.startswith('assets/'):
        old.setdefault(p,sha)
assert digest(manifest(old))=='0b4ca943cb47f27682d53cbadd7d664eb14e21342f018a5c17a521c9c6642e62'
diff={p for p in old.keys() & files.keys() if old[p]!=files[p]}
assert diff=={'index.html'},diff
merged=dict(files)
for p,sha in old.items():
    if p.startswith('assets/'):
        merged.setdefault(p,sha)
assert all(merged.get(p)==h for p,h in old.items() if p.startswith('assets/'))
print('index.html',files['index.html'],'assets retained',len(merged)-len(files))
for name,entries in [('web',files),('merged',merged)]:
    data=manifest(entries)
    print(name,len(entries),digest(data))
    if '--write' in sys.argv:
        (base/(name+'.sha256')).write_bytes(data)
    else:
        assert (base/(name+'.sha256')).read_bytes()==data
