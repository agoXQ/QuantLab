-- Run as a dedicated non-login, non-superuser owner with SELECT only.
-- Include inside the caller's transaction, setting psql variable runner.
create or replace function breadth_feed.revision_rows(logical_id bigint)
returns table(revision_id bigint, ordinal integer, object_code text, payload jsonb)
language plpgsql stable strict security definer set search_path=pg_catalog as $$
begin
 if logical_id <= 0 then return; end if;
 if logical_id >= 1000000000000 and exists(
    select from breadth_input.daily_revision_row h where h.revision_id=logical_id
 ) then raise exception 'revision namespace collision'; end if;
 if not exists(select from breadth_feed.daily_revision h
               where h.id=logical_id and not h.withdrawn) then return; end if;
 if logical_id < 1000000000000 then
   return query select logical_id,h.ordinal,h.object_code,h.payload
      from breadth_input.daily_revision_row h where h.revision_id=logical_id;
 else
   return query select logical_id,m.ordinal,m.object_code,m.payload
      from market_ingest.daily_revision_row m where m.revision_id=logical_id-1000000000000;
 end if;
end $$;
revoke all on function breadth_feed.revision_rows(bigint) from public;
grant execute on function breadth_feed.revision_rows(bigint) to :"runner";
