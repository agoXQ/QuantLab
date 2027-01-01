"""Append-only BaoStock observations. Existing production replay inputs are read-only."""
import argparse
import datetime as dt
import hashlib
import json
import os
import re
import shutil
import signal
import socket
import time
from collections import Counter, defaultdict
from decimal import Decimal as D, InvalidOperation

import psycopg
from psycopg.types.json import Jsonb

SCHEMA = 'bao_history_v1'
INDEX = ('sh.000300','sh.000905','sh.000852','sh.000001','sz.399001','sz.399006')
DDL = """
CREATE SCHEMA bao_history_v1;
CREATE TABLE bao_history_v1.observation(
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 symbol text NOT NULL, trade_date date NOT NULL,
 is_index boolean NOT NULL, gap boolean NOT NULL, verdict text NOT NULL,
 trading boolean, is_st boolean, bar jsonb, evidence jsonb NOT NULL,
 digest text NOT NULL, collected_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX observation_by_key ON bao_history_v1.observation(symbol,trade_date,id DESC);
CREATE VIEW bao_history_v1.latest AS
 SELECT DISTINCT ON(symbol,trade_date) * FROM bao_history_v1.observation
 ORDER BY symbol,trade_date,id DESC;
CREATE VIEW bao_history_v1.gap_evidence AS
 SELECT * FROM bao_history_v1.latest WHERE gap AND NOT is_index;
CREATE VIEW bao_history_v1.index_history AS
 SELECT * FROM bao_history_v1.latest WHERE is_index;
CREATE VIEW bao_history_v1.daily_status AS
 SELECT symbol,trade_date,trading,is_st,verdict,collected_at,id FROM bao_history_v1.latest
 WHERE NOT is_index;
-- Only positively corroborated observations. A halted valuation is not executable.
CREATE VIEW bao_history_v1.verified_supplement AS
 SELECT id,symbol,trade_date,verdict,trading,is_st,
    (bar->>0)::numeric AS open_price,(bar->>1)::numeric AS high_price,
    (bar->>2)::numeric AS low_price,(bar->>3)::numeric AS close_price,
    (bar->>4)::numeric AS volume,(bar->>5)::numeric AS amount,
    collected_at,evidence
 FROM bao_history_v1.latest WHERE (gap AND verdict IN ('HALT_MATCH','GAP_MATCH'))
    OR (is_index AND verdict='INDEX_MATCH');
"""

def parse(row, symbol):
    index = symbol in INDEX
    if len(row) != (8 if index else 10) or row[1] != symbol:
        raise ValueError('unexpected code or columns')
    date = dt.date.fromisoformat(row[0])
    if not index and any(x not in ('0','1') for x in row[-2:]):
        raise ValueError('invalid status')
    trading,st = (None,None) if index else (row[8]=='1',row[9]=='1')
    try:
        o,h,l,c,v,a = [D(x) if x != '' else None for x in row[2:8]]
        if not all(x is not None and x.is_finite() and 0<x<D('1e10') for x in (o,h,l,c)):
            raise ValueError('invalid price')
        if not (l<=min(o,c)<=max(o,c)<=h):
            raise ValueError('invalid range')
        if trading is False:
            if l!=h or v not in (None,0) or a not in (None,0):
                raise ValueError('inconsistent halt')
        elif (v is None or a is None or not v.is_finite() or not a.is_finite()
              or v<=0 or v!=v.to_integral_value() or a<=0):
            raise ValueError('invalid turnover')
    except InvalidOperation as exc:
        raise ValueError('invalid number') from exc
    return date,(o,h,l,c,v,a,trading,st)


def check(b,local,ref,previous):
    if 'ambiguous' in ref:
        return 'CONFLICT'
    if b[6] is None:
        quotes=[ref[k] for k in ('index_daily','index_daily_major') if k in ref]
        for quote in quotes:
            if quote.get('close') is None:
                return 'CONFLICT'
            for i,k in enumerate(('open','high','low','close')):
                if k in quote and abs(D(str(quote[k]))-b[i])>D('0.0005'):
                    return 'CONFLICT'
        return 'INDEX_MATCH' if quotes else 'INDEX_OBSERVED'
    if local is not None:
        if (tuple(local[:4])!=b[:4] or (local[4] or 0)!=(b[4] or 0)
                or abs((local[5] or 0)-(b[5] or 0))>1):
            return 'CONFLICT'
    if 'stock_st' in ref and not b[7]:
        return 'CONFLICT'
    evt=ref.get('suspend_d',{})
    full=evt.get('suspend_type')=='S' and not evt.get('suspend_timing')
    if not b[6]:
        if 'daily' in ref or (evt and not full) or (previous is not None and previous!=b[3]):
            return 'CONFLICT'
        return 'HALT_MATCH' if full and previous is not None else 'HALT_OBSERVED'
    if full:
        return 'CONFLICT'
    if evt.get('suspend_timing'):
        return 'INTRADAY_EVENT'
    if local is None and 'daily' in ref:
        raw=ref['daily']
        for i,k in enumerate(('open','high','low','close','vol','amount')):
            if raw.get(k) is None:
                return 'GAP_OBSERVED'
            value=D(str(raw[k]))*(100 if i==4 else 1000 if i==5 else 1)
            if abs(value-b[i])>(1 if i==5 else 0):
                return 'CONFLICT'
        return 'GAP_MATCH'
    return 'MATCH' if local is not None else 'GAP_OBSERVED'


def classify(b,local,ref,previous):
    if b is None:
        return 'MISSING' if local is None else 'SOURCE_MISSING'
    return check(b,local,ref,previous)


def gap_reason(verdict, ref):
    """Explain an absent bar without promoting a single-source observation."""
    event = ref.get('suspend_d', {})
    if 'ambiguous' in ref:
        return 'CONFLICT'
    if event.get('suspend_timing'):
        return 'INTRADAY'
    if verdict == 'CONFLICT':
        return verdict
    if event.get('suspend_type') == 'S':
        return 'VERIFIED_HALT' if verdict == 'HALT_MATCH' else 'HALT_UNCONFIRMED'
    if verdict == 'HALT_OBSERVED':
        return 'HALT_UNCONFIRMED'
    return 'NO_OBSERVATION' if verdict == 'MISSING' else verdict


def fetch(bs,symbol,start,end):
    fields='date,code,open,high,low,close,volume,amount'
    if symbol not in INDEX:
        fields+=',tradestatus,isST'
    result=bs.query_history_k_data_plus(symbol,fields,start_date=str(start),
                                        end_date=str(end),frequency='d',adjustflag='3')
    if result is None or result.error_code!='0' or result.fields!=fields.split(','):
        raise RuntimeError('BaoStock request rejected')
    bars={}
    while result.next():
        day,bar=parse(result.get_row_data(),symbol)
        if day in bars or not start<=day<=end:
            raise ValueError('duplicate or out-of-range observation')
        bars[day]=bar
    if result.error_code!='0' or not bars:
        raise RuntimeError('empty or interrupted response')
    return bars

def listing_dates(bs):
    rs=bs.query_stock_basic()
    if not rs or rs.error_code!='0' or rs.fields[:5]!=['code','code_name','ipoDate','outDate','type']:
        raise RuntimeError('invalid listing metadata')
    result={}
    while rs.next():
        row=rs.get_row_data()
        if row[4]!='1' or not row[2] or not row[0].startswith(('sh.','sz.')):
            continue
        if row[0] in result:
            raise ValueError('duplicate security')
        result[row[0]]=(dt.date.fromisoformat(row[2]),dt.date.fromisoformat(row[3]) if row[3] else None)
    if not result or rs.error_code!='0':
        raise RuntimeError('incomplete listings')
    return result


def plan(db,start,end,scope,listings,stats):
    days=[r[0] for r in db.execute("""SELECT trade_date FROM public.trading_calendar
        WHERE is_open AND trade_date BETWEEN %s AND %s ORDER BY trade_date""",(start,end))]
    if not days:
        raise ValueError('no sessions')
    if scope=='index':
        return {s:days for s in INDEX}
    pool={}
    # Only check listing-window dates. An absent bar alone does not establish a halt.
    for code,exchange,first,last in db.execute("""SELECT stock_code,exchange,listing_date,delisting_date
            FROM public.security WHERE asset_type='STOCK' AND status='LISTED'
            AND exchange IN ('SSE','SZSE') ORDER BY stock_code"""):
        if not re.fullmatch('[0-9]{6}',code):
            raise ValueError('invalid symbol')
        sym=('sh.' if exchange=='SSE' else 'sz.')+code
        if sym not in listings:
            stats['unknown_listing']+=1
            continue
        ipo,out=listings[sym]
        if (first and first!=ipo) or (last and last!=out):
            stats['listing_conflict']+=1
            continue
        first,last=ipo,out
        valid=[d for d in days if first<=d and (last is None or d<last)]
        if not valid:
            continue
        symbol=('sh.' if exchange=='SSE' else 'sz.')+code
        if symbol in INDEX:
            raise ValueError('index collision')
        pool[symbol]=valid
    if scope=='stocks':
        return pool
    # Group comparison excludes rows on closed days or outside listing bounds.
    counts=dict(db.execute("""SELECT b.stock_code,array_agg(b.trade_date)
        FROM public.market_bar b JOIN public.trading_calendar d USING(trade_date)
        JOIN public.security s USING(stock_code)
        WHERE b.period='day' AND d.is_open AND b.trade_date BETWEEN %s AND %s
        AND (s.listing_date is null or b.trade_date>=s.listing_date) AND (s.delisting_date IS NULL OR b.trade_date<s.delisting_date)
        GROUP BY b.stock_code""",(start,end)))
    return {s:v for s,v in pool.items() if set(v).difference(counts.get(s[3:],()))}


def revisions(db,start,end,index):
    names=['index_daily','index_daily_major'] if index else ['suspend_d','stock_st','daily']
    return db.execute("""SELECT DISTINCT ON(dataset,trade_date) dataset,trade_date,id,
          withdrawn OR coalesce(to_jsonb(r)->>'revision_scope','full')!='full'
          FROM market_ingest.daily_revision r
          WHERE source='daoshare' AND dataset=ANY(%s) AND trade_date BETWEEN %s AND %s
          AND visible_at<=now() ORDER BY dataset,trade_date,visible_at DESC,id DESC""",
          (names,start,end)).fetchall()


def references(db,symbol,versions,gaps):
    ids={i:(k,d) for k,d,i,wd in versions if not wd and (k!='daily' or d in gaps)}
    refs=defaultdict(dict)
    if ids:
        obj=symbol[3:]+'.'+symbol[:2].upper()
        for i,p in db.execute("""SELECT revision_id,payload FROM market_ingest.daily_revision_row
               WHERE object_code=%s AND revision_id=ANY(%s::bigint[])""",(obj,list(ids))):
            k,d=ids[i]
            if (k in refs[d] or p.get('ts_code')!=obj or p.get('trade_date')!=d.strftime('%Y%m%d')):
                refs[d]['ambiguous']=True
            refs[d][k]=p
            refs[d].setdefault('revision_ids',{})[k]=i
    return refs


def reconcile(db,symbol,days,bars,versions,write,listing=None,details=None):
    index=symbol in INDEX
    if not bars or set(bars).difference(days):
        raise ValueError('unmapped source dates')
    with db.transaction():
        db.execute('SET TRANSACTION ISOLATION LEVEL REPEATABLE READ')
        local={}
        previous=None
        if not index:
            for row in db.execute("""SELECT trade_date,open_price,high_price,low_price,
                       close_price,volume,amount,data_version FROM public.market_bar
                       WHERE stock_code=%s AND period='day' AND trade_date BETWEEN %s AND %s""",
                       (symbol[3:],days[0],days[-1])):
                if row[0] in local:
                    raise ValueError('ambiguous base')
                local[row[0]]=row[1:]
            prev=db.execute("""SELECT b.close_price FROM public.market_bar b
                WHERE b.stock_code=%s AND b.period='day' AND b.close_price>0 AND b.volume>0 AND b.trade_date=(
                SELECT max(trade_date) FROM public.trading_calendar WHERE is_open AND trade_date<%s)""",
                (symbol[3:],days[0])).fetchone()
            previous=prev[0] if prev else None
        refs=references(db,symbol,versions,set(days)-local.keys())
        existing={}
        if write:
            existing=dict(db.execute("""SELECT trade_date,digest FROM bao_history_v1.latest
                WHERE symbol=%s AND trade_date BETWEEN %s AND %s""",(symbol,days[0],days[-1])))
        records=[]
        stats=Counter()
        for day in days:
            bar=bars.get(day)
            base=local.get(day)
            ref=refs[day]
            verdict=classify(bar,base,ref,previous)
            stats[verdict]+=1
            if not index and not base:
                stats['stock_gaps']+=1
                reason = gap_reason(verdict, ref)
                stats[f'gap:{day.year}:{symbol[:2]}:{reason}'] += 1
                if details is not None:
                    details.append({'symbol':symbol, 'date':str(day), 'reason':reason,
                                    'verdict':verdict, 'revisions':ref.get('revision_ids', {})})
            if bar and bar[7]:
                stats['st_days']+=1
            prices=[str(x) if x is not None else None for x in bar[:6]] if bar else None
            status=bar[6:] if bar else (None,None)
            evidence={'source':'baostock','adjustflag':'3','reference':ref}
            if listing:
                evidence['ipo']=str(listing[0])
                evidence['delisted']=str(listing[1]) if listing[1] else None
            if base:
                evidence['version']=base[-1]
                evidence['base_digest']=hashlib.sha256(str(base).encode()).hexdigest()
            if bar and bar[6] is False:
                evidence['previous_close']=str(previous) if previous is not None else None
            # A missing or unconfirmed day breaks the valuation chain.
            previous=base[3] if base and base[3] and base[3]>0 and (base[4] or 0)>0 else (
                bar[3] if verdict=='HALT_MATCH' else None)
            digest=hashlib.sha256(json.dumps([symbol,str(day),prices,status,evidence,verdict],
                                             sort_keys=True,allow_nan=False).encode()).hexdigest()
            if not write or existing.get(day)==digest:
                continue
            # Avoid duplicating verified stock OHLC in the secondary store.
            records.append((symbol,day,index,not index and base is None,verdict,*status,
                            Jsonb(prices) if prices and verdict!='MATCH' else None,Jsonb(evidence),digest))
        if records:
            with db.cursor().copy("""COPY bao_history_v1.observation
               (symbol,trade_date,is_index,gap,verdict,trading,is_st,bar,evidence,digest) FROM STDIN""") as cp:
                for record in records:
                    cp.write_row(record)
        stats['inserted']=len(records)
        return stats

def guard():
    if shutil.disk_usage('/').free < 10_400_000_000:
        raise RuntimeError('disk reserve')


def deadline(sig,frame):
    raise TimeoutError('source timeout')


def bounded(seconds,fn,*args):
    signal.alarm(seconds)
    try:
        return fn(*args)
    finally:
        signal.alarm(0)


def run(db,bs,a):
    stats=Counter()
    listing=bounded(120,listing_dates,bs) if a.scope!='index' else {}
    pool=plan(db,a.start,a.end,a.scope,listing,stats)
    if not pool and (stats['unknown_listing'] or stats['listing_conflict']):
        raise RuntimeError('no verified securities')
    selected=sorted(pool)[a.offset:a.offset+a.limit]
    print('planned',len(pool),'selected',len(selected),dict(stats),flush=True)
    versions=revisions(db,a.start,a.end,a.scope=='index')
    if a.write:
        guard()
        if not db.execute("SELECT to_regnamespace('bao_history_v1')").fetchone()[0]:
            with db.transaction():
                db.execute(DDL)
    for n,s in enumerate(selected,1):
        days=pool[s]
        if a.write:
            guard()
        time.sleep(.15)
        try:
            bars=bounded(40,fetch,bs,s,days[0],days[-1])
            details = [] if getattr(a,'gap_details',False) else None
            result=reconcile(db,s,days,bars,versions,a.write,listing.get(s),details)
            for item in details or ():
                print('gap',json.dumps(item,sort_keys=True),flush=True)
        except (ValueError,RuntimeError,InvalidOperation) as ex:
            stats['rejected_symbols']+=1
            print('rejected',s,type(ex).__name__,flush=True)
            if stats['rejected_symbols']>=10:
                raise RuntimeError('source failures')
            continue
        stats.update(result)
        stats['symbols']+=1
        if a.scope=='index' or n<=2:
            print(s,dict(result),flush=True)
        if n%50==0:
            print('progress',n,dict(stats),flush=True)
    print('summary',json.dumps(stats,sort_keys=True),flush=True)
    return 2 if stats['rejected_symbols'] else 0


def main():
    import baostock as bs
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('scope',choices=['gaps','stocks','index'])
    parser.add_argument('start',type=dt.date.fromisoformat)
    parser.add_argument('end',type=dt.date.fromisoformat)
    parser.add_argument('--offset',type=int,default=0)
    parser.add_argument('--limit',type=int,default=600)
    parser.add_argument('--gap-details',action='store_true',help='include per-session reconciliation evidence')
    parser.add_argument('--write',action='store_true')
    a=parser.parse_args()
    if not (0<=a.offset and 1<=a.limit<=1000 and 0<=(a.end-a.start).days<=(3660 if a.scope=='index' else 366)):
        parser.error('invalid range')
    socket.setdefaulttimeout(18)
    signal.signal(signal.SIGALRM,deadline)
    with psycopg.connect(os.environ['MARKET_SYNC_DSN'],autocommit=True,connect_timeout=6) as db:
        db.execute("SET statement_timeout='45s'")
        db.execute("SET plan_cache_mode=force_custom_plan")
        db.execute("SET lock_timeout='1s'")
        if not a.write:
            db.execute('SET default_transaction_read_only=on')
        name,locked=db.execute('SELECT current_database(),pg_try_advisory_lock(734819228)').fetchone()
        if not locked or name!='quantlab_market_data':
            raise RuntimeError('unexpected target or concurrent run')
        if bounded(25,bs.login).error_code!='0':
            raise RuntimeError('login failed')
        try:
            return run(db,bs,a)
        finally:
            bounded(10,bs.logout)


if __name__=='__main__':
    try:
        raise SystemExit(main())
    except Exception as exc:
        print('stopped',type(exc).__name__,flush=True)
        raise SystemExit(1)
