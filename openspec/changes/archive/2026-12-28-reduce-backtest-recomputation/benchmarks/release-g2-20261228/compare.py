"""Offline source and artifact check for the two independent exports. No market data required."""
import hashlib, json, os, subprocess, tarfile
from pathlib import Path
def j(p):return json.loads(Path(p).read_text())
def h(p):return hashlib.sha256(Path(p).read_bytes()).hexdigest()
def git(*args):return subprocess.check_output(['git','-C',os.environ['BIND'],*args])
def diff(a,b):return git('diff','--no-ext-diff','--no-textconv','--binary','--full-index',a,b)
prod='2f0660472f03bc0bde404589f5c210f6a866cb66'
dev='62e483567c827f692e1efad228fa04eff9852fad'
old='0630438680f2b79cf29eb7f9d5bbac037af48dd6'
new='3172430f9b3f262324af8fe918dd8daffcce5bc0'
assert git('rev-parse','HEAD').decode().strip()==new
assert git('rev-parse',prod+'^').decode().strip()==dev
assert diff(prod,new)==diff(dev,old) and diff(dev,prod)==diff(old,new)
prev=git('rev-list','--reverse',dev+'..'+old).decode().split()
work=git('rev-list','--reverse',prod+'..'+new).decode().split()
assert len(prev)==len(work)==4
for a,b in zip(prev,work):
    assert diff(a+'^',a)==diff(b+'^',b)
    print('diff OK',a,b)
registry=j('../../isolation.json')['repos']['QuantLab']['exports']
t,b=[Path(os.environ[k]) for k in ('T','B')]
manifest={}
for entry in git('ls-tree','-rz',new).rstrip(b'\x00').split(b'\x00'):
    attr,name=entry.decode().split('\t',1)
    mode,kind,sha=attr.split()
    assert kind=='blob' and mode in ('100644','100755')
    manifest[name]=(sha,mode=='100755')
for n,root in ((11,t),(12,b)):
    e=j('export%d.json'%n)
    assert e['path']==str(root) and e['generation']==2 and e['run']==n
    assert all(e[k]==v for k,v in registry[n-1].items())
    assert e['digest']==hashlib.sha256(diff(prod,new)).hexdigest() and e['commit']==new
    assert e['tree']==git('rev-parse',new+'^{tree}').decode().strip()
    for item,(sha,x) in manifest.items():
        p=root/item
        assert p.is_file() and not p.is_symlink() and bool(p.stat().st_mode&0o111)==x,item
        raw=p.read_bytes()
        assert hashlib.sha1(b'blob '+str(len(raw)).encode()+b'\0'+raw).hexdigest()==sha,item
    extra=[str(p.relative_to(root)) for p in root.rglob('*') if p.is_file() and str(p.relative_to(root)) not in manifest]
    print('run',n,'OK',len(manifest),'tracked files, extras:',extra)
    assert not any(not (n==12 and name.startswith('dist/')) for name in extra)
def digests(f):return {s.split()[1]:s.split()[0] for s in Path(f).read_text().splitlines()}
files=digests('release.sha')
for item,sig in files.items():assert h(b/item)==sig,item
with tarfile.open(b/'dist/release-linux-amd64.tar') as a:
    assert len(a.getmembers())==4
    for info in a.getmembers():
        assert info.isfile() and hashlib.sha256(a.extractfile(info).read()).hexdigest()==files[info.name]
        print('archive OK',info.name,files[info.name])
old_files=digests(Path(os.environ['PRIOR'])/'build.sha')
assert {k for k,sig in files.items() if old_files.get(k)!=sig}=={'dist/mcp','dist/release-linux-amd64.tar'}
assert h(t/'app/mcp/infrastructure/oauth/store.go')==hashlib.sha256(git('show',prod+':app/mcp/infrastructure/oauth/store.go')).hexdigest()
print('Current renewal store preserved. Only mcp changed in Linux tar.')
