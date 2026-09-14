#!/usr/bin/env bash
# 验证服务器各库表数量
PG_CID=$(sudo docker ps -qf name=postgres)
for db in market_data backtest training formula strategy user community notification; do
  n=$(sudo docker exec "$PG_CID" psql -U quantlab -d "quantlab_$db" -tAc \
    "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema='public'")
  echo "quantlab_$db: $n tables"
done
