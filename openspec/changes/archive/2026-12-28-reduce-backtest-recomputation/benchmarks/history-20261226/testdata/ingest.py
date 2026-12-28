from pathlib import Path
from zipfile import ZipFile
import sys,hashlib,datetime,re,json
path=Path(sys.argv[1])
def sha(p):
    h=hashlib.sha256()
    with open(p,'rb') as f:
        for block in iter(lambda:f.read(1<<20), b''): h.update(block)
    return h.hexdigest()
archive=sha(path)
assert archive=='64e4a6324fc8d5a860588326b769d8f2d6d1635ac0ef25cc2125e6fe38740e4b'
first,after='2020-01-01','2025-12-31'
bars=0
members={}
calendar=set()
with ZipFile(path) as z, open("quotes.tsv","wb") as data,open("stocks.tsv","w") as stocks:
    names=sorted((m[2],m[1],f) for f in z.namelist() if (m:=re.fullmatch(r'export/(BJ|SH|SZ)#([0-9]{6})\.txt',f)))
    assert len(names)==5527
    for code,market,name in names:
        lines=z.read(name).splitlines()
        assert '不复权' in lines[0].decode('gb18030')
        rows=[]
        for line in lines[2:]:
            if line.startswith(b'#') or not line.strip():continue
            ds,values=line.split(b'\t',1)
            ds=ds.decode('ascii')
            day=ds[6:]+'-'+ds[3:5]+'-'+ds[:2]
            assert len(day)==10 and values.count(b'\t')==5
            if first<=day<=after:
                assert not rows or rows[-1][0]<day
                rows.append((day,values))
        if not rows or rows[-1][0]<'2021-01-01':continue
        assert code not in members
        members[code]=[day for day,_ in rows]
        calendar.update(members[code])
        bars+=len(rows)
        exchange={'SH':'SSE','SZ':'SZSE','BJ':'BSE'}[market]
        stocks.write(code+'\t'+exchange+'\t'+rows[0][0]+'\n')
        prefix=code.encode()+b'\t'
        data.writelines(prefix+day.encode()+b'\t'+v+b'\n' for day,v in rows)
assert len(members)==5453 and len(calendar)==1455
with open('days.tsv','w') as f:
    d=datetime.date.fromisoformat(first)
    while str(d)<=after:
        f.write(str(d)+'\t'+('t' if str(d) in calendar else 'f')+'\n')
        d+=datetime.timedelta(days=1)
prior=sorted(day for day in calendar if day<'2021-01-01')[-60]
missing={}
with open('gaps.tsv','w') as f:
    for code,days in members.items():
        gaps=sorted({a for a in calendar if a>=max(days[0],prior)}-set(days))
        for gap in gaps:f.write(code+'\t'+gap+'\n')
        if gaps: missing[code]=len(gaps)
Path('codes').write_text('\n'.join(members)+'\n')
Path('complete').write_text(''.join(c+'\n' for c in members if c not in missing))
meta=dict(source='TDX unadjusted stock daily export',archive=archive,files=len(names),stocks=len(members),warmup=prior,days=len(calendar),sessions=sum(d>='2021-01-01' for d in calendar),rows=bars,active_rows=sum(d>='2021-01-01' for days in members.values() for d in days),gaps=sum(missing.values()),gapped=len(missing),hashes={s:sha(s) for s in ('days.tsv','stocks.tsv','quotes.tsv','codes','complete','gaps.tsv')})
Path('input.json').write_text(json.dumps(meta,sort_keys=True,indent=2)+'\n')
print(meta)
