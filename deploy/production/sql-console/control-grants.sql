-- Run on ql_console_control after migrations/control.sql.
BEGIN;
GRANT USAGE ON SCHEMA ql_console TO sql_ctl;
GRANT SELECT, INSERT ON ALL TABLES IN SCHEMA ql_console TO sql_ctl;
GRANT UPDATE ON ql_console.workspace, ql_console.intent TO sql_ctl;
GRANT USAGE ON ALL SEQUENCES IN SCHEMA ql_console TO sql_ctl;
COMMIT;
