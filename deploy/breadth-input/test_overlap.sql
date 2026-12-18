-- Append to bootstrap.sql and guard.sql in a fresh disposable stage.
do $$begin if current_database()<>'breadth_stage' then raise exception 'not stage'; end if;end$$;
insert into seal values(true,:'digest');
insert into daily_revision(source,dataset,trade_date,field_version,visible_at,row_count,fingerprint)
 values('daoshare','adj_factor','20261211',1,now(),2,'fixture');
insert into daily_revision_row values(1,1,'A','{"adj_factor":1}'),(1,2,'B','{"adj_factor":2}');
insert into market_ingest.daily_revision(source,dataset,trade_date,field_version,visible_at,row_count,fingerprint)
 values('daoshare','adj_factor','20261211',1,now(),2,'other');
insert into market_ingest.daily_revision_row select id,x.n,x.c,x.p::jsonb from market_ingest.daily_revision
cross join (values (1,'B','{"adj_factor":2.0}'),(2,'A','{"adj_factor":1.000}')) x(n,c,p);
do $$begin
 update market_ingest.daily_revision set field_version=2;
 if breadth_feed.conflict()='' then raise exception 'version accepted';end if;
 update market_ingest.daily_revision set field_version=1;
 update market_ingest.daily_revision set dataset='stock_basic';
 if breadth_feed.conflict()='' then raise exception 'unrelated conflict lost';end if;
 update market_ingest.daily_revision set dataset='adj_factor';
 if breadth_feed.conflict()<>'' then raise exception 'equal rows rejected';end if;
 if (select count(*) from breadth_feed.daily_revision where dataset='adj_factor')<>1 then raise exception 'version drift';end if;
 update market_ingest.daily_revision_row set payload='{"adj_factor":1.00000000000000001}' where object_code='A';
 if breadth_feed.conflict()='' then raise exception 'precision loss';end if;
 update market_ingest.daily_revision_row set payload='{"adj_factor":2}',object_code='B' where object_code='A';
 if breadth_feed.conflict()='' then raise exception 'duplicate accepted';end if;
 update market_ingest.daily_revision_row set payload='{}',object_code='A' where ordinal=2;
 if breadth_feed.conflict()='' then raise exception 'null accepted';end if;
 update market_ingest.daily_revision_row set payload='{"adj_factor":1}' where ordinal=2;
 update market_ingest.daily_revision set withdrawn=true;
 if breadth_feed.conflict()='' then raise exception 'withdrawn accepted';end if;
 update market_ingest.daily_revision set withdrawn=false;
 delete from market_ingest.daily_revision_row where ordinal=2;
 if breadth_feed.conflict()='' then raise exception 'missing accepted';end if;
end$$;
rollback;
