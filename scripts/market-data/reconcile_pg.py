import os
import psycopg
from test_reconcile import day, halt, trade, idx, r

with psycopg.connect(os.environ['DSN'],autocommit=True) as db:
    assert db.execute('select current_database()').fetchone()[0]=='reconcile_test'
    db.execute("""
    create table public.trading_calendar(trade_date date primary key,is_open bool);
    insert into public.trading_calendar values ('2025-07-07',true),('2025-07-08',true);
    create table public.security(stock_code text, exchange text, listing_date date, delisting_date date,asset_type text,status text);
    insert into public.security values ('000070','SZSE',null,null,'STOCK','LISTED');
    create table public.market_bar(stock_code text, period text, trade_date date,open_price numeric,high_price numeric,
    low_price numeric,close_price numeric,volume bigint,amount numeric,data_version text);
    insert into public.market_bar values ('000070','day','2025-07-07',8,8.03,8,8.03,123,990,'frozen');
    create schema market_ingest;
    create table market_ingest.daily_revision(id bigint,trade_date date,dataset text,source text,visible_at timestamptz,withdrawn bool);
    create table market_ingest.daily_revision_row(revision_id bigint,object_code text,payload jsonb);
    insert into market_ingest.daily_revision values (1,'2025-07-08','suspend_d','daoshare',now(),false);
    insert into market_ingest.daily_revision_row values (1,'000070.SZ','{"ts_code":"000070.SZ","trade_date":"20250708","suspend_type":"S"}');
    """)
    query='select * from public.market_bar'
    old=db.execute(query).fetchall()
    s='sz.000070'
    ver=r.revisions(db,day,day,False)
    assert r.plan(db,day,day,'gaps',{s:(day,None)},r.Counter())=={s:[day]}
    assert r.plan(db,day,day,'gaps',{s:(day+r.dt.timedelta(days=1),None)},r.Counter())=={}
    def call(row,write=True):
        return r.reconcile(db,row[1],[day],dict([r.parse(row,row[1])]),ver,write)
    details = []
    outcome = r.reconcile(db,s,[day],dict([r.parse(halt,s)]),ver,False,details=details)
    assert outcome['HALT_MATCH']==1 and outcome['gap:2025:sz:VERIFIED_HALT']==1
    assert details == [dict(symbol=s,date=str(day),reason='VERIFIED_HALT',
                            verdict='HALT_MATCH',revisions={'suspend_d':1})]
    assert db.execute(query).fetchall()==old
    # An unconfirmed halt cannot anchor a second day, even at the same price.
    following=day+r.dt.timedelta(days=1)
    db.execute("insert into public.trading_calendar values (%s,true)",(following,))
    db.execute("""insert into market_ingest.daily_revision_row values(2,'000070.SZ',
              '{"ts_code":"000070.SZ","trade_date":"20250709","suspend_type":"S"}')""")
    observations=dict.fromkeys([day,following],r.parse(halt,s)[1])
    versions=[('suspend_d',following,2,False)]
    assert r.reconcile(db,s,[day,following],observations,versions,False)['HALT_OBSERVED']==2
    assert r.reconcile(db,s,[day,following],observations,ver+versions,False)['HALT_MATCH']==2
    db.execute(r.DDL)
    assert call(halt)['inserted']==1 and call(halt)['inserted']==0
    assert db.execute("select trading,volume,close_price from bao_history_v1.verified_supplement").fetchone()==(False,None,r.D('8.03'))
    assert call(idx)['INDEX_OBSERVED']==1
    assert call(trade)['CONFLICT']==1
    assert not db.execute('select * from bao_history_v1.verified_supplement').fetchall()
    assert db.execute("select verdict from bao_history_v1.gap_evidence").fetchall()==[('CONFLICT',)]
    assert db.execute("select count(*) from bao_history_v1.index_history").fetchone()==(1,)
    assert db.execute("select count(*) from bao_history_v1.observation").fetchone()==(3,)
    try:
        with db.transaction():
            db.execute("insert into bao_history_v1.observation default values")
    except psycopg.errors.NotNullViolation:
        pass
    else:
        raise AssertionError('bad input not rejected')
    assert db.execute("select count(*) from bao_history_v1.observation").fetchone()==(3,)
    assert db.execute(query).fetchall()==old
    print("PASS calendar listing revisions append replay idempotence rollback history")

    import incremental as inc
    listings=inc.verified_listings(db,{s:(day,None)})
    assert listings==[(s,day)]
    assert inc.publish(db,listings)==1
    assert inc.publish(db,listings)==0
    try:
        inc.publish(db,[(s,day-r.dt.timedelta(days=1))])
    except ValueError:
        pass
    else:
        raise AssertionError("changed listing accepted")
    assert db.execute("select ipo from bao_history_v1.listings").fetchone()==(day,)
    assert db.execute(query).fetchall()==old
    print("PASS listing idempotence and revision guard")

    import history_audit as audit
    db.execute("""
    create table external_adjustment_event(stock_code text,effective_date date,back_factor numeric,provider text default 'baostock',version text default 'baostock-adjust-events-v1');
    insert into external_adjustment_event(stock_code,effective_date,back_factor) values ('000070','2025-07-06',100),('000070','2025-07-08',150);
    insert into market_ingest.daily_revision values (2,'2025-07-07','adj_factor','daoshare',now(),false),(3,'2025-07-08','adj_factor','daoshare',now(),false);
    insert into market_ingest.daily_revision_row values (2,'000070.SZ','{"ts_code":"000070.SZ","trade_date":"20250707","adj_factor":"2"}'),(3,'000070.SZ','{"ts_code":"000070.SZ","trade_date":"20250708","adj_factor":"3"}');
    """)
    start,end=r.dt.date(2025,7,7),r.dt.date(2025,7,8)
    assert audit.factors(db,start,end)['counts']['agree']==1
    db.execute("update market_ingest.daily_revision set withdrawn=true where id=3")
    assert audit.factors(db,start,end)['counts']['unknown']==1
    assert db.execute(query).fetchall()==old
    print('PASS factor changes and withdrawals')

    import hs300_pair as pair
    with db.transaction():
        assert pair.publish(db,[(day,True,10,10)])==1
    with db.transaction():
        assert pair.publish(db,[(day,True,10,10)])==0
    try:
        with db.transaction():
            pair.publish(db,[(start,True,10,10),(day,True,11,11)])
    except ValueError:
        pass
    else:
        raise AssertionError("changed quote accepted")
    assert db.execute("select count(*) from bao_history_v1.hs300_pair").fetchone()==(1,)
    print("PASS pair rollback and replay")
