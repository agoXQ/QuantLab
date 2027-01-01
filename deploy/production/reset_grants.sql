-- psql variable runtime must be a dedicated existing nonowner User service role.
-- Keep service-specific app_user grants outside this reset-only grant set.
REVOKE ALL ON auth_reset_policy, auth_reset_link, auth_reset_limit, auth_reset_audit FROM :"runtime";
GRANT SELECT, UPDATE(lock_marker) ON auth_reset_policy TO :"runtime";
GRANT SELECT, INSERT, UPDATE ON auth_reset_link, auth_reset_limit TO :"runtime";
GRANT INSERT ON auth_reset_audit TO :"runtime";
GRANT USAGE ON SEQUENCE auth_reset_audit_event_id_seq TO :"runtime";
