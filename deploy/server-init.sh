#!/usr/bin/env bash
# ============================================================
# QuantLab 服务器初始化（仅首次部署时执行）
# 用法: sudo bash server-init.sh
# 前提: 发布包 quantlab.tar.gz 已上传到 /opt/quantlab/
# ============================================================
set -euo pipefail

APP_DIR="/opt/quantlab"
PKG="${APP_DIR}/quantlab.tar.gz"

[[ $EUID -eq 0 ]] || { echo "请用 sudo 运行"; exit 1; }
[[ -f "$PKG" ]] || { echo "找不到 $PKG，请先上传发布包"; exit 1; }

# ---------- 1. 基础依赖 ----------
echo "==> 安装基础依赖"
apt-get update -qq
apt-get install -y -qq curl ca-certificates >/dev/null

# ---------- 2. Docker ----------
if ! command -v docker >/dev/null 2>&1; then
  echo "==> 安装 Docker"
  curl -fsSL https://get.docker.com | bash
fi
systemctl enable --now docker

# Docker 镜像加速（国内服务器）
if [[ ! -f /etc/docker/daemon.json ]]; then
  mkdir -p /etc/docker
  cat > /etc/docker/daemon.json <<'EOF'
{
  "registry-mirrors": ["https://docker.m.daocloud.io", "https://docker.nju.edu.cn"]
}
EOF
  systemctl daemon-reload && systemctl restart docker
fi

# ---------- 3. 系统用户与目录 ----------
echo "==> 创建用户与目录"
id -u quantlab &>/dev/null || useradd -r -s /sbin/nologin quantlab
mkdir -p "$APP_DIR" /var/log/quantlab
tar xzf "$PKG" -C "$APP_DIR"
[[ -f "$APP_DIR/.env" ]] || { echo "缺少 $APP_DIR/.env"; exit 1; }
chmod 600 "$APP_DIR/.env"
chown -R quantlab:quantlab "$APP_DIR" /var/log/quantlab

# ---------- 4. systemd 单元 ----------
echo "==> 注册 systemd 服务"
cp "$APP_DIR/deploy/quantlab@.service" /etc/systemd/system/
systemctl daemon-reload

# ---------- 5. 启动 Docker 基础设施 ----------
echo "==> 启动基础设施 (etcd/redis/postgres/kafka/minio)"
( cd "$APP_DIR/infrastructure/docker" && docker compose up -d )
echo "等待 Postgres/Redis/etcd 就绪 ..."
for i in $(seq 1 40); do
  (echo > /dev/tcp/127.0.0.1/5432) 2>/dev/null && break
  sleep 1
done

# ---------- 6. 按依赖顺序启动服务 ----------
CORE=(market formula strategy backtest training ranking portfolio community billing user notification)
echo "==> 启动核心服务: ${CORE[*]}"
systemctl enable --now quantlab@{${CORE[*]}} 2>/dev/null || {
  for s in "${CORE[@]}"; do systemctl enable --now "quantlab@$s"; done
}

echo "等待 15s 让 gRPC 服务完成 etcd 注册 ..."
sleep 15

echo "==> 启动网关"
systemctl enable --now quantlab@gateway

sleep 3
echo "==> 状态总览"
systemctl list-units 'quantlab@*' --no-pager

echo "==> 健康检查"
curl -fs http://127.0.0.1:8000/healthz && echo "  ✓ gateway 正常" \
  || echo "  ✗ gateway 健康检查失败, 查看: journalctl -u quantlab@gateway -n 50"

echo
echo "部署完成. UCloud 安全组记得放行 80/443."
