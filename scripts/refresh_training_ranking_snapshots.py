#!/usr/bin/env python3
"""Refresh training ranking snapshots through the Gateway API.

The ranking service persists the visible page on read, so this script can be
scheduled by cron or called by CI/dev scripts to materialize daily snapshots.
"""

from __future__ import annotations

import argparse
import json
import os
import sys
import urllib.error
import urllib.parse
import urllib.request
from typing import Any, Dict

TRAINING_TYPES = [1, 2, 3, 4, 5, 6, 7]
PERIODS = [1, 2, 3, 4, 5, 6]


def request(gateway: str, path: str) -> Dict[str, Any]:
    url = gateway.rstrip("/") + path
    try:
        with urllib.request.urlopen(url, timeout=60) as resp:
            payload = json.loads(resp.read().decode("utf-8"))
    except urllib.error.HTTPError as exc:
        raw = exc.read().decode("utf-8", errors="replace")
        raise RuntimeError(f"GET {path} failed: HTTP {exc.code} {raw}") from exc
    if payload.get("code") != 0:
        raise RuntimeError(f"GET {path} returned non-zero envelope: {payload}")
    return payload.get("data") or {}


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--gateway", default=os.environ.get("QUANTLAB_GATEWAY", "http://127.0.0.1:8000"))
    parser.add_argument("--limit", type=int, default=int(os.environ.get("QUANTLAB_RANKING_SNAPSHOT_LIMIT", "100")))
    args = parser.parse_args()

    refreshed = 0
    for ranking_type in TRAINING_TYPES:
        for period in PERIODS:
            query = urllib.parse.urlencode({"type": ranking_type, "period": period, "limit": args.limit})
            data = request(args.gateway, f"/api/v1/rankings/trainings?{query}")
            refreshed += len(data.get("items") or [])
            request(args.gateway, f"/api/v1/rankings/trainings/snapshots?{query}")
    print(f"[ranking] refreshed training ranking snapshots, visible_items={refreshed}")
    return 0


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except Exception as exc:  # noqa: BLE001
        print(f"[ranking] refresh failed: {exc}", file=sys.stderr)
        raise
