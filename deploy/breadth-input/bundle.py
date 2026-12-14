"""Offline SQL stream for the reviewed 2026-12-11 history only."""
from pathlib import Path
import sys, hashlib
if not __debug__:
    raise SystemExit("verification requires assertions")
here=Path(__file__).resolve().parent
root=Path(sys.argv[1])
manifest=(here/'inputs.sha256').read_bytes()
digest=hashlib.sha256(manifest).hexdigest()
if digest != "ef275f3ee4fb38c195a950115af0c6dd808221284141c4d093668babe9cc64d9":
    raise SystemExit("wrong manifest")
files={}
for line in manifest.decode().splitlines():
    sha,name=line.split('  ',1)
    p=root/name
    if p.is_symlink() or hashlib.sha256(p.read_bytes()).hexdigest()!=sha:
        raise SystemExit("unverified input "+name)
    files[name]=sha
if {str(p.relative_to(root)) for p in root.glob("raw/*.json")} != {n for n in files if n.startswith("raw/")}:
    raise SystemExit("unexpected input")
print("\\set digest "+digest)
print((here/'bootstrap.sql').read_text())
import csv, json
from collections import defaultdict
out=root
def data(key):
    page=json.loads((out/"raw"/(key+".json")).read_bytes())
    assert not page["has_more"] and page["count"] == len(page["items"])
    return page["items"]

def read(api, day):
    rows=data(api+"_"+day)
    assert rows and all(r[1]==day for r in rows)
    assert len(rows)==len({r[0] for r in rows}) < 6000
    return {r[0]:r[2:] for r in rows}

cal=dict(data("cal"))
days=sorted((t for t,x in cal.items() if str(x)=="1" and t<="20261211"), reverse=True)
assert (days[0],days[59],days[397])==("20261211","20260911","20250424")
master=defaultdict(list)
for status in "LDP":
    for r in data("stock_"+status):
        assert r[3]==status
        master[r[0]].append(r)
halt=defaultdict(dict)
for path in sorted((out/"raw").glob("halt_*.json")):
    for code,day,kind,timing in data(path.stem):
        assert day[:6]==path.stem[-6:] and day in days and kind in ("R","S")
        halt[day].setdefault(code,[]).append((kind,timing))

writer=csv.writer(sys.stdout,lineterminator='\n',quoting=csv.QUOTE_ALL)
def cp(tbl,rows):
    print('copy '+tbl+' from stdin csv;')
    writer.writerows(rows);print('\\.')
def revision(k,t,rows):
    fp=hashlib.sha256(json.dumps(rows,sort_keys=True).encode()).hexdigest()
    print(f"insert into daily_revision(source,dataset,trade_date,field_version,visible_at,row_count,fingerprint) values('daoshare','{k}','{t}',1,transaction_timestamp(),{len(rows)},'{fp}');")
    print('truncate tmp;')
    cp('tmp',((i,c,json.dumps(r,ensure_ascii=False)) for i,(c,r) in enumerate(rows,1)))
    print("insert into daily_revision_row select currval(pg_get_serial_sequence('breadth_input.daily_revision','id')),i,c,p from tmp;")
src='daoshare'
def initial():
    cp('session',((src,t,x) for t,x in cal.items() if t <= '20261211'))
    revision('stock_basic','20261214',[(r[0],dict(list_date=r[4],list_status=r[3],delist_date=r[5],name=r[1])) for v in master.values() for r in v])
    cp('evidence',((r['day'],r['code'],r['source_ref']) for r in csv.DictReader((out/'proofs.csv').open())))
    weights=defaultdict(list)
    for path in sorted((out/'raw').glob('pool_*.json')):
        for p,c,t,v in data(path.stem):
            assert t.startswith(path.stem[-6:]) and p==path.stem.split('_')[1] and v>0
            weights[t].append((p,dict(con_code=c,weight=v)))
    for t,v in weights.items():
        assert len(v)==1800 and len(set((c,r['con_code']) for c,r in v))==1800
        revision('index_weight',t,v)
    cp('daily_price(source,dataset,trade_date,ts_code,close)',((src,'index_daily',t,c,v) for p in sorted((out/'raw').glob('index_*.json')) for c,t,v in data(p.stem) if t in days[:60]))
    cp('batch(source,dataset,trade_date,status,row_count)',((src,'index_daily',t,'complete',4) for t in days[:60]))
def sectors():
    for t in days[:60]:
        if not (out/"raw"/("members_"+t+"_0.json")).exists():continue
        ind={r[0] for r in data('sector_'+t) if r[1]==t and r[3]=='行业板块'}
        members=[r for path in (out/'raw').glob('members_'+t+'_*.json') for r in data(path.stem) if r[0] in ind]
        assert len(ind)>0 and {r[0] for r in members}==ind and all(r[1]==t for r in members)
        cp('sector_daily(source,trade_date,ts_code,category)',((src,t,c,'行业板块') for c in sorted(ind)))
        cp('sector_member',((src,t,c,m,name or '') for c,date,m,name in members))
        cp('batch(source,dataset,trade_date,status,row_count)',[(src,'dc_member',t,'complete',len(members))])
def history():
    for t in days[:398]:
        m,q,f=map(lambda a:read(a,t),['bak_basic','daily','adj_factor'])
        assert (out/'raw'/('halt_'+t[:6]+'.json')).exists() and len(m)>5000 and len(q)>5000 and len(f)>5000
        cp('daily_price(source,dataset,trade_date,ts_code,close)',((src,'daily',t,c,v[0]) for c,v in q.items()))
        revision('adj_factor',t,[(c,dict(adj_factor=v[0])) for c,v in f.items()])
        events=[(src,t,c,k,v or '') for c,ls in halt[t].items() for k,v in ls]
        cp('stock_suspension',events)
        cp('batch(source,dataset,trade_date,status,row_count)',[(src,'daily',t,'complete',len(q)),(src,'suspend_d',t,'complete',len(events))])
   
   
initial()
with (out/'changes.csv').open() as records:
    reader=csv.reader(records)
    next(reader)
    cp("corrections",reader)
cp("roster",((t,(out/'raw'/('bak_basic_'+t+'.json')).read_text()) for t in days[:398]))
history()
sectors()
print((here/'guard.sql').read_text())
print((here/'finish.sql').read_text())
