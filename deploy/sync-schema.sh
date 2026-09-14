#!/usr/bin/env bash
# ============================================================
# sync-schema.sh — 从 Mac 本地容器导出 schema, 上传服务器并执行 init-databases.sh
# 用法: bash deploy/sync-schema.sh
# ============================================================
set -euo pipefail

SERVER="ucloud"                        # ssh 配置里的主机别名
LOCAL_PG_CONTAINER="quantlab-postgresql"
PG_USER="quantlab"
PROJECT="/Users/agoxq/Documents/Project/QuantLab"
REMOTE_DIR="/opt/quantlab/deploy"

mkdir -p "$PROJECT/deploy/schema"

# 1. 导出 (只导 8 个在用的库)
DBS="quantlab_market_data quantlab_backtest quantlab_training quantlab_formula \
     quantlab_strategy quantlab_user quantlab_community quantlab_notification"

for db in $DBS; do
  echo "==> 导出 $db"
  docker exec "$LOCAL_PG_CONTAINER" pg_dump -U "$PG_USER" --schema-only "$db" \
    > "$PROJECT/deploy/schema/$db.sql"
done

# 2. 上传 schema + init 脚本
echo "==> 上传到 $SERVER:$REMOTE_DIR"
ssh "$SERVER" "mkdir -p $REMOTE_DIR/schema"
scp "$PROJECT"/deploy/schema/*.sql "$SERVER:$REMOTE_DIR/schema/"
scp "$PROJECT/deploy/init-databases.sh" "$SERVER:$REMOTE_DIR/"

# 3. 远程执行
echo "==> 远程执行 init-databases.sh"
ssh "$SERVER" "bash $REMOTE_DIR/init-databases.sh"
