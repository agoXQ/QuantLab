#!/bin/bash
set -euo pipefail
# Only the disposable, local Test fixture with the seeded e2e schema.
docker exec ql-test-daily createdb -U postgres -T e2e identity_test
fixture_sql() { docker exec -i ql-test-daily psql -X -U postgres -d identity_test -v ON_ERROR_STOP=1 -Atq "$@"; }
fixture_sql <<'SQL'
INSERT INTO saved_formula(owner_id,name,rule_type,expression,created_at,updated_at,formula_profile,visibility)
VALUES(742,'valid','stock_select','LONGCROSS(C,O,2)',now(),now(),'quantlab_v1',2),
      (742,'invalid','stock_select','REFX(C,1)',now(),now(),'',1);
WITH s AS (INSERT INTO strategy(author_id,title,status,visibility,published_at) VALUES(742,'fixture','PUBLISHED','PUBLIC',now()) RETURNING id)
INSERT INTO strategy_version(strategy_id,version_no,formula_text,formula_profile,buy_rule,sell_rule,ranking_rule)
SELECT id,'v1','C>O','quantlab_v1','C>0','C<O','C' FROM s;
UPDATE strategy SET current_version_id=(SELECT id FROM strategy_version WHERE strategy_id=strategy.id) WHERE author_id=742;
CREATE VIEW identity_rows AS
 SELECT 'f' kind,id,to_jsonb(f)-'formula_profile' data FROM saved_formula f WHERE owner_id=742
 UNION ALL SELECT 's',id,to_jsonb(s) FROM strategy s WHERE author_id=742
 UNION ALL SELECT 'v',v.id,to_jsonb(v)-'formula_profile' FROM strategy_version v JOIN strategy s ON s.id=v.strategy_id WHERE s.author_id=742;
CREATE TABLE baseline AS SELECT * FROM identity_rows;
SQL
export QUANTLAB_PROFILE_MIGRATION_DSN='postgres://postgres@127.0.0.1:60875/identity_test?sslmode=disable'
for pass in 1 2; do
 for entity in saved_formula strategy_version;do ./new/bin/migrate -entity "$entity" -apply -batch-size 1;done
 counts=$(fixture_sql <<'SQL'
SELECT (SELECT count(*) FROM baseline),
(SELECT count(*) FROM baseline b FULL JOIN identity_rows r USING(kind,id) WHERE b.data IS DISTINCT FROM r.data),
(SELECT count(*) FROM saved_formula WHERE owner_id=742 AND formula_profile='tdx_daily_v1'),
(SELECT count(*) FROM strategy_version v JOIN strategy s ON s.id=v.strategy_id WHERE s.author_id=742 AND v.formula_profile='tdx_daily_v1'),
(SELECT count(*) FROM saved_formula_revision r JOIN saved_formula f ON f.id=r.formula_id WHERE f.owner_id=742),
(SELECT count(*) FROM formula_profile_migration m JOIN saved_formula f ON m.entity='saved_formula' AND m.source_id=f.id WHERE owner_id=742 AND name='invalid' AND validation_error<>'');
SQL
)
 echo "pass=$pass rows|changed|formulas|versions|revisions|invalid=$counts"
 test "$counts" = '4|0|2|1|4|1'
done
