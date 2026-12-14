insert into breadth.issuance_evidence select * from breadth_input.evidence;
do $$begin
 if (select count(*) from roster)<>398 or (select count(*) from daily_price where dataset='daily')<>2178866
 or (select count(*) from sector_member)<>1018263 or (select count(*) from evidence)<>10 then
 raise exception 'incomplete bundle'; end if;
end$$;
insert into seal values(true,:'digest');
do $$declare reason text; begin reason:=breadth_feed.conflict(); if reason<>'' then raise exception 'shared observation conflict %', reason; end if; end$$;
commit;
