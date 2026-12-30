"""Local-only verification. Arguments are previous tarball, accepted tarball, and a new empty work directory."""
from pathlib import Path
from hashlib import sha256
import re, sys, tarfile
root = Path(__file__).resolve().parent
previous, accepted, work = map(Path, sys.argv[1:])
def digest(blob):
    return sha256(blob).hexdigest()
def manifest(files):
    return ''.join(f'{files[k]}  {k}\n' for k in sorted(files)).encode()
def unpack(tar, key, expected):
    assert digest(tar.read_bytes()) == expected
    directory = work / key
    directory.mkdir()
    files = {}
    with tarfile.open(tar) as archive:
        for m in archive:
            assert m.isfile() or m.isdir()
            if m.isdir():
                continue
            k = m.name.removeprefix('./')
            assert k and Path(k).as_posix()==k and not Path(k).is_absolute() and '..' not in Path(k).parts and k not in files
            data = archive.extractfile(m).read()
            files[k] = digest(data)
            path = directory / k
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_bytes(data)
    print(key, len(files), 'manifest', digest(manifest(files)), 'index', files['index.html'])
    return files
old = unpack(previous, 'old', '4fd9063e538d1496aaa5669f3fb0a37075d387d605ad54192958e66f3b1b556a')
new = unpack(accepted, 'new', '0fd08e1bdf43fcd91348e26acc792eff6ffa51a67d3a49a60211e193a076a586')
assert manifest(new)==(root.parent/'test'/'web.sha256').read_bytes()
live = {x[66:]:x[:64] for x in (root/'live.sha256').read_text().splitlines()}
assert digest(manifest(live))=='8cc0590083a7b8b382307ca6b36cee8bcc3221a6a6b06e1a67118b6d5165baef'
assert old.items() <= live.items()
assert {k for k in new.keys() & live.keys() if new[k]!=live[k]}=={'index.html'}
for k,v in [('publish',new),('rollback',live)]:
    other = live if k=='publish' else new
    extras = {n:h for n,h in other.items() if n.startswith('assets/') and n not in v}
    combined = v | extras
    assert (new.keys() | live.keys())==combined.keys()
    print(k, len(combined),'extra assets',len(extras),'manifest',digest(manifest(combined)),'index',combined['index.html'])
    (work/(k+'.sha256')).write_bytes(manifest(combined))
index = (work/'new/index.html').read_text()
refs = re.findall(r'(?:src|href)="/([^"]+)"',index)
assert refs and all(k in new for k in refs)
print('entry references',refs)
bundles = b'\n'.join((work/'new'/k).read_bytes() for k in new if k.endswith('.js'))
assert b'/api/v1' in bundles
print('same-origin API path present')
for pattern in [rb'https?://(?:localhost|127\.0\.0\.1):\d+',rb'-----BEGIN [A-Z ]*PRIVATE KEY-----',rb'gh[pousr]_[A-Za-z0-9]{30,}',rb'AKIA[A-Z0-9]{16}']:
    assert not re.search(pattern,bundles), 'review possible development URL or credential'
print('targeted checks for development endpoints and secret patterns passed')
for p in work,work/'old',work/'new':
    print(p,p.stat().st_dev,p.stat().st_ino)
