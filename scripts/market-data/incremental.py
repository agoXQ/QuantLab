"""Bounded end-of-day reconciliation for the existing BaoStock observation store."""
import argparse
import datetime as dt
import os
import signal
import socket
import time
from collections import Counter
from zoneinfo import ZoneInfo

import psycopg
import reconcile as r


def window(days, now):
    if not days or max(days) > now or (now-max(days)).days > 14:
        raise ValueError('stale calendar')
    return min(days), max(days)


def verified_listings(db, source):
    result = []
    for code, exchange, first, last in db.execute("""SELECT stock_code,exchange,listing_date,delisting_date
        FROM public.security WHERE status='LISTED' AND asset_type='STOCK'
        AND exchange IN ('SSE','SZSE') ORDER BY stock_code"""):
        symbol = ('sh.' if exchange == 'SSE' else 'sz.') + code
        if symbol not in source:
            continue
        ipo, out = source[symbol]
        if out or last or (first and first != ipo):
            continue
        result.append((symbol, ipo))
    if not result:
        raise RuntimeError('no matching securities')
    return result


def publish(db, items):
    r.guard()
    with db.transaction():
        db.execute("""CREATE TABLE IF NOT EXISTS bao_history_v1.listings(
            symbol text primary key, ipo date NOT NULL,
            collected_at timestamptz NOT NULL DEFAULT clock_timestamp())""")
        db.execute("CREATE TEMP TABLE batch_ipo(symbol text primary key,ipo date NOT NULL) ON COMMIT DROP")
        with db.cursor().copy('COPY batch_ipo FROM STDIN') as cp:
            for item in items:
                cp.write_row(item)
        changed = db.execute("""SELECT count(*) FROM bao_history_v1.listings l
            JOIN batch_ipo b USING(symbol) WHERE l.ipo<>b.ipo""").fetchone()[0]
        if changed:
            raise ValueError('listing revisions require manual review')
        return db.execute("""INSERT INTO bao_history_v1.listings(symbol,ipo)
            SELECT symbol,ipo FROM batch_ipo ON CONFLICT DO NOTHING""").rowcount


def login(bs):
    if r.bounded(25,bs.login).error_code!='0':
        raise RuntimeError('login')


def disconnect(bs):
    try:
        r.bounded(10,bs.logout)
    except (RuntimeError, OSError, AttributeError):
        print('session already closed',flush=True)


def refresh(db, bs, scope, start, end, source):
    stats = Counter()
    pool = r.plan(db,start,end,scope,source,stats)
    versions = r.revisions(db,start,end,scope=='index')
    # Bound a single night. Rotate the first symbol when a large backlog exists.
    names = sorted(pool)
    if len(names)>64:
        pivot = (end.toordinal()*64) % len(names)
        names = (names[pivot:]+names[:pivot])[:64]
        stats['deferred'] = len(pool)-len(names)
    if names:
        # Planning may outlive the vendor's idle timeout. Connect after SQL.
        login(bs)
        try:
            for symbol in names:
                days = pool[symbol]
                r.guard()
                time.sleep(.25)
                try:
                    bars = r.bounded(40,r.fetch,bs,symbol,days[0],days[-1])
                except (RuntimeError, OSError, AttributeError):
                    print('retry source',scope,symbol,flush=True)
                    disconnect(bs)
                    time.sleep(2)
                    login(bs)
                    bars = r.bounded(40,r.fetch,bs,symbol,days[0],days[-1])
                stats.update(r.reconcile(db,symbol,days,bars,versions,True,source.get(symbol)))
        finally:
            disconnect(bs)
    print(scope,start,end,len(names),dict(stats),flush=True)


def main():
    import baostock as bs
    parser=argparse.ArgumentParser()
    parser.add_argument('--listings-only',action='store_true')
    parser.add_argument('--write',action='store_true',required=True)
    args=parser.parse_args()
    socket.setdefaulttimeout(18)
    signal.signal(signal.SIGALRM,r.deadline)
    r.guard()
    now=dt.datetime.now(ZoneInfo('Asia/Shanghai'))
    today=now.date() if now.hour>=21 else now.date()-dt.timedelta(days=1)
    with psycopg.connect(os.environ['MARKET_SYNC_DSN'],autocommit=True,connect_timeout=8) as db:
        db.execute("SET statement_timeout='45s'")
        db.execute("SET lock_timeout='1s'")
        db.execute("SET plan_cache_mode=force_custom_plan")
        if db.execute('SELECT current_database(),pg_try_advisory_lock(734819228)').fetchone()!=('quantlab_market_data',True):
            raise RuntimeError('target or lock')
        login(bs)
        try:
            source=r.bounded(120,r.listing_dates,bs)
        finally:
            disconnect(bs)
        items=verified_listings(db,source)
        if len(items)<5000:
            raise ValueError('incomplete listing response')
        print('listings',len(items),'new',publish(db,items),flush=True)
        if not args.listings_only:
            days=[row[0] for row in db.execute("""SELECT trade_date FROM public.trading_calendar
                WHERE is_open AND trade_date<=%s ORDER BY trade_date DESC LIMIT 7""",(today,))]
            start,end=window(days,today)
            refresh(db,bs,'index',start,end,source)
            refresh(db,bs,'gaps',start,end,source)



if __name__=='__main__':
    try:
        main()
    except Exception as exc:
        print('increment stopped',type(exc).__name__,flush=True)
        raise SystemExit(1)
