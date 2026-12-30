from pathlib import Path
import tarfile, hashlib, re, json, subprocess, sys
def sha(b):return hashlib.sha256(b).hexdigest()
def fs(f):return sha(f.read_bytes())
def read(file):
    return {s[66:]:s[:64] for s in file.read_text().splitlines() if s}
def manifest(d):
    return ''.join(f'{d[p]}  {p}\n' for p in sorted(d))
def directory(root):
    assert not any(p.is_symlink() for p in root.rglob('*'))
    return {p.relative_to(root).as_posix():fs(p) for p in root.rglob('*') if p.is_file()}
def archive(file):
    d={}
    with tarfile.open(file,'r:gz') as z:
        for a in z:
            p=Path(a.name)
            assert not p.is_absolute() and '..' not in p.parts and not a.issym() and not a.islnk()
            if a.isdir():continue
            assert a.isfile() and p.as_posix() not in d
            d[p.as_posix()]=sha(z.extractfile(a).read())
    return d
def info(d):return [len(d),sha(manifest(d).encode()),d["index.html"]]
repo,tests,build,prod,previous,oldpkg,oldweb,oldsrc,newpkg=map(Path,sys.argv[1:])
commit='246c95518a66d9568f3b8a589d6cc3a20efabb9e'
lines=subprocess.check_output(['git','-C',repo,'ls-tree','-rz',commit],text=True).rstrip('\0').split('\0')
for root in (tests,build):
    drift=[]
    for line in lines:
        a,f=line.split('\t',1)
        b=(root/f).read_bytes()
        if hashlib.sha1(f'blob {len(b)}\0'.encode()+b).hexdigest()!=a.split()[-1]:drift.append(f)
    print(root.name,'source files',len(lines),'changed',drift)
    assert drift==([] if root==tests else ['tsconfig.tsbuildinfo'])
d=archive(newpkg)
assert d==directory(tests/'dist')==directory(build/'dist')
assert archive(oldpkg)==read(previous)
print('diff vs test run 4',len(d.keys()-read(previous).keys()),'added',len(read(previous).keys()-d.keys()),'removed')
print('new sha256',sha(newpkg.read_bytes()))
Path('/private/tmp/ql-fb-retest-nhCYZZtv/final/web.sha256').write_text(manifest(d))
live=read(prod)
assert info(live)[1]=='2fd706b70d7eefd7b1fd3048d1e86ebdbe4f9610306b5dd7ccbb46c63d971ecf'
assert read(oldweb)==directory(oldsrc)
assert all(live[k]==v for k,v in read(oldweb).items())
assert sorted(k for k in d.keys()&live.keys() if d[k]!=live[k])==['index.html']
assert all(p.startswith('assets/') for p in d.keys()^live.keys())
refs=re.findall(r'(?:src|href)="(/[^"]+)"',(build/'dist/index.html').read_text())
assert all(k[1:] in d for k in refs)
code=''.join(p.read_text() for p in (build/'dist/assets').glob('*.js'))
assert '/api/v1' in code and '/forward/arena' in code
assert not any(v in code for v in ['http://localhost:','http://127.0.0.1:','-----BEGIN PRIVATE KEY-----','-----BEGIN RSA PRIVATE KEY-----','TUSHARE_TOKEN='])
print('direct refs',refs)
print('new',newpkg.name,newpkg.stat().st_size,fs(newpkg),'baseline original web files',len(read(oldweb)))
print('extra assets old-only',len(live.keys()-d.keys()),'new-only',len(d.keys()-live.keys()),'asset conflicts 0')
print(json.dumps(dict(live=info(live),candidate=info(d),published=info(live|d),rollback=info(d|live))))
