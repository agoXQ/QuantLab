WITH original AS (
 SELECT * FROM jsonb_to_recordset(:'cohort'::jsonb) AS o(id bigint,rev bigint,digest text,day date,prior text,clean boolean)
), check_rows AS (
 SELECT o.*, a.revision, a.blocked, a.status, a.lease_until, s.digest AS current_digest,
 (SELECT count(*) FROM forward_daily d WHERE d.account_id=o.id AND d.day=o.day) AS ledger,
 (SELECT count(*) FROM forward_events e WHERE e.account_id=o.id AND e.day=o.day AND e.phase='close') AS closes,
 (SELECT md5(coalesce(string_agg(to_jsonb(d)::text,',' ORDER BY d.day),'')) FROM forward_daily d WHERE d.account_id=o.id AND d.day<o.day) AS current_prior
 FROM original o LEFT JOIN forward_accounts a ON a.id=o.id LEFT JOIN forward_snapshots s ON s.account_id=o.id
)
SELECT count(*) AS sample,
 count(*) FILTER(WHERE clean AND day='2026-12-31') AS valid_start,
 count(*) FILTER(WHERE blocked LIKE '%窗口行情 301698 %') AS still_301698,
 count(*) FILTER(WHERE blocked IS NOT NULL AND blocked NOT LIKE '%窗口行情 301698 %') AS other_block,
 count(*) FILTER(WHERE revision IS NULL OR current_digest IS DISTINCT FROM digest OR current_prior IS DISTINCT FROM prior) AS changed_or_missing,
 count(*) FILTER(WHERE clean AND revision=rev+1 AND current_digest=digest AND current_prior=prior AND blocked IS NULL AND lease_until IS NULL AND ledger=1 AND closes=1) AS recovered,
 count(*) FILTER(WHERE revision>rev+1 OR ledger<>closes OR ledger>1 OR closes>1) AS unexpected
FROM check_rows;
