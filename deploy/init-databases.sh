#!/usr/bin/env bash
# ============================================================
# init-databases.sh — 建库(幂等) + 导入schema + 重启服务
# 用法: 服务器上执行  sudo bash init-databases.sh [--skip-restart]
# schema 文件约定放在 /opt/quantlab/deploy/schema/<库名>.sql
# ============================================================
set -euo pipefail

SCHEMA_DIR="/opt/quantlab/deploy/schema"
# 需要的库清单 (billing/portfolio/ai 确认无用, 不在清单内)
DBS=(quantlab_market_data quantlab_backtest quantlab_training
     quantlab_formula quantlab_strategy quantlab_user
     quantlab_community quantlab_notification)

d() { if [ "$(id -u)" -eq 0 ]; then docker "$@"; else sudo docker "$@"; fi; }

PG_CID=$(d ps -qf name=postgres)
[ -n "$PG_CID" ] || { echo "错误: 找不到 postgres 容器"; exit 1; }
echo "==> postgres 容器: $PG_CID"

# ---------- 1. 建库 (已存在则跳过, 幂等) ----------
for db in "${DBS[@]}"; do
  EXIST=$(d exec "$PG_CID" psql -U quantlab -d quantlab_platform -tAc \
    "SELECT 1 FROM pg_database WHERE datname='$db'")
  if [ "$EXIST" = "1" ]; then
    echo "  [skip] $db 已存在"
  else
    echo "  [create] $db"
    d exec "$PG_CID" psql -U quantlab -d quantlab_platform -c "CREATE DATABASE $db;" >/dev/null
  fi
done

# ---------- 2. 导入 schema (文件存在才导; 用 \i + DO 块保证表级幂等交给 CREATE 语义) ----------
for db in "${DBS[@]}"; do
  SQL="$SCHEMA_DIR/$db.sql"
  if [ ! -f "$SQL" ]; then
    echo "  [warn] $SQL 不存在, 跳过导入"
    continue
  fi
  echo "  [import] $db <- $SQL"
  d exec -i "$PG_CID" psql -U quantlab -d "$db" -v ON_ERROR_STOP=0 -q < "$SQL"
done

# ---------- 3. 重启依赖数据库的服务 ----------
if [ "${1:-}" != "--skip-restart" ]; then
  echo "==> 重启 quantlab@* 服务"
  if [ "$(id -u)" -eq 0 ]; then systemctl restart 'quantlab@*'
  else sudo systemctl restart 'quantlab@*'; fi
  systemctl list-units 'quantlab@*' --no-pager
fi

echo "==> 完成"
