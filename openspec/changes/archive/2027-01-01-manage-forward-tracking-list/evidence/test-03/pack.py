"""Build a deterministic archive from the isolated, verified outputs only."""
import gzip
import hashlib
import io
import os
from pathlib import Path
import sys
import tarfile

evidence = Path(__file__).resolve().parent
root = Path.cwd()
kind = sys.argv[1]
assert kind in ('b','f') and root.name == kind + '-build'
if kind == 'b':
    files = {n:root.parent/n for n in ('gateway','backtest')}
    sql = '0009_forward_tracking.sql'
    files[sql] = root/'app/backtest/migrations'/sql
    records = (evidence/'v9-build-go.log').read_text() + (evidence/'locks.log').read_text()
    expected = {line.split()[1].split('/')[-1]:line.split()[0] for line in records.splitlines()
                if len(line.split())==2 and len(line.split()[0])==64}
    expected = {name:expected[name] for name in files}
else:
    expected = {line[66:]:line[:64] for line in (evidence/'dist.sha256').read_text().splitlines()}
    files = {str(p.relative_to(root)):p for p in (root/'dist').rglob('*') if p.is_file()}
    assert 'dist/index.html' in files and files.keys()==expected.keys()

def sha(data):
    return hashlib.sha256(data).hexdigest()

os.umask(0o077)
out = root/'tracking.tar.gz'
with out.open('xb') as dest, gzip.GzipFile(filename='',fileobj=dest,mode='wb',mtime=0) as compressed:
    with tarfile.open(fileobj=compressed,mode='w',format=tarfile.PAX_FORMAT) as tar:
        for name,path in sorted(files.items()):
            assert path.is_file() and path.resolve()==path and '..' not in Path(name).parts
            data = path.read_bytes()
            assert sha(data)==expected[name]
            member = tarfile.TarInfo(name)
            member.size = len(data)
            member.mode = 0o755 if name in ('gateway','backtest') else 0o644
            tar.addfile(member,io.BytesIO(data))
with tarfile.open(out,'r:gz') as tar:
    assert sorted(tar.getnames())==sorted(files)
    for member in tar:
        assert member.isfile() and sha(tar.extractfile(member).read())==expected[member.name]
info = out.stat()
print(out, 'device', info.st_dev, 'inode', info.st_ino, 'mode', oct(info.st_mode & 0o777), 'bytes', info.st_size, 'members', len(files))
print(sha(out.read_bytes()), out.name)
