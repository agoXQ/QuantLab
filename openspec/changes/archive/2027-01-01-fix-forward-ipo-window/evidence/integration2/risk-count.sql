begin read only;
set local statement_timeout='5s';
with waits as (
 select a.phase, a.revision,a.due, a.checkpoint, a.blocked, convert_from(b.payload,'UTF8')::jsonb as snap
 from forward_accounts a join forward_snapshots b on b.account_id=a.id
 where a.blocked like '%窗口行情 301698 %'
), flags as (
 select (snap#>>'{Config,lookback_bars}')::int as width,snap ? 'Plan' as planned,phase,due,revision,
 exists(select 1 from (values ('301698'),('920316'),('688766')) c(code)
 where (checkpoint #> '{Port,Positions}') ? c.code
 or exists (select from jsonb_array_elements(coalesce(nullif(checkpoint->'Pending','null'::jsonb),'[]'::jsonb)) p where p->>'stock_code'=c.code)
 or exists (select from jsonb_array_elements_text(coalesce(nullif(snap#>'{Plan,References}','null'::jsonb),'[]'::jsonb)) r where r like 'equity:'||c.code||'.%')) as protected
 from waits
)
select width,planned,count(*) as waiting,count(*) filter(where phase='close' and due<=now()) as due_close,
 count(*) filter(where revision>0) as history_count,count(*) filter(where protected) as overlaps
from flags group by width,planned order by 1,2;
rollback;
