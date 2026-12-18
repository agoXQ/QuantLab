"""Frozen 2025-12-31 full suspension from DaoShare. Never a fill."""
import hashlib, gzip, json, sys
from pathlib import Path

def build(root):
    data=(root/'prior.gz').read_bytes()
    assert hashlib.sha256(data).hexdigest()=='7f6956ace1d3f00ca55d60e107070a8f81ee67a6f0093c57a761a1be544557ae'
    b=json.loads(gzip.decompress(data))
    m=b['920641']
    assert m['First']<='2025-12-30' and not m['Last'] and not m['Bars']
    # 12/30 close 18.34. 12/31 full S, factors 1.0944 on both dates,
    # 12/31 upper/lower prices 23.84 / 12.84. Rechecked before release.
    m['Bars']['2025-12-31']=dict(Open=18.34,High=18.34,Low=18.34,Close=18.34,
                                    Status='single',Volume=0,Amount=0)
    out=gzip.compress(json.dumps(b,sort_keys=True,separators=(',',':')).encode(),mtime=0)
    (root/'retired.gz').write_bytes(out)
    print(hashlib.sha256(out).hexdigest())
if __name__=='__main__':
    build(Path(sys.argv[1]))
