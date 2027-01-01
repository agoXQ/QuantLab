from pathlib import Path
import tarfile,hashlib,sys
def sha(f):return hashlib.sha256(f.read_bytes()).hexdigest()
root=sys.argv[1]
for s in ['retest','build']:
 p=Path(root+'-f-'+s)
 files=sorted((p/'dist').rglob('*'))
 assert files and not any(f.is_symlink() for f in files)
 manifest={str(f.relative_to(p)):sha(f) for f in files if f.is_file()}
 Path(s+'.sha256').write_text(''.join(v+'  '+k+'\n' for k,v in manifest.items()))
 print(s,len(manifest),'files',manifest['dist/index.html'])
assert Path('retest.sha256').read_bytes()==Path('build.sha256').read_bytes()
for k,archive,listing,prefix in [('f','web-7259c8c1.tar.gz','build.sha256','dist/'),('b','release/reset-d31ecca2.tar.gz','../test-02/b-release.sha256','')]:
 p=Path(root+('-b-final' if k=='b' else '-f-build'))/archive
 expected={line.split('  ',1)[1]:line.split('  ',1)[0] for line in Path(listing).read_text().splitlines()}
 with tarfile.open(p,'r:gz') as t:
  for m in t:
   assert m.isfile() and not Path(m.name).is_absolute() and '..' not in Path(m.name).parts
   assert expected.pop(prefix+m.name)==hashlib.sha256(t.extractfile(m).read()).hexdigest()
  assert not expected
 print(archive,sha(p),'all contents verified')

