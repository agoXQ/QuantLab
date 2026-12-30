set -euo pipefail
test "$(hostname)" = VM-0-11-ubuntu
cd /opt/quantlab/backups/filter-6a7984ba-9109c653-03
test ! -e deployed.json
grep -q '"event": "recovered"' events.log
sha256sum *.dump *.bin events.log
sha256sum /opt/quantlab/backups/core-web-d6fe46c-926455a-02/deployed.json
stat -c '%n %d/%i' . /opt/quantlab/.stage-filter-6a7984ba-9109c653-03 /var/www/quantlab/releases/filter-6a7984ba-9109c653-03
image=sha256:f51ef2d1f65ca79c1226b226a86cc91768d1782dafbd825cb9478bd173f2f8b5
test "$(docker inspect quantlab-production-postgresql-1 --format '{{.Image}}')" = "$image"
uid=$(docker run --pull=never --rm -d --name ql-filter-04-restore-diagnosis --network none --memory=512m --cpus=1 --tmpfs /var/lib/postgresql/data:rw,nosuid,nodev,size=310m -e POSTGRES_USER=quantlab -e POSTGRES_HOST_AUTH_METHOD=trust "$image" postgres -c listen_addresses=127.0.0.1 -c shared_buffers=24MB -c compute_query_id=on -c shared_preload_libraries=monitor)
test "${#uid}" = 64
trap 'docker stop "$uid" >/dev/null' EXIT
test "$(docker inspect "$uid" --format '{{.HostConfig.NetworkMode}} {{.Image}} {{.Name}}')" = "none $image /ql-filter-04-restore-diagnosis"
echo "$uid isolated"
for k in {1..75}; do
 if docker exec "$uid" pg_isready -q -h 127.0.0.1 -U quantlab; then break; fi
 sleep .5
done
db=quantlab_market_data
docker exec "$uid" createdb -U quantlab "$db"
docker exec -i "$uid" pg_restore --exit-on-error --no-owner --no-privileges --no-tablespaces -U quantlab -d "$db" < "$db.dump"
for table in market_ingest.daily_revision_row bao_history_v1.observation; do
 docker exec -i "$uid" psql -Xq -U quantlab -v ON_ERROR_STOP=1 -d "$db" -c "copy $table from stdin (format binary)" < "$table.bin"
done
docker exec -i "$uid" psql -XAt -U quantlab -v ON_ERROR_STOP=1 -d "$db" <<'SQL'
show shared_preload_libraries;
select (select count(*) from market_ingest.daily_revision),(select count(*) from market_ingest.stock_suspension),(select count(*) from market_ingest.daily_revision_row where revision_id=5515),(select fingerprint from market_ingest.daily_revision where id=5515);
select symbol,count(distinct trade_date) from bao_history_v1.latest where symbol in ('sh.000300','sh.000001') and trade_date between '2025-09-25' and '2026-12-11' group by 1;
SQL
function copy_public_market_sample(){
 local tbl="$1" pred="$2"
 docker exec -e PGOPTIONS='-c default_transaction_read_only=on -c statement_timeout=8000' quantlab-production-postgresql-1 psql -Xq -U quantlab -d "$db" -v ON_ERROR_STOP=1 -c "copy (select * from $tbl where $pred) to stdout (format binary)" |docker exec -i "$uid" psql -Xq -U quantlab -d "$db" -v ON_ERROR_STOP=1 -c "copy $tbl from stdin (format binary)"
}
copy_public_market_sample public.trading_calendar "trade_date between '2025-09-25' and '2026-12-30'"
copy_public_market_sample market_ingest.daily_price "source='daoshare' and dataset='daily' and ts_code='688005.SH' and trade_date between '2026-01-13' and '2026-01-19'"
copy_public_market_sample public.market_bar "stock_code='688005' and period='day' and trade_date between '2025-12-11' and '2026-12-25'"
copy_public_market_sample market_ingest.daily_revision "id=31499"
copy_public_market_sample market_ingest.daily_revision_row "revision_id in (5513,5514,31499)"
echo "isolated coverage before"
docker exec -i "$uid" psql -XAt -U quantlab -v ON_ERROR_STOP=1 -d "$db" <<'SQL'
with days as (
 select trade_date from trading_calendar where is_open and trade_date<='2026-12-25' order by trade_date desc limit 253
), matched as (
 select h.trade_date,h.id,(h.bar->>3)::numeric price
 from bao_history_v1.latest h join trading_calendar d using(trade_date)
 where h.symbol='sh.688005' and not h.is_index and h.verdict='HALT_MATCH' and h.gap and h.trading=false
 and d.is_open and h.trade_date between '2026-01-14' and '2026-01-16'
 and h.evidence->>'source'='baostock' and h.evidence->>'adjustflag'='3'
 and h.evidence#>>'{reference,suspend_d,suspend_type}'='S'
 and coalesce(h.evidence#>>'{reference,suspend_d,suspend_timing}','')=''
 and (h.evidence#>>'{reference,revision_ids,suspend_d}')::bigint=(
 select case when not withdrawn then id end from market_ingest.daily_revision
 where source='daoshare' and dataset='suspend_d' and trade_date=h.trade_date and visible_at<=now()
 order by visible_at desc,id desc limit 1)
 and (h.evidence->>'previous_close')::numeric=(h.bar->>3)::numeric
 and not exists(select 1 from market_bar b where b.stock_code='688005' and b.period='day' and b.trade_date=h.trade_date)
 and not exists(select 1 from market_bar b where b.stock_code='688005' and b.period='day'
 and b.trade_date=(select max(trade_date) from trading_calendar where is_open and trade_date<h.trade_date)
 and b.close_price is distinct from (h.bar->>3)::numeric)
 and (h.trade_date<>'2026-01-15' or (jsonb_array_length(h.evidence->'source_events')=2 and h.evidence->>'original_classification'='CONFLICT' and h.evidence ? 'notice'))
), total as (
 select d.trade_date,b.close_price,b.volume,h.price from days d left join market_bar b on b.trade_date=d.trade_date and b.period='day' and b.stock_code='688005'
 left join matched h on h.trade_date=d.trade_date
)
select count(*),count(close_price),count(*)filter(where close_price is null and price=37.35),count(*) filter(where close_price is null and price is null),count(*)filter(where trade_date='2026-01-19' and close_price=33.18 and volume>0) from total;
SQL
/opt/quantlab/market-data-venv/bin/python -B - <<'PY' |sed '1,/^STARTCOPY$/d' |docker exec -i "$uid" psql -X -U quantlab -v ON_ERROR_STOP=1 -d "$db" -c "copy bao_history_v1.observation (symbol,trade_date,is_index,gap,verdict,trading,is_st,bar,evidence,digest) from stdin (format csv)"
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
digests4=['f2a28c37c6c516e514695e6ae3a494b73c4e8246a56997e591d6963de4131d05','645706b2508adea45a3b8cdc727fb8cbce0a7ac03808b39647b21788581e2b32','b8add0e365e2fb6422eb1ad9f15484f0e4e4e482166a7d4d4c9aa4e2fe2d909f']
sample4="""with days as (
 select trade_date from trading_calendar where is_open and trade_date<='2026-12-25' order by trade_date desc limit 253
), matched as (
 select h.trade_date,h.id,(h.bar->>3)::numeric price
 from bao_history_v1.latest h join trading_calendar d using(trade_date)
 where h.symbol='sh.688005' and not h.is_index and h.verdict='HALT_MATCH' and h.gap and h.trading=false
 and d.is_open and h.trade_date between '2026-01-14' and '2026-01-16'
 and h.evidence->>'source'='baostock' and h.evidence->>'adjustflag'='3'
 and h.evidence#>>'{reference,suspend_d,suspend_type}'='S'
 and coalesce(h.evidence#>>'{reference,suspend_d,suspend_timing}','')=''
 and (h.evidence#>>'{reference,revision_ids,suspend_d}')::bigint=(
 select case when not withdrawn then id end from market_ingest.daily_revision
 where source='daoshare' and dataset='suspend_d' and trade_date=h.trade_date and visible_at<=now()
 order by visible_at desc,id desc limit 1)
 and (h.evidence->>'previous_close')::numeric=(h.bar->>3)::numeric
 and not exists(select 1 from market_bar b where b.stock_code='688005' and b.period='day' and b.trade_date=h.trade_date)
 and not exists(select 1 from market_bar b where b.stock_code='688005' and b.period='day'
 and b.trade_date=(select max(trade_date) from trading_calendar where is_open and trade_date<h.trade_date)
 and b.close_price is distinct from (h.bar->>3)::numeric)
 and (h.trade_date<>'2026-01-15' or (jsonb_array_length(h.evidence->'source_events')=2 and h.evidence->>'original_classification'='CONFLICT' and h.evidence ? 'notice'))
), total as (
 select d.trade_date,b.close_price,b.volume,h.price from days d left join market_bar b on b.trade_date=d.trade_date and b.period='day' and b.stock_code='688005'
 left join matched h on h.trade_date=d.trade_date
)
select count(*),count(close_price),count(*)filter(where close_price is null and price=37.35),count(*) filter(where close_price is null and price is null),count(*)filter(where trade_date='2026-01-19' and close_price=33.18 and volume>0) from total"""
def validate4(db,x,bars):
 rows=build_proposed_rows(db,x,bars)
 assert [r[-1] for r in rows]==digests4
 assert db.execute(sample4).fetchone()==(253,250,0,3,1)
 return rows
def processhalt():
 x.guard()
 with psycopg.connect(environment()['MARKET_SYNC_DSN']) as db:
  db.execute("SET TRANSACTION ISOLATION LEVEL SERIALIZABLE")
  db.execute("set local lock_timeout='3s'")
  db.execute("set local statement_timeout='12s'")
  assert db.execute("select current_database()").fetchone()[0]==mkt
  for lock in [734819210,734819228]:
   assert db.execute("select pg_try_advisory_xact_lock(%s)",(lock,)).fetchone()[0]
  rows=validate4(db,x,bars)
  with db.cursor().copy("""COPY bao_history_v1.observation
   (symbol,trade_date,is_index,gap,verdict,trading,is_st,bar,evidence,digest) FROM STDIN""") as cp:
   for row in rows:cp.write_row(row)
  result=db.execute(sample4).fetchone()
  assert result==(253,250,3,0,1),result
  observations=db.execute("select id,trade_date::text,digest from bao_history_v1.latest where symbol='sh.688005' and trade_date between '2026-01-14' and '2026-01-16' order by trade_date").fetchall()
  assert [row[2] for row in observations]==digests4
 assert query(mkt,sample4)=='253|250|3|0|1'
 note('suspension-verified',revision=31499,window=result,halt='HALT_MATCH',prior='37.35',resumed='33.18',observations=observations)

socket.setdefaulttimeout(15)
assert bs.login().error_code=='0'
try:bars=x.fetch(bs,'sh.688005',dt.date(2026,1,13),dt.date(2026,1,19))
finally:bs.logout()
with psycopg.connect(dsn) as db:
 db.execute('SET TRANSACTION ISOLATION LEVEL REPEATABLE READ, READ ONLY')
 db.execute("SET LOCAL statement_timeout='10s'")
 assert db.execute('select current_database()').fetchone()[0]=='quantlab_market_data'
 records=validate4(db,x,bars)
 assert len(records)==3
 assert db.execute('show transaction_read_only').fetchone()[0]=='on'
 import csv,json
 out=csv.writer(sys.stdout,lineterminator='\n')
 print('STARTCOPY')
 for r in records:out.writerow([*r[:7],json.dumps(r[7].obj),json.dumps(r[8].obj),r[9]])
PY
echo "isolated coverage after"
r=$(docker exec -i "$uid" psql -XAt -U quantlab -v ON_ERROR_STOP=1 -d "$db" <<'SQL'
with days as (
 select trade_date from trading_calendar where is_open and trade_date<='2026-12-25' order by trade_date desc limit 253
), matched as (
 select h.trade_date,h.id,(h.bar->>3)::numeric price
 from bao_history_v1.latest h join trading_calendar d using(trade_date)
 where h.symbol='sh.688005' and not h.is_index and h.verdict='HALT_MATCH' and h.gap and h.trading=false
 and d.is_open and h.trade_date between '2026-01-14' and '2026-01-16'
 and h.evidence->>'source'='baostock' and h.evidence->>'adjustflag'='3'
 and h.evidence#>>'{reference,suspend_d,suspend_type}'='S'
 and coalesce(h.evidence#>>'{reference,suspend_d,suspend_timing}','')=''
 and (h.evidence#>>'{reference,revision_ids,suspend_d}')::bigint=(
 select case when not withdrawn then id end from market_ingest.daily_revision
 where source='daoshare' and dataset='suspend_d' and trade_date=h.trade_date and visible_at<=now()
 order by visible_at desc,id desc limit 1)
 and (h.evidence->>'previous_close')::numeric=(h.bar->>3)::numeric
 and not exists(select 1 from market_bar b where b.stock_code='688005' and b.period='day' and b.trade_date=h.trade_date)
 and not exists(select 1 from market_bar b where b.stock_code='688005' and b.period='day'
 and b.trade_date=(select max(trade_date) from trading_calendar where is_open and trade_date<h.trade_date)
 and b.close_price is distinct from (h.bar->>3)::numeric)
 and (h.trade_date<>'2026-01-15' or (jsonb_array_length(h.evidence->'source_events')=2 and h.evidence->>'original_classification'='CONFLICT' and h.evidence ? 'notice'))
), total as (
 select d.trade_date,b.close_price,b.volume,h.price from days d left join market_bar b on b.trade_date=d.trade_date and b.period='day' and b.stock_code='688005'
 left join matched h on h.trade_date=d.trade_date
)
select count(*),count(close_price),count(*)filter(where close_price is null and price=37.35),count(*) filter(where close_price is null and price is null),count(*)filter(where trade_date='2026-01-19' and close_price=33.18 and volume>0) from total;
SQL
)
echo "$r"
test "$r" = '253|250|3|0|1'

docker stop "$uid"
trap - EXIT
for k in {1..25}; do
 if ! docker container inspect "$uid" >/dev/null 2>&1; then echo 'diagnostic container removed'; break; fi
 sleep .5
done
date -Is
