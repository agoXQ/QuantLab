"""Rebuild the expected sparse batch sizes from the authorized input, before measuring any service."""
from pathlib import Path
import hashlib,json,datetime,os,collections
x=Path(os.environ['X'])/'input'
pool=(x/'universe').read_text().splitlines()
assert sorted(set(pool))==pool and len(pool)==5166
def digest(codes):
    h=hashlib.sha256()
    for c in codes:
        b=c.encode()
        h.update(len(b).to_bytes(8,'big'))
        h.update(b)
    return h.hexdigest()
days=[s.split()[0] for s in (x/'days.tsv').read_text().splitlines() if s.endswith('t') and s>='2021-01-01']
assert len(days)==1212
calendar={d:i//60 for i,d in enumerate(days)}
windows=max(calendar.values())+1
start='2020-10-09'
end='2025-12-31'
span=(datetime.date.fromisoformat(end)-datetime.date.fromisoformat(start)).days+1
size=min(128,262144//span,(32<<20)//192//span)
idx={c:i for i,c in enumerate(pool)}
seen=set()
ordinary=0
c=collections.Counter()
for p in (x/'quotes.tsv', x/'supplement/dual-quotes.tsv'):
    for row in p.open():
        code,date,_=row.split('\t',2)
        if code not in idx or date<start:continue
        c[code]+=1
        if date>=days[0]:
            ordinary+=1
            seen.add((calendar[date],idx[code]//128))
assert ordinary==5664134 and sum(c.values())==5886929
daily=dict(rows=ordinary,windows=windows,empty_queries=windows*((len(pool)+127)//128)-len(seen))
batches=[]
for i in range(0,len(pool),size):
    codes=pool[i:i+size]
    batches.append([i,i+len(codes),digest(codes),sum(c[k] for k in codes)])
source=dict(requested=digest(pool),ordered=digest(sorted(pool)),start=start,end=end,mode='strict',version='tdx-none-64e4a632',batches=batches)
print(daily,'batch size',size,'batch count',len(batches))
Path('partitions.json').write_text(json.dumps(dict(daily=daily,pool=source),indent=2)+'\n')
