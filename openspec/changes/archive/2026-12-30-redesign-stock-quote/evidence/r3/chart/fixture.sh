set -e
umask 077
d=/private/tmp/qlq-r3-chart
cd /private/tmp/qlq-redesign-be-cc63a9fc44-test-01
test ! -e .git
cid=8f75cf3d76923cafd618e3841c0938952a258e924d0449ee435824c62b8c56fe
test "$(docker inspect --format '{{.Id}} {{.State.Running}}' qlq-1229-r3-pg)" = "$cid true"
echo "Verified qlq-1229-r3-pg $cid"
docker exec "$cid" createdb -U postgres breadth_test
marker=$(docker exec "$cid" psql -X -At -U postgres -d breadth_test -c "select current_database(),count(*) from pg_tables where schemaname in ('market_ingest','public')")
echo "$marker"
test "$marker" = 'breadth_test|0'
docker exec -i "$cid" psql -X -U postgres -v ON_ERROR_STOP=1 -d breadth_test < app/market/infrastructure/postgres/market_ingest/schema.sql >"$d/schema.log" 2>&1
docker exec -i "$cid" psql -X -U postgres -v ON_ERROR_STOP=1 -d breadth_test < app/gateway/interfaces/handler/testdata/chart_window.sql >"$d/fixture.log" 2>&1
tail -14 "$d/fixture.log"
