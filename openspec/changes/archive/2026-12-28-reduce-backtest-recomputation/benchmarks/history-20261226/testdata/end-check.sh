set -euo pipefail
umask 077
grep -q ' COMPLETE$' hist01.log
container=ql-real-history-20261226
docker exec "$container" bash -ec '
cd /sys/fs/cgroup
for item in memory.events memory.max memory.peak memory.current memory.swap.max memory.swap.current memory.swap.peak memory.pressure cpu.max cpu.stat;do
  if test -f "$item";then echo "$item";cat "$item";fi
done
grep -E "^(anon|file|shmem|pgscan|pgsteal|pgmajfault|workingset_refault_file|pgscan_direct|pgsteal_direct) " memory.stat
' >pg-end.log
docker exec "$container" psql -X -U press -d quotes -Atv ON_ERROR_STOP=1 -c "SHOW transaction_read_only;SELECT count(*) AS dbs, sum(deadlocks),sum(temp_files),sum(temp_bytes) FROM pg_stat_database WHERE datname LIKE 'hist01_%' OR datname='quotes';SELECT count(*),min(data_version),max(data_version),min(adj_factor),max(adj_factor),count(*) FILTER(WHERE adj_factor IS DISTINCT FROM 1) FROM market_bar WHERE trade_date>='2020-10-09';" >>pg-end.log
cat pg-end.log
poolsize=$(wc -l <universe)
test "$poolsize" -eq 5166
test "$(shasum -a 256 universe |cut -d' ' -f1)" = 0762c6710d62a1c8413d348814a8b08bbca07a6af436365a6b89003fbaa763c8
python3 -B - <<'PY' | docker exec -i "$container" psql -X -U press -d quotes -qAtv ON_ERROR_STOP=1 | python3 -B -c '
import sys,hashlib,json
h=hashlib.sha256()
n=warm=halt=other=0
seen=set()
for line in sys.stdin.buffer:
    h.update(line)
    c,d,period,o,hi,lo,cl,vol,amt,adj,version=line.strip().split(b"\t")
    seen.add(c)
    n+=1
    warm+=d<b"2021-01-01"
    halt+=int(vol)==0
    other+=float(adj)!=1 or version!=b"tdx-none-64e4a632" or period!=b"day"
print(json.dumps(dict(stocks=len(seen),rows=n,prehistory=warm,halts=halt,unexpected=other,digest=h.hexdigest())))
assert (len(seen),n,warm,halt,other)==(5166,5886929,222795,5814,0)
' >dataset-end.json
from pathlib import Path
codes=Path("universe").read_text().splitlines()
assert all(len(x)==6 and x.isdigit() for x in codes)
print("COPY (SELECT stock_code,trade_date,period,open_price,high_price,low_price,close_price,volume,amount,adj_factor,data_version FROM market_bar WHERE trade_date>='2020-10-09' AND stock_code IN ("+",".join("'"+x+"'" for x in codes)+") ORDER BY stock_code,trade_date) TO STDOUT")
PY
cat dataset-end.json
docker exec "$container" psql -X -U press -d quotes -Atc "COPY (SELECT b.stock_code,trade_date,period,open_price,high_price,low_price,close_price,volume,amount,adj_factor,data_version FROM market_bar b JOIN pressure_pool p ON b.stock_code=p.code WHERE trade_date>='2020-10-09' ORDER BY stock_code,trade_date) TO STDOUT" | shasum -a 256 >sql-end.sha
cmp sql.sha sql-end.sha
cat sql-end.sha
