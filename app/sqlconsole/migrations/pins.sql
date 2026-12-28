-- Export schema | table | structureVersion using psql -XAtq. No business rows.
SELECT n.nspname AS schema_name, c.relname AS table_name,
 encode(sha256(convert_to(jsonb_build_array(
  c.oid,c.relowner,c.relkind,c.relispartition,c.relrowsecurity,c.relhasrules,c.relhastriggers,
  (SELECT jsonb_agg(jsonb_build_array(a.attnum,a.attname,a.atttypid,a.atttypmod,a.attnotnull,
    a.attcollation,a.attidentity,a.attgenerated,a.attisdropped,d.adbin::text) ORDER BY a.attnum)
   FROM pg_catalog.pg_attribute a LEFT JOIN pg_catalog.pg_attrdef d
    ON d.adrelid=a.attrelid AND d.adnum=a.attnum WHERE a.attrelid=c.oid AND a.attnum>0),
  (SELECT jsonb_agg(jsonb_build_array(k.oid,k.contype,k.conkey,k.condeferrable,k.convalidated)
    ORDER BY k.oid) FROM pg_catalog.pg_constraint k WHERE k.conrelid=c.oid),
  (SELECT jsonb_agg(jsonb_build_array(i.indexrelid,i.indisunique,i.indisvalid,i.indkey::text,
     i.indclass::text,i.indexprs::text,i.indpred::text) ORDER BY i.indexrelid)
   FROM pg_catalog.pg_index i WHERE i.indrelid=c.oid)
 )::text,'UTF8')),'hex') AS structure_version
 FROM pg_catalog.pg_class c JOIN pg_catalog.pg_namespace n ON n.oid=c.relnamespace
 WHERE c.relkind='r' AND n.nspname NOT IN ('pg_catalog','information_schema','ql_console')
 AND n.nspname !~ '^pg_'
