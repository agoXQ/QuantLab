set -euo pipefail
c=ql-pgdiag-20261226-2317
docker run --pull never --rm --network none --memory 4g --memory-swap 4g --shm-size 1g --cpus 4 -d --name "$c" -e POSTGRES_DB=quotes -e POSTGRES_HOST_AUTH_METHOD=trust postgres:16 -c listen_addresses='' -c shared_buffers=512MB -c work_mem=32MB > container-id
for n in {1..45}; do
  if docker exec "$c" sh -c 'test "$(cat /proc/1/comm)" = postgres && pg_isready -U postgres -d quotes -q' ;then break;fi
  sleep 1
done
docker exec -i "$c" psql -X -v ON_ERROR_STOP=1 -U postgres -d quotes <schema-source.sql >seed.log 2>&1
docker exec -i "$c" psql -XAt -v ON_ERROR_STOP=1 -U postgres -d quotes -c "SELECT version();show work_mem;show shared_buffers;show transaction_read_only;SELECT attname,correlation FROM pg_stats WHERE tablename='market_bar' AND attname IN ('trade_date','stock_code');" >>seed.log
tail -12 seed.log
