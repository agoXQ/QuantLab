BEGIN READ ONLY;
SET LOCAL search_path = pg_catalog;
WITH obj AS (
 SELECT c.oid, n.nspname, c.relname, c.relkind, 
   c.relkind='r' AND NOT c.relrowsecurity AND NOT c.relispartition AND NOT c.relhasrules AND c.relpersistence='p' AS base_ok,
   c.relhastriggers AS triggers,
   EXISTS(SELECT FROM pg_inherits WHERE inhparent=c.oid OR inhrelid=c.oid) AS inherits,
   EXISTS(SELECT FROM pg_constraint WHERE conrelid=c.oid AND contype NOT IN ('p','u','n')) AS other_constraint,
   EXISTS(SELECT FROM pg_index i JOIN pg_class ic ON ic.oid=i.indexrelid JOIN pg_am am ON am.oid=ic.relam
     WHERE i.indrelid=c.oid AND (i.indexprs IS NOT NULL OR i.indpred IS NOT NULL OR am.amname!='btree'
     OR EXISTS (SELECT FROM pg_opclass oc WHERE oc.oid=ANY(i.indclass) AND oc.opcnamespace<>11))) AS special_index,
   (SELECT p.conkey FROM pg_constraint p WHERE p.contype='p' AND p.conrelid=c.oid AND NOT p.condeferrable) AS pk
 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
 WHERE c.relkind IN ('r','p') AND NOT c.relispartition
 AND n.nspname NOT IN ('information_schema','timescaledb_information','timescaledb_experimental','timescaledb') AND n.nspname !~ '^(pg_|_timescaledb_)'
 AND NOT EXISTS(SELECT FROM pg_depend e WHERE e.classid='pg_class'::regclass AND e.objid=c.oid AND e.deptype='e')
), fields AS (
 SELECT o.oid, a.attnum, a.attidentity AS identity_kind, a.atthasdef, t.typname IN ('float4','float8') AS fl,
   a.attname ~ '^[a-z_][a-z0-9_]{0,62}$' AND a.attname !~ '^pg_|password|passwd|credential|token|secret|api_key|private_key|audit|permission|account|app_user|ql_console|information_schema|auth|session|user_role' AND a.attgenerated=''
   AND t.typnamespace=11 AND t.typtype='b'
   AND (a.attcollation=0 OR EXISTS (SELECT FROM pg_collation col WHERE col.oid=a.attcollation AND col.collnamespace=11 AND col.collisdeterministic))
   AND t.typname IN ('int2','int4','int8','numeric','text','varchar','bool','date','timestamp','timestamptz','uuid','float4','float8') AS visible,
   a.attidentity<>'' OR (a.atthasdef AND EXISTS (SELECT FROM pg_attrdef d JOIN pg_depend dep ON dep.objid=d.oid AND dep.classid='pg_attrdef'::regclass
 JOIN pg_class seq ON seq.oid=dep.refobjid AND dep.refclassid='pg_class'::regclass
 JOIN pg_depend owned ON owned.classid='pg_class'::regclass AND owned.objid=seq.oid
 WHERE d.adrelid=a.attrelid AND d.adnum=a.attnum AND seq.relkind='S' AND owned.deptype='a'
 AND owned.refclassid='pg_class'::regclass AND owned.refobjid=a.attrelid AND owned.refobjsubid=a.attnum)) AS seq
 FROM obj o JOIN pg_attribute a ON a.attrelid=o.oid JOIN pg_type t ON t.oid=a.atttypid WHERE a.attnum>0 AND NOT a.attisdropped
)
SELECT current_database(),o.nspname,o.relname,o.relkind,
 (o.base_ok AND o.nspname ~ '^[a-z_][a-z0-9_]{0,62}$' AND o.relname ~ '^[a-z_][a-z0-9_]{0,62}$' AND o.nspname !~ '^pg_|password|passwd|credential|token|secret|api_key|private_key|audit|permission|account|app_user|ql_console|information_schema|auth|session|user_role' AND o.relname !~ '^pg_|password|passwd|credential|token|secret|api_key|private_key|audit|permission|account|app_user|ql_console|information_schema|auth|session|user_role')::int,
 (o.pk IS NOT NULL)::int, o.triggers::int,o.inherits::int,o.other_constraint::int,o.special_index::int,
 count(*),count(*) FILTER(WHERE f.visible),count(*) FILTER(WHERE f.atthasdef AND NOT f.seq),count(*) FILTER(WHERE f.fl),count(*) FILTER(WHERE f.seq AND NOT(f.attnum=ANY(o.pk))),count(*) FILTER (WHERE f.identity_kind<>'a'),count(*) FILTER (WHERE NOT(f.attnum=ANY(o.pk)) AND NOT f.seq)
 FROM obj o JOIN fields f ON f.oid=o.oid
 GROUP BY o.oid,o.nspname,o.relname,o.relkind,o.base_ok,o.pk,o.triggers,o.inherits,o.other_constraint,o.special_index
 ORDER BY 2,3;
ROLLBACK;
