#!/usr/bin/env bash
# Small Python maintenance bundle, no token and no frontend/backend rebuild.
set -euo pipefail
ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
work=$(mktemp -d /tmp/quantlab-external.XXXXXXXX)
trap 'rm -rf -- "$work"' EXIT
mkdir "$work/quantlab-external-data"
for name in maintain.py requirements.txt install-server.sh; do
  cp "$ROOT/scripts/market-data/$name" "$work/quantlab-external-data/"
done
cp "$ROOT"/deploy/production/quantlab-external* "$work/quantlab-external-data/"
options=()
if [[ $(uname -s) == Darwin ]]; then options+=(--no-xattrs --no-mac-metadata); fi
COPYFILE_DISABLE=1 tar "${options[@]}" -czf /tmp/quantlab-external-data.tar.gz -C "$work" quantlab-external-data
echo 'Created /tmp/quantlab-external-data.tar.gz (no credentials included)'
