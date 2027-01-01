-- Offline maintenance role, never the runtime API. Run daily in quantlab_user.
-- Repeat in bounded batches for larger installations. Protect unresolved events.
BEGIN;
WITH expired AS (SELECT target_id FROM auth_reset_link WHERE state='PENDING'
 AND expires_at<=clock_timestamp() LIMIT 1000 FOR UPDATE SKIP LOCKED)
UPDATE auth_reset_link SET state='EXPIRED',token_digest=null,closed_at=expires_at
 WHERE target_id IN (SELECT target_id FROM expired);
DELETE FROM auth_reset_link WHERE target_id IN (
 SELECT target_id FROM auth_reset_link WHERE closed_at < now()-interval '90 days'
 LIMIT 1000 FOR UPDATE SKIP LOCKED);
DELETE FROM auth_reset_limit WHERE bucket IN (
 SELECT bucket FROM auth_reset_limit WHERE NOT EXISTS (
 SELECT FROM unnest(stamps) stamp WHERE stamp>now()-interval '10 minutes')
 LIMIT 1000 FOR UPDATE SKIP LOCKED);
WITH resolved AS (
 SELECT request_id FROM auth_reset_audit GROUP BY request_id
 HAVING bool_or(result<>'START') AND max(at)<now()-interval '90 days' LIMIT 1000)
DELETE FROM auth_reset_audit WHERE request_id IN (SELECT request_id FROM resolved);
COMMIT;
