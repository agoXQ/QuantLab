#!/usr/bin/env bash
# ============================================================
# QuantLab 部署脚本（本地开发机执行）
# 用法:
#   ./scripts/deploy.sh           # 编译 + 打包 + 上传 + 重启全部服务
#   ./scripts/deploy.sh market user   # 只更新指定服务（增量部署）
#   ./scripts/deploy.sh init      # 首次部署：上传后触发服务器初始化
# ============================================================
set -euo pipefail

# ================== 按你的实际情况修改这里 ==================
SERVER="root@你的UCloud公网IP"      # SSH 目标，可配 ssh config 别名
REMOTE_DIR="/opt/quantlab"
SSH_PORT=22
# ===========================================================

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

ALL_SERVICES=(market formula strategy backtest training ranking portfolio community billing user notification gateway)

# ---------- 参数解析 ----------
ACTION="deploy"
UPDATED=()
for arg in "$@"; do
  case "$arg" in
    init) ACTION="init";;
    *)    UPDATED+=("$arg");;
  esac
done

# 校验服务名
for s in "${UPDATED[@]:-}"; do
  [[ -z "$s" ]] && continue
  [[ " ${ALL_SERVICES[*]} " == *" $s "* ]] || { echo "未知服务: $s"; exit 1; }
done
# 没指定服务 = 全量更新
[[ ${#UPDATED[@]} -eq 0 ]] && UPDATED=("${ALL_SERVICES[@]}")

# ---------- 前置检查 ----------
command -v go >/dev/null || { echo "未安装 Go"; exit 1; }
ssh -p "$SSH_PORT" -o ConnectTimeout=5 "$SERVER" "echo ok" >/dev/null 2>&1 \
  || { echo "SSH 连不上 $SERVER, 检查 IP/密钥"; exit 1; }
[[ -f "$ROOT/.env" ]] || { echo "缺少 $ROOT/.env"; exit 1; }

# ---------- 1. 交叉编译 ----------
echo "==> 交叉编译 (${UPDATED[*]})"
mkdir -p bin
for s in "${UPDATED[@]}"; do
  printf "  -> %-12s" "$s"
  CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -ldflags="-s -w" -o "bin/$s" "./app/$s" \
    || { echo "编译 $s 失败"; exit 1; }
  echo "ok"
done

# ---------- 2. 打包 ----------
echo "==> 打包"
PKG="quantlab.tar.gz"
tar czf "$PKG" bin/ app/*/etc/ infrastructure/ deploy/
echo "  $PKG ($(du -h "$PKG" | cut -f1))"

# ---------- 3. 上传 ----------
echo "==> 上传到 $SERVER:$REMOTE_DIR"
ssh -p "$SSH_PORT" "$SERVER" "mkdir -p $REMOTE_DIR"
scp -P "$SSH_PORT" "$PKG" "$SERVER:$REMOTE_DIR/"
scp -P "$SSH_PORT" .env "$SERVER:$REMOTE_DIR/"
rm -f "$PKG"

# ---------- 4. 远程执行 ----------
if [[ "$ACTION" == "init" ]]; then
  echo "==> 首次初始化"
  ssh -p "$SSH_PORT" "$SERVER" "cd $REMOTE_DIR && \
    tar xzf quantlab.tar.gz -C $REMOTE_DIR && \
    sudo bash $REMOTE_DIR/deploy/server-init.sh"
else
  echo "==> 增量更新: ${UPDATED[*]}"
  ssh -p "$SSH_PORT" "$SERVER" "
    cd $REMOTE_DIR &&
    tar xzf quantlab.tar.gz -C $REMOTE_DIR bin/ &&
    chown -R quantlab:quantlab $REMOTE_DIR &&
    systemctl restart quantlab@{${UPDATED[*]}} 2>/dev/null || true
    for s in ${UPDATED[*]}; do systemctl restart quantlab@\$s; done &&
    sleep 2 && systemctl list-units 'quantlab@*' --no-pager | head -20
  "
fi

echo
echo "==> 完成. 健康检查:"
ssh -p "$SSH_PORT" "$SERVER" "curl -fs http://127.0.0.1:8000/healthz && echo ' ✓ gateway ok'" \
  || echo "✗ 健康检查失败, 上服务器执行: journalctl -u quantlab@gateway -n 50"
