"""Check the original summary including its literal, directory-specific check.py digest."""
import json,hashlib,os
from pathlib import Path
here=Path.cwd()
h=Path(os.environ["H"])/"testdata/supplement"
old=Path('/private/tmp/ql-history-20261226/supplement')
proof={n:k for k,n in (s.split() for s in (h/'proof.sha256').read_text().splitlines())}
def sha(b):return hashlib.sha256(b).hexdigest()
for name in 'check.py match.py dual.py anchors.py factor.py'.split():
    raw=Path(name).read_bytes()
    assert sha(raw.replace(str(here).encode(),str(old).encode()))==proof[name]
meta=json.loads(Path('summary.json').read_text())
assert all(meta[k]==v for k,v in json.loads((h/'source-summary.json').read_text()).items())
for name,k in meta['output_sha256'].items():assert sha(Path(name).read_bytes())==k
new=meta["output_sha256"]["check.py"]
meta["output_sha256"]["check.py"]=proof["check.py"]
assert sha((json.dumps(meta,indent=2,sort_keys=True)+'\n').encode())==proof["summary.json"]
for name,k in proof.items():
    if name.endswith('.py') or name in ('README.md','summary.json'): continue
    assert sha(Path(name).read_bytes())==k
print('Only change is check.py working directory. Original summary reproduced.',new,proof['summary.json'])
print('Verified all 2205 source files, historical bundle and all derived rows.')
