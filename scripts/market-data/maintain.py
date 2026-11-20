#!/usr/bin/env python3
"""Independent, staged market metadata ingestion. Never writes daily prices."""
import argparse
import datetime as dt
from decimal import Decimal, InvalidOperation
import json
import logging
import os
import socket
import signal
from contextlib import contextmanager
import time

LOG = logging.getLogger('market-data')
PROVIDER = 'baostock'
FACTOR_VERSION = 'baostock-adjust-events-v1'
SCHEMA = '''
CREATE TABLE IF NOT EXISTS external_market_progress(
 provider TEXT NOT NULL, version TEXT NOT NULL, item TEXT NOT NULL,
 completed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), PRIMARY KEY(provider,version,item));
CREATE TABLE IF NOT EXISTS external_market_empty(
 provider TEXT NOT NULL, version TEXT NOT NULL, item TEXT NOT NULL,
 checked_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), PRIMARY KEY(provider,version,item));
CREATE TABLE IF NOT EXISTS external_adjustment_event(
 provider TEXT NOT NULL, version TEXT NOT NULL, stock_code TEXT NOT NULL,
 effective_date DATE NOT NULL, fore_factor NUMERIC NOT NULL,
 back_factor NUMERIC NOT NULL, event_factor NUMERIC NOT NULL,
 raw JSONB NOT NULL, updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 PRIMARY KEY(provider,version,stock_code,effective_date));
'''


class ProviderDeadline(BaseException):
    pass


@contextmanager
def deadline(seconds):
    def expired(signum,frame):
        raise ProviderDeadline('upstream call exceeded deadline')
    old=signal.signal(signal.SIGALRM,expired)
    signal.setitimer(signal.ITIMER_REAL,seconds)
    try:
        yield
    finally:
        signal.setitimer(signal.ITIMER_REAL,0)
        signal.signal(signal.SIGALRM,old)


def normalize_events(rows, code):
    """Preserve provider event semantics; do not assume these are daily factors."""
    output, seen = [], set()
    for row in rows:
        if row.get('code') != code:
            raise ValueError('factor code mismatch')
        day = dt.date.fromisoformat(row['dividOperateDate'])
        if day in seen:
            raise ValueError('duplicate factor event date')
        seen.add(day)
        values = []
        for key in ('foreAdjustFactor', 'backAdjustFactor', 'adjustFactor'):
            try:
                n = Decimal(row[key])
            except (InvalidOperation, KeyError, TypeError):
                raise ValueError('invalid factor value')
            if not n.is_finite() or n <= 0:
                raise ValueError('invalid factor value')
            values.append(n)
        output.append((day, *values, row))
    return sorted(output, key=lambda x: x[0])


def baocode(code):
    if len(code) != 6 or not code.isdigit():
        return None
    if code.startswith('6'):
        return 'sh.' + code
    if code.startswith(('0', '3')):
        return 'sz.' + code
    return None  # Beijing and other asset types require separate coverage tests.


def names(df, exchange):
    result, seen = [], set()
    for row in df.to_dict('records'):
        code = str(row.get('证券代码', row.get('A股代码', ''))).strip().zfill(6)
        name = str(row.get('证券简称', row.get('A股简称', ''))).strip()
        if len(code) != 6 or not code.isdigit() or not name or name.lower() == 'nan' or code in seen:
            raise ValueError('invalid or duplicate security entry')
        seen.add(code)
        result.append((code, name, exchange))
    if not result:
        raise ValueError('empty security list; refusing to overwrite data')
    return result


def fetch_events(bs, code, end):
    rs = bs.query_adjust_factor(code=code, start_date='1990-01-01', end_date=end)
    if rs.error_code != '0':
        raise RuntimeError('BaoStock factor error ' + rs.error_code + ': ' + rs.error_msg)
    rows = []
    while rs.next():
        rows.append(dict(zip(rs.fields, rs.get_row_data())))
    if rs.error_code != '0':
        raise RuntimeError('BaoStock factor pagination failed')
    return normalize_events(rows, code)


def run(args):
    socket.setdefaulttimeout(20)
    import requests
    original = requests.sessions.Session.request
    last_http = [None]
    def bounded(self, *a, **kw):
        # AKShare may paginate internally (e.g. Beijing listings). Rate-limit
        # actual requests as well as top-level library calls.
        if last_http[0] is not None:
            time.sleep(max(0, args.interval-(time.monotonic()-last_http[0])))
        last_http[0]=time.monotonic()
        kw.setdefault('timeout', (8, 25))
        return original(self, *a, **kw)
    requests.sessions.Session.request = bounded
    import psycopg
    from psycopg.types.json import Jsonb
    dsn = os.environ.get('MARKET_SYNC_DSN')
    if not dsn:
        raise ValueError('MARKET_SYNC_DSN is required')
    # Environment never printed; database writes require explicit --write.
    conn = psycopg.connect(dsn, autocommit=True, connect_timeout=10)
    with conn:
        lock = 734819220 if args.task == 'securities' else 734819221
        if not conn.execute('SELECT pg_try_advisory_lock(%s)', (lock,)).fetchone()[0]:
            raise RuntimeError('external maintenance task already running')
        if args.write:
            conn.execute(SCHEMA)
        today = dt.datetime.now(dt.timezone(dt.timedelta(hours=8))).date()
        def recent(provider, version, item):
            if not args.write:
                return False
            return conn.execute('''SELECT EXISTS(SELECT 1 FROM external_market_progress
              WHERE provider=%s AND version=%s AND item=%s
              AND completed_at >= NOW()-INTERVAL '7 days')''', (provider, version, item)).fetchone()[0]
        def done(provider, version, item):
            conn.execute('''INSERT INTO external_market_progress(provider,version,item) VALUES(%s,%s,%s)
              ON CONFLICT(provider,version,item) DO UPDATE SET completed_at=NOW()''', (provider, version, item))
        last = None
        def wait():
            nonlocal last
            if last is not None:
                time.sleep(max(0, args.interval - (time.monotonic() - last)))
            last = time.monotonic()
        if args.task == 'securities':
            import akshare as ak
            jobs = [('sh-main', 'SSE', ak.stock_info_sh_name_code, {'symbol':'主板A股'}),
                    ('sh-star', 'SSE', ak.stock_info_sh_name_code, {'symbol':'科创板'}),
                    ('sz', 'SZSE', ak.stock_info_sz_name_code, {'symbol':'A股列表'}),
                    ('bj', 'BSE', ak.stock_info_bj_name_code, {})]
            for item, exchange, fn, kwargs in jobs:
                if recent('akshare-exchange', 'names-v1', item):
                    LOG.info('securities group=%s cached', item)
                    continue
                wait()
                entries = names(fn(**kwargs), exchange)
                if args.write:
                    with conn.transaction():
                        for code, name, exchange in entries:
                            conn.execute('''INSERT INTO security(stock_code,stock_name,market,exchange,asset_type,status)
                              VALUES(%s,%s,'CN',%s,'STOCK','LISTED') ON CONFLICT(stock_code) DO UPDATE SET
                              stock_name=EXCLUDED.stock_name,exchange=EXCLUDED.exchange,status=EXCLUDED.status''', (code,name,exchange))
                        done('akshare-exchange','names-v1',item)
                LOG.info('securities group=%s rows=%d write=%s', item, len(entries), args.write)
        else:
            import baostock as bs
            with deadline(30):
                rs = bs.login()
            if rs.error_code != '0':
                raise RuntimeError('BaoStock login failed: ' + rs.error_msg)
            try:
                # Codes are from already ingested stock bars, not from index lists.
                codes = [r[0] for r in conn.execute('''SELECT DISTINCT stock_code FROM market_bar
                  WHERE period='day' ORDER BY stock_code''')]
                if args.symbols:
                    allowed=set(args.symbols.split(','));codes=[code for code in codes if code in allowed]
                if args.write:
                    # Always finish unseen codes before refreshing old completions.
                    seen={r[0] for r in conn.execute('SELECT item FROM external_market_progress WHERE provider=%s AND version=%s',(PROVIDER,FACTOR_VERSION))}
                    seen.update(r[0] for r in conn.execute('SELECT item FROM external_market_empty WHERE provider=%s AND version=%s',(PROVIDER,FACTOR_VERSION)))
                    codes.sort(key=lambda code:(code in seen,code))
                attempted = completed = 0
                for code in codes:
                    upstream = baocode(code)
                    if not upstream:
                        continue
                    if recent(PROVIDER, FACTOR_VERSION, code):
                        continue
                    if args.write and conn.execute("SELECT EXISTS(SELECT 1 FROM external_market_empty WHERE provider=%s AND version=%s AND item=%s AND checked_at>NOW()-INTERVAL '1 day')",(PROVIDER,FACTOR_VERSION,code)).fetchone()[0]:
                        continue
                    if attempted >= args.limit:
                        break
                    wait()
                    attempted += 1
                    with deadline(45):
                        events = fetch_events(bs, upstream, today.isoformat())
                    if not events:
                        if args.write:
                            conn.execute("INSERT INTO external_market_empty(provider,version,item) VALUES(%s,%s,%s) ON CONFLICT(provider,version,item) DO UPDATE SET checked_at=NOW()",(PROVIDER,FACTOR_VERSION,code))
                        LOG.warning('no factor events stock=%s; left pending with one-day cooldown', code)
                        continue
                    if args.write:
                        with conn.transaction():
                            for day, fore, back, event, raw in events:
                                conn.execute('''INSERT INTO external_adjustment_event
                                  (provider,version,stock_code,effective_date,fore_factor,back_factor,event_factor,raw)
                                  VALUES(%s,%s,%s,%s,%s,%s,%s,%s)
                                  ON CONFLICT(provider,version,stock_code,effective_date) DO UPDATE SET
                                  fore_factor=EXCLUDED.fore_factor,back_factor=EXCLUDED.back_factor,
                                  event_factor=EXCLUDED.event_factor,raw=EXCLUDED.raw,updated_at=NOW()''',
                                  (PROVIDER,FACTOR_VERSION,code,day,fore,back,event,Jsonb(raw)))
                            done(PROVIDER,FACTOR_VERSION,code)
                    completed += 1
                    LOG.info('factor-events stock=%s events=%d write=%s', code,len(events),args.write)
                LOG.info('factor batch attempted=%d completed=%d limit=%d',attempted,completed,args.limit)
            finally:
                try:
                    with deadline(5):
                        bs.logout()
                except ProviderDeadline:
                    LOG.warning('BaoStock logout timed out')


def main():
    p = argparse.ArgumentParser()
    p.add_argument('--task', required=True, choices=('securities','factors'))
    p.add_argument('--symbols',default='',help='optional comma-separated codes for small acceptance batches')
    p.add_argument('--write', action='store_true', help='otherwise read-only preview')
    p.add_argument('--limit',type=int,default=3,help='maximum factor codes per batch; default small acceptance batch')
    p.add_argument('--interval',type=float,default=5,help='minimum seconds between library calls, >=5')
    args = p.parse_args()
    if args.limit < 1 or args.limit > 500 or args.interval < 5:
        p.error('limit must be 1..500, interval must be >=5')
    logging.basicConfig(level=logging.INFO,format='%(asctime)s %(levelname)s %(message)s')
    try:
        run(args)
    except ProviderDeadline:
        LOG.error('provider timed out; committed progress retained, retry later')
        raise SystemExit(1)

if __name__ == '__main__':
    main()
