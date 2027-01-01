-- Only run against the disposable offline market copy. No permanent tables.
begin;
with actual as(select trade_date,count(*) n from bars group by 1) select count(*),min(trade_date),max(trade_date),sum(a.n),sum(c.n),count(*)filter(where a.n is distinct from c.n or cal.trade_date is null or a.n is null) from counts c full join actual a using(trade_date) full join cal using(trade_date);
select count(distinct stock_code),count(*)filter(where low_price<=0 or high_price<greatest(close_price,open_price) or low_price>least(close_price,open_price) or volume<0 or amount<0) from bars;
set work_mem='96MB'; create temp table gaps as with ord as materialized(select trade_date,row_number()over(order by trade_date) k from cal), spans as(select stock_code,k,lag(k) over(partition by stock_code order by trade_date) prev from bars join ord using(trade_date)), holes as(select stock_code,generate_series(prev+1,k-1) k from spans where k>prev+1) select stock_code,trade_date from holes join ord using(k);
select extract(year from g.trade_date),count(*),count(*)filter(where h.code is not null) from gaps g left join (select distinct trade_date,left(symbol,6) code from halts where kind='S' and coalesce(timing,'')='') h on g.trade_date=h.trade_date and g.stock_code=h.code group by 1 order by 1;
select count(*) as gaps, count(distinct stock_code) as affected_codes from gaps;
select exchange, count(*), count(distinct stock_code)
from gaps join stocks using(stock_code) group by 1;
rollback;
