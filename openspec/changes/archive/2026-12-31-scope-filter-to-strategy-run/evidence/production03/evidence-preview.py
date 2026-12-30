from pathlib import Path
import sys,psycopg,datetime as dt,hashlib,decimal,shlex,socket
sys.path.insert(0,'/opt/quantlab/bin/verified-v1')
import reconcile as x,baostock as bs
assert hashlib.sha256(Path(x.__file__).read_bytes()).hexdigest()=='f4708fdba029fc15042344a4e063aa22e1515f1abe4bd2c2a71beb8cc431cab4'
dsn=next(shlex.split(l.split('=',1)[1])[0] for l in Path('/opt/quantlab/market-sync.env').read_text().splitlines() if l.startswith('MARKET_SYNC_DSN='))
def build_proposed_rows(db,x,bars):
 import datetime as dt,hashlib,json,decimal
 from psycopg.types.json import Jsonb
 symbol='sh.688005'
 days=[dt.date(2026,1,i) for i in [13,14,15,16,19]]
 start,a,b,c,end=days
 stops=days[1:4]
 assert sorted(bars)==days
 D=decimal.Decimal
 assert db.execute("select trade_date from trading_calendar where is_open and trade_date between %s and %s order by 1",(start,end)).fetchall()==[(t,) for t in days]
 for table,q in [('market_bar',"select trade_date,close_price,volume from market_bar where period='day' and stock_code='688005'"),('daily_price',"select trade_date,close,vol*100 from market_ingest.daily_price where source='daoshare' and dataset='daily' and ts_code='688005.SH'")]:
  actual=db.execute(q+" and trade_date between %s and %s order by 1",(start,end)).fetchall()
  assert actual==[(start,D('37.35'),45755308),(end,D('33.18'),89257403)],table
 assert all(bars[k][6] is True and bars[k][3]==p for k,p in [(start,D('37.35')),(end,D('33.18'))])
 assert db.execute("select count(*) from market_ingest.batch where source='daoshare' and status='complete' and dataset in ('daily','suspend_d') and trade_date between %s and %s",(a,c)).fetchone()[0]==6
 assert db.execute("select trade_date,suspend_type,suspend_timing from market_ingest.stock_suspension where source='daoshare' and ts_code='688005.SH' and trade_date between %s and %s order by 1,2",(a,c)).fetchall()==[(a,'S',''),(b,'R',''),(b,'S',''),(c,'S','')]
 versions=x.revisions(db,a,c,False)
 assert {day:i for k,day,i,w in versions if k=='suspend_d' and not w}=={a:5513,b:5514,c:31499}
 refs=x.references(db,symbol,versions,set(stops))
 assert not db.execute("select 1 from bao_history_v1.observation where symbol=%s and trade_date between %s and %s",(symbol,a,c)).fetchone()
 assert db.execute("select count(*) from market_ingest.suspension_correction where old_id=5515 and new_id=31499 and new_hash='1fafc2e112d587e37d7798f3e01cfad9b27ce8da06d5d71abddc139a6df42bf8'").fetchone()[0]==1
 records=[]
 prev=bars[start][3]
 for day in stops:
  bar=bars[day]
  assert all(val==prev==D('37.35') for val in bar[:4]) and bar[6] is False and bar[7] is False and all(val in (None,0) for val in bar[4:6])
  ref=refs[day]
  direct=x.classify(bar,None,ref,prev)
  extra={}
  if day==b:
   assert direct=='CONFLICT' and ref.get('ambiguous') and set(ref)=={'suspend_d','revision_ids','ambiguous'} and ref['revision_ids']=={'suspend_d':5514}
   events=[p for p, in db.execute("select payload from market_ingest.daily_revision_row where revision_id=5514 and object_code='688005.SH' order by payload->>'suspend_type'")]
   assert events==[dict(ts_code='688005.SH',trade_date='20260115',suspend_type=k,suspend_timing=None) for k in ['R','S']]
   extra={'source_events':events,'original_classification':direct,'notice':'https://star.sse.com.cn/disclosure/listedinfo/announcement/c/new/2026-01-16/688005_20260116_ZIG4.pdf','continued_halt':'https://paper.cnstock.com/html/2026-01/15/content_2170059.htm','basis':'Explicit continued full-day suspension; no execution in either price feed; prior close unchanged. Both source events retained.'}
   ref={'suspend_d':events[1],'revision_ids':ref['revision_ids']}
  else:assert direct=='HALT_MATCH'
  verdict=x.classify(bar,None,ref,prev)
  assert verdict=='HALT_MATCH'
  prices=[str(val) if val is not None else None for val in bar[:6]]
  evidence={'source':'baostock','adjustflag':'3','reference':ref,'previous_close':str(prev),**extra}
  digest=hashlib.sha256(json.dumps([symbol,str(day),prices,bar[6:],evidence,verdict],sort_keys=True,allow_nan=False).encode()).hexdigest()
  records.append((symbol,day,False,True,verdict,*bar[6:],Jsonb(prices),Jsonb(evidence),digest))
  print('proposed',day,'raw',direct,'checked',verdict,'previous',prev,'revision',ref['revision_ids']['suspend_d'],digest)
  prev=bar[3]
 return records
socket.setdefaulttimeout(15)
assert bs.login().error_code=='0'
try:bars=x.fetch(bs,'sh.688005',dt.date(2026,1,13),dt.date(2026,1,19))
finally:bs.logout()
with psycopg.connect(dsn) as db:
 db.execute('SET TRANSACTION ISOLATION LEVEL REPEATABLE READ, READ ONLY')
 db.execute("SET LOCAL statement_timeout='10s'")
 assert db.execute('select current_database()').fetchone()[0]=='quantlab_market_data'
 records=build_proposed_rows(db,x,bars)
 assert len(records)==3
 print("read-only",db.execute('show transaction_read_only').fetchone()[0])
