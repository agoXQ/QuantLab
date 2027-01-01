import gzip,sys
from pathlib import Path
blocks=gzip.open(sys.argv[1],"rt").read().strip().split("\n===\n")
assert len(blocks)==12 and blocks.pop()=='0'
for b in blocks[-2:]:
 assert not any(int(x.split("\t")[-1]) for x in b.splitlines())
blocks.append(Path(sys.argv[2]).read_text().strip())
schema=["trading_calendar(trade_date date,is_open boolean)",
"market_ingest.session(trade_date date,is_open boolean,source text default 'daoshare')",
"market_ingest.forward_calendar(trade_date date,is_open boolean,source text default 'daoshare',exchange text default 'SSE')",
"market_ingest.batch(trade_date date,dataset text,status text,last_success_at timestamptz,source text default 'daoshare')",
"security(stock_code text,exchange text,listing_date date,delisting_date date,asset_type text default 'STOCK')",
"market_ingest.security_reference(ts_code text,list_date date,source text default 'daoshare',dataset text default 'stock_basic')",
"market_ingest.daily_revision(id bigint,trade_date date,visible_at timestamptz,withdrawn boolean,revision_scope text,source text default 'daoshare',dataset text default 'stock_basic')",
"market_ingest.daily_revision_row(object_code text,payload jsonb,revision_id bigint default 31513)",
"market_ingest.stock_suspension(trade_date date,ts_code text,suspend_type text,suspend_timing text,source text default 'daoshare')",
"raw_daily(day date,codes text,invalid int)","raw_bar(day date,codes text,invalid int)",
"cal(day date,id bigint,visible_at timestamptz,withdrawn boolean,scope text,opened boolean)"]
print("begin;create schema market_ingest;")
for b,d in zip(blocks,schema):
 t,cols=d.split('(')
 names=','.join(s.split()[0] for s in cols.split(',') if 'default' not in s)
 print('create table '+d+';')
 print('copy '+t+'('+names+') from stdin;')
 print(b)
 print(r'\.')
print("""insert into market_ingest.daily_revision select id,day,visible_at,withdrawn,scope,'daoshare','trade_cal' from cal;
insert into market_ingest.daily_revision_row select 'SSE',jsonb_build_object('is_open',opened),id from cal;
create index on market_ingest.daily_revision_row(revision_id);
create table data_version as select 'tushare-daily-raw-v1'::text version,now() created_at;
create table market_ingest.daily_price as select day trade_date,code ts_code,'daoshare'::text as source,'daily'::text as dataset,10 as open,11 high,9 low,10 as close,10 pre_close,10 vol,100 amount from raw_daily cross join lateral unnest(string_to_array(codes,',')) code;
create index on market_ingest.daily_price(ts_code,trade_date);
create index on market_ingest.daily_price(trade_date);
create table market_bar as select day trade_date,rtrim(code,'*') stock_code,'day'::text period,'tushare-daily-raw-v1'::text data_version,10 open_price,11 high_price,9 low_price,10 close_price,case when right(code,1)='*' then 0 else 1000 end volume,100000 amount,1 adj_factor from raw_bar cross join lateral unnest(string_to_array(codes,',')) code;
create index on market_bar(stock_code,trade_date);
create index on market_ingest.stock_suspension(ts_code,trade_date);
create index on market_ingest.batch(trade_date,dataset);
create table market_ingest.stock_price_limit as select source,trade_date,ts_code,11 up_limit,9 down_limit from market_ingest.daily_price where trade_date>='2026-12-28';
analyze market_bar; analyze market_ingest.daily_price; analyze market_ingest.stock_suspension; analyze market_ingest.batch;
select (select count(*) from market_bar) bars,count(*) daily,count(*) filter(where trade_date='2026-12-31') current_rows,count(*) filter(where ts_code='301698.SZ') ipo from market_ingest.daily_price;
select count(*) open_dates from trading_calendar where trade_date>='2025-11-24' and is_open;
commit;""")
