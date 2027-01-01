from pathlib import Path
import tarfile,json,hashlib,re
for i,k in enumerate('bf'):
 m=json.load(open(k+'-input.json'))
 m['execution']=dict(op='merge',operationId='merge-'+["boards-c4e49443-0101-01","web-boards-7d624ab0-0101-01"][i],permission='验收通过，继续部署上线吧')
 Path(k+'-merge.json').write_text(json.dumps(m,ensure_ascii=False,indent=2))
 p=Path(["/Users/agoxq/.devflow/test-runs/boards-0101-g1-b-build","/Users/agoxq/.devflow/test-runs/boards-0101-g1-fix-f-build"][i])
 digest,f=["c00c318ec34c1810ab31be22783cee1d0f9895bb7a4bf96c271eade1cb452874  community-linux-amd64.tar.gz","4840d231e466251b32a3a8772bfa136dd43b3b2be73e91d08fafe6aa0b29f13b  community-web.tar.gz"][i].split()
 assert hashlib.sha256((p/f).read_bytes()).hexdigest()==digest
 fs={}
 with tarfile.open(p/f) as t:
  for entry in t:
   if entry.isdir():continue
   n=entry.name
   if Path(n).name.startswith('._'):
    assert t.extractfile(entry).read(4)==bytes.fromhex('00051607')
    continue
   assert entry.isfile() and n not in fs and n.startswith(('bin/','dist/')[i]) and '..' not in Path(n).parts
   content=t.extractfile(entry).read()
   assert (p/n).read_bytes()==content
   fs[n]=hashlib.sha256(content).hexdigest()
 if i:
  idx=(p/'dist/index.html').read_text()
  assert not re.search('localhost|127.0.0.1',idx)
  refs=re.findall('(?:href|src)="(/[^"]+)"',idx)
  assert len(refs)>=2 and all('dist'+x in fs for x in refs)
  print(refs)
 Path(k+'-files.json').write_text(json.dumps(dict(sorted(fs.items())),indent=2))
 print(k,len(fs),digest)
