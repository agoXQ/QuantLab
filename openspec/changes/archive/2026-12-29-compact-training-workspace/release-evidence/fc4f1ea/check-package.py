import sys,os,hashlib,tarfile,re
from pathlib import Path,PurePosixPath
archive,build,trial,old,target=sys.argv[1:]
target=Path(target)
target.mkdir(parents=True,exist_ok=True)
def sha(b):return hashlib.sha256(b).hexdigest()
def manifest(m,f):
    data=''.join(f'{m[n]}  {n}\n' for n in sorted(m)).encode()
    (target/f).write_bytes(data)
    print(f,len(m),sha(data))
def paths(root):
    return {p.relative_to(root).as_posix():sha(p.read_bytes()) for p in Path(root).rglob('*') if p.is_file() and not p.is_symlink()}
def require_asset(name):
    assert name in files,name
    return name
files={}
with tarfile.open(archive,'r:gz') as t:
    for item in t:
        n=PurePosixPath(item.name)
        assert not n.is_absolute() and '..' not in n.parts and not any(part.startswith('.') for part in n.parts),n
        if item.isdir():continue
        assert item.isfile() and str(n) not in files,n
        files[str(n)]=t.extractfile(item).read()
assert len(files)>0
dig={n:sha(b) for n,b in files.items()}
assert dig==paths(build)==paths(trial)
print('Package',Path(archive).stat().st_size,sha(Path(archive).read_bytes()))
print('Content verified vs. both dist trees, bytes',sum(map(len,files.values())))
manifest(dig,'web.sha256')
print('index.html',dig['index.html'])
html=files['index.html'].decode()
assert len(html)>100
entries=re.findall('(?:src|href)="(/[^"]+)"',html)
print('Entry assets', [require_asset(n[1:]) for n in entries])
assert len(entries)>=5
references=set()
for n,b in files.items():
    if n.endswith(('.js','.css')):
        s=b.decode()
        for name in re.findall(r'''["'](?:\./|/?assets/)([A-Za-z0-9._-]+\.(?:js|css))["']''',s):
            references.add(require_asset('assets/'+name))
        assert not re.search(r'https?://(?:localhost|127\.0\.0\.1|0\.0\.0\.0)(?::\d+)?/api|BEGIN (?:RSA |OPENSSH )?PRIVATE KEY|ql-fc4f1ea-demo|本机只读预览|127\.0\.0\.1:53883',s),n
print('Referenced styles and scripts',len(references))
js=b'\n'.join(b for n,b in files.items() if n.endswith('.js'))
print('Same-origin API',js.count(b'baseURL:"/api/v1"'))
assert b'baseURL:"/api/v1"' in js
for prefix in ['Trainings-','TrainingKLineChart-','MarketCenter-','marketDashboard-']:
    matches=[n for n in files if n.startswith('assets/'+prefix)]
    assert matches,prefix
    print('Chunk',matches)
assert b'funds/rankings' in js
prior={s[66:]:s[:64] for s in Path(old).read_text().splitlines()}
keep={k:v for k,v in prior.items() if k.startswith('assets/') and k not in dig}
collisions=[k for k in prior.keys()&dig.keys() if prior[k]!=dig[k]]
assert collisions==['index.html'],collisions
print('Same-named changes',collisions,'Retained older assets',len(keep))
manifest({**keep,**dig},'merged.sha256')
assert set(prior)-set(keep)-set(dig)==set()
print('PASS')
