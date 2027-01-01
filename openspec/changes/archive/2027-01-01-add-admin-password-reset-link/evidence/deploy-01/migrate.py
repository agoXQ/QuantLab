def migrate(ddl,grants,pw,container):
    role='ql_user_reset_runtime'
    require(sha(ddl)== 'd965d5543f20a3415927339580f28044875277be08234c258b7f4d560e6b1dd7' and sha(grants)=='f7992142fbc9ed3b2f6f651ba6ebaf7aa8a21ffc29c8399c4378051ca673bcfe','sql digest')
    s="""BEGIN;
SET LOCAL lock_timeout='3s';
SET LOCAL statement_timeout='12s';
SET LOCAL log_statement='none';
SET LOCAL log_min_duration_statement=-1;
SET LOCAL log_min_error_statement='panic';
SET LOCAL log_parameter_max_length=0;
SET LOCAL log_parameter_max_length_on_error=0;
CREATE ROLE ql_user_reset_runtime LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
ALTER ROLE ql_user_reset_runtime SET log_parameter_max_length=0;
ALTER ROLE ql_user_reset_runtime SET log_parameter_max_length_on_error=0;
ALTER ROLE ql_user_reset_runtime SET log_min_error_statement='panic';
ALTER ROLE ql_user_reset_runtime SET log_min_duration_statement=-1;
ALTER ROLE ql_user_reset_runtime SET log_statement='none';
GRANT CONNECT ON DATABASE quantlab_user TO ql_user_reset_runtime;
GRANT USAGE ON SCHEMA public TO ql_user_reset_runtime;
GRANT SELECT, INSERT, UPDATE ON app_user TO ql_user_reset_runtime;
GRANT SELECT, INSERT, DELETE ON user_follow TO ql_user_reset_runtime;
GRANT USAGE ON SEQUENCE app_user_id_seq,user_follow_id_seq TO ql_user_reset_runtime;
"""
    s+=ddl.decode()+'\n'+grants.decode().replace(':"runtime"',role)+'\n'
    s+="""
DO $check$
BEGIN
 IF (SELECT count(*) FROM auth_reset_policy WHERE NOT enabled AND revision=0)<>1
 OR EXISTS(SELECT FROM app_user WHERE session_version<>0 OR eligibility_version<>0)
 OR EXISTS(SELECT FROM pg_class c, pg_roles r WHERE c.relnamespace='public'::regnamespace AND c.relname LIKE 'auth_reset_%' AND c.relkind='r' AND r.rolname IN ('sql_ro_user','sql_rw_user') AND has_any_column_privilege(r.oid,c.oid,'SELECT,INSERT,UPDATE'))
 OR has_table_privilege('ql_user_reset_runtime','auth_reset_audit','SELECT,UPDATE,DELETE')
 OR NOT has_table_privilege('ql_user_reset_runtime','auth_reset_audit','INSERT')
 OR has_column_privilege('ql_user_reset_runtime','auth_reset_policy','enabled','UPDATE')
 THEN RAISE EXCEPTION 'grant or readiness validation failed'; END IF;
END
$check$;
"""
    require(len(pw)==64 and all(c in '0123456789abcdef' for c in pw),'runtime key')
    s+="ALTER ROLE ql_user_reset_runtime PASSWORD '"+pw+"';\nCOMMIT;"
    sql(s,container)
    require(sql("BEGIN;SET LOCAL ROLE ql_user_reset_runtime;select not enabled from auth_reset_policy for share; select session_version from app_user limit 0;rollback;",container)=='t','role verification')

