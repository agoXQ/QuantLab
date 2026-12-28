"""Coarse interval deltas for the quotes DB. The sampler started after pair 1 began."""
from pathlib import Path
import datetime as dt
import json
data=[tuple(map(int,x.split('|'))) for x in open('io.tsv')]
result=[]
for i in range(2,6):
    for version in ('base','cand'):
        name=f'{version}{i:02d}'
        rows=Path(name+'.log').read_text().splitlines()
        def at(r):
            return int(dt.datetime.fromisoformat(r.split()[1].replace('Z','+00:00')).timestamp())
        first,last=at(rows[0]),at(rows[-1])
        a=next(x for x in data if x[0]>=first)
        z=next(x for x in data if x[0]>=last)
        result.append(dict(name=name,from_lag_s=a[0]-first,to_lag_s=z[0]-last,temp_files=z[1]-a[1],temp_mib=(z[2]-a[2])/2**20))
print(json.dumps(result,indent=2))
