#!/bin/bash
set -euo pipefail
umask 077
test "$PG4" = ql-bt-prodcheck-g2-20261228
export POSTGRES_PASSWORD="$(python3 -B -c 'import secrets;print(secrets.token_hex(20))')"
docker run -d --name "$PG4" --pull=never --cpus=4 --memory=4g --memory-swap=4g --shm-size=768m -p 127.0.0.1::5432 -e POSTGRES_USER=press -e POSTGRES_PASSWORD postgres:16 -c shared_buffers=512MB -c work_mem=32MB > container.id
port=$(docker port "$PG4" 5432 |cut -d: -f2)
printf '%s' "postgres://press:$POSTGRES_PASSWORD@127.0.0.1:$port" >"$X/pg"
until docker exec "$PG4" pg_isready -h 127.0.0.1 -U press -q;do sleep 1;done
docker exec "$PG4" df -h /var/lib/postgresql/data
docker exec "$PG4" psql -X -U press -Atc "select version();show shared_buffers;show work_mem;"
docker exec "$PG4" createdb -U press quotes
docker exec "$PG4" sh -c 'cat /sys/fs/cgroup/{cpu.max,memory.max}' 2>/dev/null || docker exec "$PG4" cat /sys/fs/cgroup/cpu.max /sys/fs/cgroup/memory.max
