"""Build immutable retired bars. The caller keeps raw responses for audit."""
import gzip
import json
import math
import sys
from collections import Counter
from pathlib import Path


def same_pool(a, b):
    return bool(a) and a == b and sorted(set(a)) == a


def check_factor(prev, now):
    if not prev or not now or min(*prev, *now) <= 0:
        return 'unknown'
    # Compare changes, not cumulative levels with different base dates.
    return 'match' if math.isclose(now[0]/prev[0], now[1]/prev[1], rel_tol=0.0002) else 'conflict'


def classify(row, ref):
    if len(row) != 11 or row[10] != '3' or row[9] not in ('0', '1'):
        return 'gap'
    if row[9] == '1' and ref == 'S':
        return 'conflict'
    try:
        o,h,l,c,prior,v,a = [float(k or 0) for k in row[2:9]]
        if not all(math.isfinite(x) for x in (o,h,l,c,prior,v,a)):
            return 'gap'
    except ValueError:
        return 'gap'
    if row[9] == '0':
        if ref == 'R' or v or a or c <= 0 or c != prior or (o,h,l) != (c,c,c):
            return 'conflict'
        return 'dual' if ref == 'S' else 'single'
    if not (0 < l <= min(o,c) <= max(o,c) <= h and v > 0 and v.is_integer() and a > 0):
        return 'gap'
    return 'trade'


def exception(row, stop, prior, nxt, old, new, cash):
    if stop != 'S' or not prior or row[9:] != ['0','3'] or float(row[8] or 0) != 0:
        return None
    close, volume = prior
    price = float(row[5])
    if not (price > 0 and nxt == price and all(float(x or 0)==price for x in row[2:7])):
        return None
    if close == price and volume > 0 and volume == float(row[7] or 0) and not cash:
        return 'repeat'
    if (cash > 0 and not float(row[7] or 0) and math.isclose(close-price,cash,abs_tol=1e-7)
            and check_factor(old,new)=='match'
            and all(math.isclose(a*close,b*price,rel_tol=.0002) for a,b in zip(old,new))):
        return 'cash'
    return None


def build(root):
    lines=(root/'old').read_text().splitlines()
    assert lines[4]=='t' and same_pool(lines[3].split(','), sorted(set(lines[3].split(','))))
    with (root/'ref').open() as f:
        dates=next(f).strip().split(',')
        refs={}
        for line in f:
            kind,d,values=json.loads(line)
            refs[kind,d]=dict(values)
    assert len(set(dates))==len(dates) and dates==sorted(dates)
    # Latest primary revisions (including withdrawals) win over archived observations.
    for line in (root/'extra').read_text().splitlines():
        kind,d,values=json.loads(line)
        refs[kind,d]=dict(values)
    path=root/'dividends.json'
    cash={(e['code'],e['dividOperateDate']):float(e['dividCashPsBeforeTax'])
          for e in (json.loads(path.read_text()) if path.exists() else [])
          if float(e['dividStocksPs'])==0 and float(e['dividReserveToStockPs'] or 0)==0 and not e['dividStockMarketDate']}
    counts=Counter()
    summaries={}
    bars={}
    for symbol,ipo,last in json.loads(lines[5]):
        if not '2020-01-01'<=last<='2025-12-31':
            continue
        code=symbol[3:]
        with gzip.open(root/'evidence'/(symbol+'.gz')) as f:
            src,first,end,raw,events=json.load(f)
        assert (src,first,end)==(symbol,ipo,last)
        byday={r[0]:r for r in raw}
        assert len(byday)==len(raw) and all(r[1]==symbol for r in raw)
        adj={r[1]:float(r[3]) for r in events if r[0]==symbol}
        days=sorted(adj)
        i=0
        base=prev=previous_close=None
        summary=Counter()
        assert code not in summaries
        book={}
        for index,d in enumerate(dates):
            if not max(ipo,'2019-10-09')<=d<last:
                continue
            while i<len(days) and days[i]<=d:
                base=adj[days[i]]
                i+=1
            ref=refs.get(('adj_factor',d.replace('-','')),{}).get(code)
            pair=(base,ref) if base and ref else None
            label=check_factor(prev,pair)
            summary['factor_'+label]+=1
            if pair and prev and pair!=prev:
                summary['change_'+label]+=1
            old,prev=prev,pair
            row=byday.get(d)
            if not row:
                summary['gap']+=1
                previous_close=None
                continue
            status=classify(row,refs.get(('suspend_d',d.replace('-','')),{}).get(code))
            if status in ('dual','single') and previous_close is not None and previous_close!=float(row[5]):
                status='conflict'
            if status=='conflict' and 0<index<len(dates)-1:
                last_bar=book.get(dates[index-1])
                nxt=byday.get(dates[index+1])
                if last_bar and nxt:
                    reason=exception(row,refs.get(('suspend_d',d.replace('-','')),{}).get(code),
                                     (last_bar['Close'],last_bar['Volume']),float(nxt[6] or 0),
                                     old,pair,cash.get((symbol,d),0))
                    if reason:
                        row=row.copy()
                        row[7]='0'
                        status='dual'
                        summary[reason]+=1
            summary[status]+=1
            previous_close=None
            if status in ('gap','conflict'):
                continue
            previous_close=float(row[5])
            book[d]=dict(zip(('Open','High','Low','Close','Volume','Amount','Status'), [float(k) for k in row[2:6]]+[int(row[7] or 0),float(row[8] or 0),status]))
        summaries[code]=summary
        bars[code]=dict(First=ipo, Last=last, Bars=book)
        counts.update(summary)
    assert len(bars)==206
    (root/'audit.json').write_text(json.dumps(summaries,sort_keys=True))
    encoded=json.dumps(bars,sort_keys=True,allow_nan=False,separators=(',',':')).encode()
    (root/'retired.gz').write_bytes(gzip.compress(encoded,mtime=0))
    print(counts, 'complete', sum(not (x['gap']+x['conflict']) for x in summaries.values()))


if __name__=='__main__':
    build(Path(sys.argv[1]))
