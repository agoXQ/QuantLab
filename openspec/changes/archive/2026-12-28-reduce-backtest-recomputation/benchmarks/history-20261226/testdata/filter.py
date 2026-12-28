import hashlib,json
from pathlib import Path
exc={r[0] for r in json.loads(Path("supplement/anchors.json").read_text())["differences"]}
assert len(exc)==19
tickers=sorted(set(Path("supplement/dual-complete").read_text().splitlines())-exc)
assert len(tickers)==5166
Path('universe').write_text(''.join(x+'\n' for x in tickers))
valid=set(tickers)
stats=dict(stock_count=len(tickers), source_rows=0, ordinary_rows=0, halt_rows=0, missing=0, sessions=1212)
for n in ["quotes.tsv","supplement/dual-quotes.tsv"]:
    with open(n) as q:
        for line in q:
            c,d,l=line.split('\t',2)
            if d<'2020-10-09' or c not in valid:continue
            stats['source_rows']+=1
            if d>='2021-01-01':stats['ordinary_rows']+=1
            if n!='quotes.tsv':stats['halt_rows']+=1
stats['price_stream_sha256_5185_superset']=Path('sql.sha').read_text().split()[0]
stats['pool_digest']=hashlib.sha256(Path('universe').read_bytes()).hexdigest()
stats['halt_price_continuity_exclusions']=len(exc)
Path('universe.json').write_text(json.dumps(stats,sort_keys=True,indent=2)+'\n')
print(stats)
