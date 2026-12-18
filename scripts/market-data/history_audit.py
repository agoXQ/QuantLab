"""Read-only factor diagnostics and bounded historical checks. Never replace raw inputs."""
import argparse
import datetime as dt
import json
import os
import signal
import socket
import time
from collections import Counter, defaultdict
from decimal import Decimal as D, InvalidOperation

import psycopg
import reconcile as r


def positive(x):
    try:
        value = D(str(x))
    except (InvalidOperation, ValueError):
        return False
    return value.is_finite() and value > 0


def compare(a, b, c, d):
    # Vendor levels use different anchors. Compare only the same change interval.
    if any(x is None for x in (a,b,c,d)):
        return 'unknown'
    if not all(positive(x) for x in (a,b,c,d)):
        return 'invalid'
    ratio = (D(str(b))*D(str(c))) / (D(str(a))*D(str(d)))
    return 'agree' if abs(ratio-1) <= D('0.0001') else 'diverge'


def window(days, bounds):
    ipo, out = bounds
    return [d for d in days if ipo <= d and (out is None or d < out)]


def factors(db, start, end):
    stats = Counter()
    events = defaultdict(dict)
    level = {}
    examples = []
    for code, day, value in db.execute("""SELECT stock_code,effective_date,back_factor
            FROM external_adjustment_event
            WHERE provider='baostock' AND version='baostock-adjust-events-v1'
            AND effective_date<=%s ORDER BY effective_date""",(end,)):
        if day < start:
            level[code] = value
        else:
            events[day][code] = value
    versions = dict(db.execute("""SELECT DISTINCT ON(trade_date) trade_date,
        CASE WHEN NOT withdrawn THEN id END FROM market_ingest.daily_revision
        WHERE source='daoshare' AND dataset='adj_factor' AND trade_date BETWEEN %s AND %s
        AND visible_at<=now() ORDER BY trade_date,visible_at DESC,id DESC""",(start,end)))
    sessions = [x[0] for x in db.execute("""SELECT trade_date FROM trading_calendar
            WHERE is_open AND trade_date BETWEEN %s AND %s ORDER BY trade_date""",(start,end))]
    if not sessions:
        raise ValueError('calendar')
    stats['off_calendar_revisions'] = len(set(versions)-set(sessions))
    stats['off_calendar_events'] = sum(len(events[d]) for d in set(events)-set(sessions))
    prior = {}
    for day in sessions:
        revision = versions.get(day)
        stats['sessions'] += 1
        current = {}
        if revision is None:
            stats['missing_days'] += 1
        else:
            for obj,raw,stamp,code in db.execute("""SELECT object_code,payload->>'adj_factor',
                payload->>'trade_date',payload->>'ts_code' FROM market_ingest.daily_revision_row
                WHERE revision_id=%s""",(revision,)):
                stats['rows'] += 1
                if not obj or obj!=code or stamp!=day.strftime('%Y%m%d') or not positive(raw):
                    stats['invalid_rows'] += 1
                    continue
                if obj in current:
                    current[obj] = None
                    stats['duplicates'] += 1
                else:
                    current[obj] = D(raw)
            if not current:
                stats['empty_days'] += 1
        for obj, value in current.items():
            if value is None or not prior.get(obj) or value==prior[obj]:
                continue
            stats['daily_changes'] += 1
            if obj.split('.')[0] not in events[day]:
                stats['no_same_day_event'] += 1
        for symbol, value in events[day].items():
            obj = symbol + ('.SH' if symbol.startswith('6') else '.SZ')
            verdict = compare(prior.get(obj),current.get(obj),level.get(symbol),value)
            stats[verdict] += 1
            if verdict=='diverge' and len(examples)<10:
                examples.append([obj,str(day)])
            level[symbol] = value
        prior = current
    return {'counts':dict(stats),'divergences':examples}


def history(db, bs, start, end, limit):
    if start>end or (end-start).days>366 or not 1<=limit<=100:
        raise ValueError('invalid window')
    days=[d for d, in db.execute("""SELECT trade_date FROM trading_calendar
            WHERE is_open AND trade_date BETWEEN %s AND %s ORDER BY trade_date""",(start,end))]
    if not days:
        raise ValueError('missing calendar')
    pool=db.execute("""SELECT l.symbol,l.ipo FROM bao_history_v1.listings l JOIN security s
        ON l.symbol=(case s.exchange when 'SSE' then 'sh.' when 'SZSE' then 'sz.' end)||s.stock_code
        WHERE s.status='LISTED' AND s.asset_type='STOCK' AND l.ipo<=%s
        ORDER BY s.stock_code LIMIT %s""",(end,limit)).fetchall()
    if len(pool)!=limit:
        raise ValueError('incomplete pool')
    versions=r.revisions(db,start,end,False)
    stats=Counter()
    for offset in range(0,len(pool),25):
        if r.bounded(25,bs.login).error_code!='0':
            raise RuntimeError('login')
        try:
            for symbol,ipo in pool[offset:offset+25]:
                r.guard()
                valid=window(days,(ipo,None))
                if not valid:
                    continue
                time.sleep(.3)
                try:
                    bars=r.bounded(45,r.fetch,bs,symbol,valid[0],valid[-1])
                except (RuntimeError,OSError):
                    print('retry source',symbol,flush=True)
                    r.bounded(10,bs.logout)
                    time.sleep(2)
                    if r.bounded(25,bs.login).error_code!='0':
                        raise RuntimeError('login')
                    bars=r.bounded(45,r.fetch,bs,symbol,valid[0],valid[-1])
                stats.update(r.reconcile(db,symbol,valid,bars,versions,True,(ipo,None)))
                stats['symbols']+=1
                stats['security_days']+=len(valid)
        finally:
            r.bounded(10,bs.logout)
        print('progress',start,dict(stats),flush=True)
    return dict(stats)


def main():
    p=argparse.ArgumentParser()
    p.add_argument('mode',choices=['factors','history'])
    p.add_argument('start',type=dt.date.fromisoformat)
    p.add_argument('end',type=dt.date.fromisoformat)
    p.add_argument('--limit',type=int,default=60)
    p.add_argument('--write',action='store_true')
    args=p.parse_args()
    if args.write!=(args.mode=='history') or args.start>args.end:
        p.error('only history needs --write')
    signal.signal(signal.SIGALRM,r.deadline)
    socket.setdefaulttimeout(18)
    with psycopg.connect(os.environ['MARKET_SYNC_DSN'],autocommit=True,connect_timeout=6) as db:
        db.execute("SET statement_timeout='30s'")
        db.execute("SET lock_timeout='1s'")
        if db.execute("select current_database()").fetchone()[0]!='quantlab_market_data':
            raise ValueError('target')
        if args.mode=='factors':
            with db.transaction():
                db.execute('SET TRANSACTION ISOLATION LEVEL REPEATABLE READ READ ONLY')
                result=factors(db,args.start,args.end)
        else:
            import baostock as bs
            if not db.execute('SELECT pg_try_advisory_lock(734819228)').fetchone()[0]:
                raise RuntimeError('busy')
            result=history(db,bs,args.start,args.end,args.limit)
        print('result',json.dumps(result,sort_keys=True),flush=True)


if __name__=='__main__':
    try:
        main()
    except Exception as exc:
        print('audit stopped',type(exc).__name__,flush=True)
        raise SystemExit(1)
