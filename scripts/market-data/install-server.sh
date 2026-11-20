#!/usr/bin/env bash
# Upload this directory to /tmp/quantlab-external-data before running as root.
set -euo pipefail
[[ $EUID -eq 0 ]] || { echo 'Run as root' >&2; exit 1; }
SOURCE=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
apt-get update -qq
DEBIAN_FRONTEND=noninteractive apt-get install -y python3-venv
install -d -m 755 /opt/quantlab/deploy /opt/quantlab/deploy/production /opt/quantlab/deploy/production/external-data
python3 -m venv /opt/quantlab/market-data-venv
/opt/quantlab/market-data-venv/bin/pip install -r "$SOURCE/requirements.txt"
install -m 644 "$SOURCE/maintain.py" "$SOURCE/requirements.txt" /opt/quantlab/deploy/production/external-data/
install -m 644 "$SOURCE"/quantlab-external* /etc/systemd/system/
# Runtime only reads the venv; no broad permission changes to database credentials.
chmod -R a+rX /opt/quantlab/market-data-venv
systemctl daemon-reload
echo 'Installed; timers remain disabled until small-batch acceptance passes. Daily sync was not stopped.'
