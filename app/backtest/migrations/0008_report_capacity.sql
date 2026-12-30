-- Keep the existing six-place projection. These are ratios, not cash.
-- Widen only the original typmod. Do not narrow customized installations
-- or take an ALTER lock again on every bootstrap.
DO $report_capacity$
DECLARE
    metric text;
BEGIN
    FOREACH metric IN ARRAY ARRAY['total_return', 'annual_return'] LOOP
        IF EXISTS (
            SELECT 1 FROM pg_attribute
            WHERE attrelid = 'backtest_report'::regclass
              AND attname = metric AND NOT attisdropped
              AND format_type(atttypid, atttypmod) = 'numeric(10,6)'
        ) THEN
            EXECUTE format('ALTER TABLE backtest_report ALTER COLUMN %I TYPE numeric(30,6)', metric);
        END IF;
    END LOOP;
END
$report_capacity$;
