"""Rebuild the pinned raw-price supplement from immutable local exports."""
import csv
import gzip
import hashlib
import json
import sys
from collections import Counter
from pathlib import Path
from retired import classify as legacy_classify


def classify(row, ref):
    if len(row)!=11 or not all(row[2:7]):
        return 'gap'
    if not all(row[7:9]) and not (ref=='S' and row[9]=='0' and row[7:9]==['','']):
        return 'gap'
    return legacy_classify(row, ref)


def anchored(row, ref, prior, nxt):
    result = classify(row, ref)
    if result not in ('gap','conflict') or not prior or row[9:]!=['0','3']:
        return result
    # Never infer a halt from a flat price. Require explicit no-trade status.
    close,volume=prior
    if close>0 and all(float(x or 0)==close for x in row[2:7]):
        if ref is None and row[7:9]==['','']:
            return 'single'
        if (ref=='S' and nxt==close and volume>0 and row[7] and row[8]
                and float(row[7])==volume and float(row[8])==0):
            return 'dual'
    return result


def build(root):
    prior = (root/'prior.gz').read_bytes()
    assert hashlib.sha256(prior).hexdigest() == '8c077ac9c853efe5be9fd4760799204cc2750837501b9aa212471d404cd1158b'
    book = json.loads(gzip.decompress(prior))
    with (root/'ref').open() as src:
        days = set(next(src).strip().split(','))
        members = {c: (a, b or '') for c,a,b in json.loads(next(src))}
        stops = {}
        for line in [*src, *(root/'extra').read_text().splitlines()]:
            kind, d, rows = json.loads(line)
            assert kind == 'suspend_d'
            stops[d] = dict(rows)
    sorted_days=dict(zip(sorted(days),sorted(days)[1:]))
    bj = {}
    for line in (root/'bj').read_text().splitlines():
        source, dataset, code, listed, state = line.split('|')
        if state == 'L':
            assert (source,dataset)==('daoshare','stock_basic') and code.endswith('.BJ')
            assert code[:6] not in bj and listed
            bj[code[:6]] = listed
    anchors={}
    for line in (root/'anchors').read_text().splitlines():
        code,prev,price,vol,nxt=line.split('|')
        anchors.setdefault(code,[]).append((prev,nxt,(float(price),int(vol))))
    counts = Counter()
    summary = []
    for line in (root/'gaps').read_text().splitlines():
        c, market, ipo, end, _, _, raw = line.split('|')
        assert c not in book
        bars, rows = {}, {}
        if market == 'BSE':
            first,last = bj[c],''
        else:
            symbol = ('sh.' if c.startswith('6') else 'sz.')+c
            first,last = members[symbol]
            with gzip.open(root/'evidence'/(symbol+'.gz')) as f:
                src, lo, hi, data, info = json.load(f)
            assert src == symbol and all(r[1]==src and lo<=r[0]<=hi for r in data)
            rows = {r[0]:r for r in data}
            assert len(rows)==len(data)
            if not info or tuple(info[0][2:4])!=(first,last) or info[0][0]!=src:
                rows = {}
        detail = Counter()
        tokens=raw.split(',')
        for token in tokens:
            d = token[:4]+'-'+token[4:6]+'-'+token[6:8]
            assert d in days and token[8:]=='b'
            if d<first or (last and d>=last):
                detail['outside']+=1
                continue
            r = rows.get(d)
            prior=next((v for lo,hi,v in anchors.get(c,[]) if lo<d<hi),None) if r else None
            following=rows.get(sorted_days.get(d))
            nxt=float(following[6]) if following and following[6] else None
            status = anchored(r,stops.get(token[:8],{}).get(c),prior,nxt) if r else 'gap'
            detail[status]+=1
            if status in ('dual','single','trade'):
                bars[d]=dict(Open=float(r[2]),High=float(r[3]),Low=float(r[4]),
                             Close=float(r[5]),Volume=int(float(r[7])) if status=='trade' else 0,Amount=float(r[8] or 0),Status=status)
        counts.update(detail)
        book[c]=dict(First=first,Last=last,Bars=bars)
        summary.append([c,market or symbol[:2],first,last,*[detail[k] for k in
                        ('outside','dual','single','trade','conflict','gap')]])
    assert len(summary)==1401 and len(book)==1607
    with (root/'audit.csv').open('w',encoding='utf-8-sig',newline='') as out:
        writer=csv.writer(out)
        writer.writerow(['证券','市场','上市','退市','区间外','双源停牌','单源停牌','成交','冲突','待核实'])
        writer.writerows(summary)
    blob=gzip.compress(json.dumps(book,sort_keys=True,separators=(',',':'),allow_nan=False).encode(),mtime=0)
    (root/'retired.gz').write_bytes(blob)
    print(counts,hashlib.sha256(blob).hexdigest())


if __name__=='__main__':
    build(Path(sys.argv[1]))
