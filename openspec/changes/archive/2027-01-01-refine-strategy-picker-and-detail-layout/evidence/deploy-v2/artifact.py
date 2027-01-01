from pathlib import Path
import re,tarfile,hashlib,sys
def sha(b):return hashlib.sha256(b).hexdigest()
manifest=Path(__file__).resolve().parent.parent/'test-v2'/'dist.sha256'
assert sha(manifest.read_bytes())=='f8144aa8fef3cbb010ef29af390951a2de809fd2d2c189b234b856746a874e1c'
expected={s.split('  ',1)[1][2:]:s[:64] for s in manifest.read_text().splitlines()}
root=Path('dist')
names=[]
for p in root.rglob('*'):
    assert not p.is_symlink()
    if p.is_file():
        name=p.relative_to(root).as_posix()
        assert re.fullmatch(r'[A-Za-z0-9_./-]+',name) and '..' not in name and not name.endswith('.map')
        assert sha(p.read_bytes())==expected[name]
        names.append(name)
assert set(names)==set(expected) and len(names)==123
html=(root/'index.html').read_text()
refs=re.findall(r'(?:src|href)="/([^"]+)"',html)
assert len(refs)>=5 and all(r in expected and (root/r).stat().st_size for r in refs)
js=''.join(p.read_text() for p in (root/'assets').glob('*.js'))
assert 'baseURL:"/api/v1"' in js
assert not re.search(r'https?://(?:localhost|127\.0\.0\.1)(?::[0-9]+|/api)|-----BEGIN (?:RSA |EC |OPENSSH )?PRIVATE KEY-----|gh[pousr]_[A-Za-z0-9]{36}|AKIA[A-Z0-9]{16}',js)
print('index',expected['index.html'],refs,'same-origin API, static checks passed')
out=Path('web-a7b5752cbf8b.tar.gz')
if sys.argv[1:]==['create']:
    with tarfile.open(out,'x:gz',format=tarfile.USTAR_FORMAT) as t:
        for name in sorted(names):
            p=root/name
            info=tarfile.TarInfo(name)
            info.size=p.stat().st_size
            info.mode=0o644
            with p.open('rb') as f:t.addfile(info,f)
with tarfile.open(out,'r:gz') as t:
    assert t.getnames()==sorted(names)
    for member in t:
        assert member.isfile() and sha(t.extractfile(member).read())==expected[member.name]
print('checked',len(names),out.stat().st_size,out,sha(out.read_bytes()))
