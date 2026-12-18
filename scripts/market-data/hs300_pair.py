"""Append historical research evidence only. Never update the primary feed."""
import argparse
import datetime as dt
from decimal import Decimal
import os
import signal
import socket
import time

import baostock as bs
import psycopg
import reconcile as r

START = dt.date(2019, 9, 1)
END = dt.date(2025, 6, 22)
URL = 'https://money.finance.sina.com.cn/quotes_service/api/json_v2.php/CN_MarketData.getKLineData'


def paired(days, calendar, bao, sina):
    result = []
    for i in range((END-START).days+1):
        d = START + dt.timedelta(days=i)
        if calendar.get(d) != (d in days) or (d in days) != (d in bao) or (d in days) != (d in sina):
            raise ValueError(f'calendar disagreement {d}')
        a = b = None
        if d in days:
            a, b = Decimal(str(bao[d][3])), sina[d]
            if not a.is_finite() or not b.is_finite() or min(a,b)<=0 or abs(a-b)>Decimal('.001'):
                raise ValueError(f'close disagreement {d}')
        result.append((d, d in days, a, b))
    return result


def collect():
    import requests
    quotes = requests.get(URL,params=dict(symbol='sh000300',scale=240,ma='no',datalen=2200),timeout=20)
    quotes.raise_for_status()
    sina = {}
    for v in quotes.json():
        day = dt.date.fromisoformat(v['day'])
        if day in sina:
            raise ValueError('duplicate quote')
        sina[day] = Decimal(v['close'])
    if r.bounded(25, bs.login).error_code!='0':
        raise RuntimeError('login')
    try:
        calendar = {}
        rs = bs.query_trade_dates(start_date=str(START),end_date=str(END))
        while rs.next():
            d, flag = rs.get_row_data()
            d = dt.date.fromisoformat(d)
            if d in calendar or flag not in ('0','1'):
                raise ValueError('calendar value')
            calendar[d] = flag=='1'
        if rs.error_code!='0':
            raise RuntimeError('calendar')
        bars = {}
        for year in range(START.year, END.year+1):
            time.sleep(.5)
            bars.update(r.bounded(40,r.fetch,bs,'sh.000300',max(START,dt.date(year,1,1)),min(END,dt.date(year,12,31))))
        return calendar, bars, sina
    finally:
        r.bounded(10,bs.logout)


def publish(db, rows):
    db.execute("""CREATE TABLE IF NOT EXISTS bao_history_v1.hs300_pair(
        id bigint generated always as identity unique,trade_date date primary key,
        is_open boolean not null,bao numeric,sina numeric,verified_at timestamptz not null default now(),
        check ((not is_open and bao is null and sina is null) or
               (is_open and bao is not null and sina is not null and bao>0 and sina>0 and abs(bao-sina)<=0.001)))""")
    db.execute("CREATE TEMP TABLE pending_pair(trade_date date primary key,is_open bool,bao numeric,sina numeric) ON COMMIT DROP")
    with db.cursor().copy("COPY pending_pair FROM STDIN") as cp:
        for row in rows:
            cp.write_row(row)
    added = db.execute("""INSERT INTO bao_history_v1.hs300_pair(trade_date,is_open,bao,sina)
        SELECT * FROM pending_pair ON CONFLICT(trade_date) DO NOTHING""").rowcount
    if db.execute("""SELECT EXISTS (SELECT * FROM pending_pair EXCEPT SELECT trade_date,is_open,bao,sina FROM bao_history_v1.hs300_pair)""").fetchone()[0]:
        raise ValueError('changed history')
    return added


def main():
    p=argparse.ArgumentParser()
    p.add_argument('--write',action='store_true')
    args=p.parse_args()
    signal.signal(signal.SIGALRM,r.deadline)
    socket.setdefaulttimeout(18)
    with psycopg.connect(os.environ['MARKET_SYNC_DSN'],autocommit=True,connect_timeout=6) as db:
        if db.execute('select current_database(),pg_try_advisory_lock(734819228)').fetchone()!=('quantlab_market_data',True):
            raise RuntimeError('target or lock')
        r.guard()
        data=collect()
        with db.transaction():
            db.execute("SET LOCAL lock_timeout='1s'")
            db.execute("SET LOCAL statement_timeout='10s'")
            days={d for d, in db.execute("select trade_date from trading_calendar where is_open and trade_date between %s and %s",(START,END))}
            rows=paired(days,*data)
            print('sessions',len(days),'different',sum(a!=b for _,_,a,b in rows),'inserted',publish(db,rows) if args.write else 0)


if __name__=='__main__':
    main()
