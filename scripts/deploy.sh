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
SERVER="ubuntu@106.75.145.60"      # SSH 目标，可配 ssh config 别名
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
ssh -p "$SSH_PORT" "$SERVER" "sudo -n true" \
  || { echo "部署需要服务器上的免密 sudo 权限，尚未上传或修改服务"; exit 1; }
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
PACKAGE_FILES=(infrastructure/ deploy/)
for s in "${UPDATED[@]}"; do
  PACKAGE_FILES+=("bin/$s" "app/$s/etc/")
done
tar czf "$PKG" "${PACKAGE_FILES[@]}"
echo "  $PKG ($(du -h "$PKG" | cut -f1))"

# ---------- 3. 上传 ----------
echo "==> 上传到 $SERVER:$REMOTE_DIR"
UPLOAD_DIR=$(ssh -p "$SSH_PORT" "$SERVER" "mktemp -d /tmp/quantlab-upload.XXXXXXXX")
[[ "$UPLOAD_DIR" =~ ^/tmp/quantlab-upload\.[a-zA-Z0-9]+$ ]] \
  || { echo "服务器返回了无效的上传目录"; exit 1; }
scp -P "$SSH_PORT" "$PKG" "$SERVER:$UPLOAD_DIR/"
scp -P "$SSH_PORT" .env "$SERVER:$UPLOAD_DIR/"
rm -f "$PKG"

# ---------- 4. 远程执行 ----------
if [[ "$ACTION" == "init" ]]; then
  echo "==> 首次初始化"
  ssh -p "$SSH_PORT" "$SERVER" "sudo -n mkdir -p '$REMOTE_DIR' && \
    sudo -n install -m 600 '$UPLOAD_DIR/.env' '$REMOTE_DIR/.env' && \
    sudo -n install -m 600 '$UPLOAD_DIR/quantlab.tar.gz' '$REMOTE_DIR/quantlab.tar.gz' && \
    sudo -n tar xzf '$REMOTE_DIR/quantlab.tar.gz' -C '$REMOTE_DIR' && \
    sudo -n bash '$REMOTE_DIR/deploy/server-init.sh'"
else
  echo "==> 增量更新: ${UPDATED[*]}"
  ssh -p "$SSH_PORT" "$SERVER" "sudo -n bash -s -- '$REMOTE_DIR' '$UPLOAD_DIR' ${UPDATED[*]}" <<'REMOTE'
set -euo pipefail
app_dir=$1
upload_dir=$2
shift 2
stage=$(mktemp -d "$app_dir/.release.XXXXXXXX")
trap 'rm -rf -- "$stage"' EXIT
tar xzf "$upload_dir/quantlab.tar.gz" -C "$stage"

# Validate the entire selection before replacing any executable.
for service in "$@"; do
  test -s "$stage/bin/$service"
  test -f "$stage/app/$service/etc/$service.yaml"
done
install -o quantlab -g quantlab -m 600 "$upload_dir/.env" "$app_dir/.env"
for service in "$@"; do
  # Rename from a staging directory on the same filesystem. An existing
  # process keeps its old inode until systemd successfully restarts it.
  chown quantlab:quantlab "$stage/bin/$service"
  chmod 755 "$stage/bin/$service"
  mv -f "$stage/bin/$service" "$app_dir/bin/$service"
  install -d -o quantlab -g quantlab "$app_dir/app/$service/etc"
  cp -R "$stage/app/$service/etc/." "$app_dir/app/$service/etc/"
  chown -R quantlab:quantlab "$app_dir/app/$service/etc"
  unit="quantlab@$service"
  systemctl restart "$unit"
  sleep 2
  systemctl is-active --quiet "$unit"
  pid=$(systemctl show "$unit" -p MainPID --value)
  test "$pid" -gt 0
  expected=$(sha256sum "$app_dir/bin/$service")
  running=$(sha256sum "/proc/$pid/exe")
  if [[ "${expected%% *}" != "${running%% *}" ]]; then
    echo "ERROR: $unit is still running a different executable (PID=$pid)" >&2
    exit 1
  fi
  echo "Verified $unit: PID=$pid SHA256=${running%% *}"
done
systemctl list-units 'quantlab@*' --no-pager
REMOTE
fi

ssh -p "$SSH_PORT" "$SERVER" "rm -f -- '$UPLOAD_DIR/quantlab.tar.gz' '$UPLOAD_DIR/.env' && rmdir '$UPLOAD_DIR'"
echo
echo "==> 健康检查:"
ssh -p "$SSH_PORT" "$SERVER" "curl -fs http://127.0.0.1:8000/healthz && echo ' ✓ gateway ok'" \
  || { echo "✗ 健康检查失败, 上服务器执行: journalctl -u quantlab@gateway -n 50"; exit 1; }
echo "==> 部署完成"
