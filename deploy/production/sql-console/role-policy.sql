-- Apply only to the three newly created, dedicated console roles via psql -v role=...
-- Do not change cluster-wide logging. Check all extension and collection paths separately.
ALTER ROLE :"role" SET search_path = pg_catalog;
ALTER ROLE :"role" SET log_statement = 'none';
ALTER ROLE :"role" SET log_min_duration_statement = -1;
ALTER ROLE :"role" SET log_min_duration_sample = -1;
ALTER ROLE :"role" SET log_parameter_max_length = 0;
ALTER ROLE :"role" SET log_parameter_max_length_on_error = 0;
ALTER ROLE :"role" SET log_min_error_statement = 'panic';
ALTER ROLE :"role" SET log_min_messages = 'fatal';
ALTER ROLE :"role" SET log_error_verbosity = 'terse';
