#!/usr/bin/env bash
set -euo pipefail
case "${1:-}" in
  securities-L|securities-D|securities-P)
    exec /opt/quantlab/bin/market-maintain --task securities --status "${1##*-}";;
  factors)
    exec /opt/quantlab/bin/market-maintain --task factors --start "${MARKET_SYNC_START:?missing history start}" --request-interval "${MARKET_FACTOR_REQUEST_INTERVAL:-3601s}";;
  calendar)
    exec /opt/quantlab/bin/market-maintain --task "$1" --start "${MARKET_SYNC_START:?missing history start}";;
  *) echo 'Unknown maintenance job' >&2; exit 1;;
esac
