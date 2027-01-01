from pathlib import Path
import hashlib, tarfile, json
E=Path(__file__).parent
def sha(b):return hashlib.sha256(b).hexdigest()
for k in 'bf':
    test,build=[json.loads((E/(k+'-export-'+p+'.out')).read_text()) for p in ['test','build']]
    for key in ['tree','commit','releaseId','targetId']: assert test[key]==build[key]
    for key in ['path','purpose','run']: assert test[key]!=build[key]
    t,b=Path(test['path']),Path(build['path'])
    for file in (['go.mod','go.sum'] if k=='b' else ['package-lock.json']):
        assert (b/file).read_bytes()==(t/file).read_bytes()
        print(k,file,sha((b/file).read_bytes()))
    hashes=(E/(k+'-artifact.sha256')).read_text().splitlines()
    h,f=hashes[-1].split()
    assert sha((b/f).read_bytes())==h
    folder=b/('artifacts' if k=='b' else 'dist')
    paths={x.relative_to(folder).as_posix():sha(x.read_bytes()) for x in folder.rglob('*') if x.is_file()}
    with tarfile.open(b/f) as a:
        ft=[m for m in a.getmembers() if not m.isdir()]
        assert all(m.isfile() for m in ft) and len(ft)==len(paths)
        assert {Path(m.name).as_posix():sha(a.extractfile(m).read()) for m in ft}==paths
    if k=='f':
        assert paths=={x.relative_to(t/'dist').as_posix():sha(x.read_bytes()) for x in (t/'dist').rglob('*') if x.is_file()}
    print('PASS',k,len(paths),h,f)

