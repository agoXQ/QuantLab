#!/usr/bin/env bash
set -euo pipefail
case "${1:-}" in
  securities-L|securities-D|securities-P)
    exec /opt/quantlab/bin/market-maintain --task securities --status "${1##*-}";;
  calendar|factors)
    exec /opt/quantlab/bin/market-maintain --task "$1" --start "${MARKET_SYNC_START:?missing history start}";;
  *) echo 'Unknown maintenance job' >&2; exit 1;;
esac
