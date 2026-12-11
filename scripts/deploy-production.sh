#!/usr/bin/env bash
# Full frontend/backend release for Ubuntu x86_64; run on the developer Mac.
# --prepare-only builds a private archive without connecting to a server.
set -euo pipefail
umask 077
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SERVER=${QUANTLAB_SERVER:-root@43.139.151.228}
PORT=${QUANTLAB_SSH_PORT:-22}
FRONTEND=${QUANTLAB_FRONTEND_DIR:-"$ROOT/../QuantLab-FE"}
MODE=${1:-deploy}
[[ "$MODE" == deploy || "$MODE" == --prepare-only ]] || { echo 'Usage: bash scripts/deploy-production.sh [--prepare-only]' >&2; exit 1; }
[[ "$SERVER" =~ ^[a-zA-Z0-9_.@:-]+$ && "$PORT" =~ ^[0-9]+$ ]] || { echo 'Invalid SSH target/port' >&2; exit 1; }
for tool in go npm python3 tar; do command -v "$tool" >/dev/null || { echo "Missing tool: $tool" >&2; exit 1; }; done
[[ -f "$FRONTEND/package-lock.json" ]] || { echo "Frontend lockfile missing: $FRONTEND" >&2; exit 1; }
work=$(mktemp -d /tmp/quantlab-release.XXXXXXXX)
trap 'rm -rf -- "$work"' EXIT
stage="$work/package"
mkdir -p "$stage/bin" "$stage/app" "$stage/web"
# Release contains only the token needed by the app, not all local .env values.
python3 - "$ROOT/.env" "$stage/.token.env" <<'PY'
import os, shlex, sys
from pathlib import Path
value=os.environ.get('TUSHARE_TOKEN','')
if not value:
    for line in Path(sys.argv[1]).read_text().splitlines():
        if line.strip().startswith('TUSHARE_TOKEN='):
            parts=shlex.split(line.split('=',1)[1], comments=True)
            value=parts[0] if parts else ''
if not value or any(c in value for c in '\n\r"\\'):
    raise SystemExit('Set TUSHARE_TOKEN in the environment or project .env (plain token)')
Path(sys.argv[2]).write_text('TUSHARE_TOKEN="'+value+'"\n')
PY
services=(market formula strategy backtest training ranking portfolio community billing user notification gateway)
cd "$ROOT"
for service in "${services[@]}"; do
  echo "==> Build $service"
  CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags='-s -w' -o "$stage/bin/$service" "./app/$service"
  mkdir -p "$stage/app/$service"
  cp -R "app/$service/etc" "$stage/app/$service/"
done
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags='-s -w' -o "$stage/bin/market-sync" ./cmd/market-sync
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags='-s -w' -o "$stage/bin/market-maintain" ./cmd/market-maintain
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags='-s -w' -o "$stage/bin/market-backfill" ./cmd/market-backfill
# npm ci can use the existing download cache. A lockfile mismatch fails early.
(cd "$FRONTEND" && npm ci --no-audit --no-fund && npm run build)
cp -R "$FRONTEND/dist/." "$stage/web/"
cp -R deploy "$stage/deploy"
python3 - "$stage/deploy" <<'PYCLEAN'
from pathlib import Path
import shutil,sys
for path in Path(sys.argv[1]).rglob('__pycache__'):
    shutil.rmtree(path)
PYCLEAN
[[ -s "$stage/web/index.html" ]] || { echo 'Frontend index missing' >&2; exit 1; }
ARCHIVE=${QUANTLAB_RELEASE_FILE:-/tmp/quantlab-production.tar.gz}
[[ "$ARCHIVE" == /* ]] || { echo 'QUANTLAB_RELEASE_FILE must be an absolute path' >&2; exit 1; }
tar_options=()
if [[ $(uname -s) == Darwin ]]; then
  tar_options+=(--no-xattrs --no-mac-metadata)
fi
COPYFILE_DISABLE=1 tar "${tar_options[@]}" -czf "$ARCHIVE" -C "$stage" .
chmod 600 "$ARCHIVE"
echo "==> Private release: $ARCHIVE"
if [[ "$MODE" == --prepare-only ]]; then
  echo '==> Prepared only; no server connection or changes made.'
  exit 0
fi
# Multiplexing reuses the first password login for scp and remote installation.
ssh_opts=(-p "$PORT" -o ConnectTimeout=15 -o ControlMaster=auto -o ControlPersist=300 -o "ControlPath=$work/ssh")
ssh "${ssh_opts[@]}" "$SERVER" 'test "$(id -u)" = 0 && test "$(uname -m)" = x86_64' || { echo 'Root SSH login to x86_64 server required' >&2; exit 1; }
remote_upload=$(ssh "${ssh_opts[@]}" "$SERVER" 'umask 077; mktemp -d /tmp/quantlab-production.XXXXXXXX')
[[ "$remote_upload" =~ ^/tmp/quantlab-production\.[a-zA-Z0-9]+$ ]] || { echo 'Invalid upload directory' >&2; exit 1; }
scp -P "$PORT" -o "ControlPath=$work/ssh" "$ARCHIVE" "$SERVER:$remote_upload/release.tar.gz"
ssh "${ssh_opts[@]}" "$SERVER" "bash -s -- '$remote_upload'" <<'REMOTE'
set -euo pipefail
upload=$1
# Keep a failed archive for diagnosis; remove the remote copy after success.
install -d -m 755 /opt/quantlab
# Existing services must release executable files before replacement. Extract
# into a stage then rename binaries to avoid ETXTBSY and partial executables.
stage=$(mktemp -d /opt/quantlab/.install.XXXXXXXX)
trap 'rm -rf -- "$stage"' EXIT
tar -xzf "$upload/release.tar.gz" -C "$stage"
for binary in "$stage"/bin/*; do test -s "$binary"; done
test -s "$stage/web/index.html"
# Single-process installer lock is acquired before any replacement.
exec 8>/run/quantlab-release.lock
flock -n 8 || { echo 'Another release is running' >&2; exit 1; }
install -d -m 755 /opt/quantlab/bin
for binary in "$stage"/bin/*; do chmod 755 "$binary"; mv -f "$binary" /opt/quantlab/bin/; done
cp -R "$stage/app" "$stage/deploy" /opt/quantlab/
rm -rf /opt/quantlab/web
mv "$stage/web" /opt/quantlab/web
install -m 600 "$stage/.token.env" /opt/quantlab/.token.env
bash /opt/quantlab/deploy/production/install.sh
rm -f "$upload/release.tar.gz"
rmdir "$upload"
REMOTE
ssh -O exit -o "ControlPath=$work/ssh" "$SERVER" 2>/dev/null || true
echo '==> Production deployment complete. Check the website and run one-day market acceptance before enabling its timer.'
