#!/usr/bin/env python3
"""API-level smoke test for Training persistence.

The script talks to the Gateway REST API, creates a blind training session,
places one market buy, completes the session, optionally runs a
user-provided restart command, then verifies replay / records / heatmap /
account are still readable.

Usage:
  python3 scripts/smoke_training_persistence.py
  python3 scripts/smoke_training_persistence.py --gateway http://127.0.0.1:8000 --after-complete-cmd "./scripts/dev.sh restart --no-build --no-infra"

Prerequisites:
  ./scripts/dev.sh start
"""

from __future__ import annotations

import argparse
import json
import os
import subprocess
import sys
import time
import urllib.error
import urllib.request
from dataclasses import dataclass
from typing import Any, Dict, List, Optional


@dataclass
class SmokeContext:
    gateway: str
    email: str
    username: str
    password: str
    token: Optional[str] = None


def request(ctx: SmokeContext, method: str, path: str, body: Optional[Dict[str, Any]] = None, *, auth: bool = True) -> Dict[str, Any]:
    data = None if body is None else json.dumps(body).encode("utf-8")
    headers = {"Content-Type": "application/json"}
    if auth and ctx.token:
        headers["Authorization"] = f"Bearer {ctx.token}"
    req = urllib.request.Request(ctx.gateway.rstrip("/") + path, data=data, headers=headers, method=method)
    try:
        with urllib.request.urlopen(req, timeout=90) as resp:
            payload = json.loads(resp.read().decode("utf-8"))
    except urllib.error.HTTPError as exc:
        raw = exc.read().decode("utf-8", errors="replace")
        try:
            payload = json.loads(raw)
        except json.JSONDecodeError:
            payload = {"message": raw}
        raise RuntimeError(f"{method} {path} failed: HTTP {exc.code} {payload}") from exc
    except urllib.error.URLError as exc:
        raise RuntimeError(f"{method} {path} failed: {exc}") from exc
    if payload.get("code") != 0:
        raise RuntimeError(f"{method} {path} returned non-zero envelope: {payload}")
    return payload.get("data") or {}


def ensure_user(ctx: SmokeContext) -> int:
    try:
        request(ctx, "POST", "/api/v1/users/register", {
            "username": ctx.username,
            "email": ctx.email,
            "password": ctx.password,
        }, auth=False)
    except RuntimeError as exc:
        # Duplicate test users are fine; login below is the source of truth.
        if "duplicate" not in str(exc).lower() and "already" not in str(exc).lower() and "100" not in str(exc):
            print(f"[smoke] register warning: {exc}", file=sys.stderr)
    login = request(ctx, "POST", "/api/v1/users/login", {"email": ctx.email, "password": ctx.password}, auth=False)
    ctx.token = login["access_token"]
    return int(login["user_id"])


def wait_gateway(ctx: SmokeContext, seconds: int = 60) -> None:
    deadline = time.time() + seconds
    last_err: Optional[Exception] = None
    while time.time() < deadline:
        try:
            with urllib.request.urlopen(ctx.gateway.rstrip("/") + "/healthz", timeout=3) as resp:
                if resp.status == 200:
                    return
        except Exception as exc:  # noqa: BLE001 - this is a smoke wait loop.
            last_err = exc
        time.sleep(1)
    raise RuntimeError(f"gateway not healthy after {seconds}s: {last_err}")


def run_after_complete(command: str) -> None:
    print(f"[smoke] running after-complete command: {command}")
    subprocess.run(command, shell=True, check=True)


def first(items: List[Dict[str, Any]], label: str) -> Dict[str, Any]:
    if not items:
        raise RuntimeError(f"expected at least one {label}")
    return items[0]


def enum_is(value: Any, name: str, number: int) -> bool:
    return value == name or value == number


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--gateway", default=os.environ.get("QUANTLAB_GATEWAY", "http://127.0.0.1:8000"))
    parser.add_argument("--email", default=os.environ.get("QUANTLAB_SMOKE_EMAIL", f"training-smoke-{int(time.time())}@quantlab.local"))
    parser.add_argument("--username", default=os.environ.get("QUANTLAB_SMOKE_USERNAME", f"training_smoke_{int(time.time())}"))
    parser.add_argument("--password", default=os.environ.get("QUANTLAB_SMOKE_PASSWORD", "QuantLabSmoke123!"))
    parser.add_argument("--bar-count", type=int, default=int(os.environ.get("QUANTLAB_SMOKE_BAR_COUNT", "3")))
    parser.add_argument("--source-strategy-id", type=int, default=int(os.environ.get("QUANTLAB_SMOKE_STRATEGY_ID", "900001")))
    parser.add_argument("--source-version-id", type=int, default=int(os.environ.get("QUANTLAB_SMOKE_VERSION_ID", "900002")))
    parser.add_argument("--after-complete-cmd", default=os.environ.get("QUANTLAB_SMOKE_AFTER_COMPLETE_CMD", ""), help="optional shell command run after completion before readback, e.g. service restart")
    args = parser.parse_args()

    ctx = SmokeContext(args.gateway, args.email, args.username, args.password)
    wait_gateway(ctx)
    user_id = ensure_user(ctx)
    print(f"[smoke] logged in user_id={user_id} email={ctx.email}")

    account_before = request(ctx, "GET", "/api/v1/trainings/account")["account"]
    training_count_before = int(account_before.get("training_count", 0))

    created = request(ctx, "POST", "/api/v1/trainings", {
        "mode": "BLIND_RANDOM",
        "market": "CN_A",
        "bar_count": args.bar_count,
        "source_strategy_id": args.source_strategy_id,
        "source_version_id": args.source_version_id,
        "fee_config": {
            "buy_commission_rate": 0,
            "sell_commission_rate": 0,
            "stamp_tax_rate": 0,
            "transfer_fee_rate": 0,
        },
        "order_config": {"enable_limit_order": True, "enable_take_profit_stop_loss": True},
    })
    opportunity = first(created.get("opportunities") or [], "training opportunity")
    opportunity_id = opportunity["opportunity_id"]
    print(f"[smoke] created batch={created.get('batch_id')} opportunity={opportunity_id}")

    started = request(ctx, "POST", f"/api/v1/trainings/opportunities/{opportunity_id}/sessions")
    session = started["session"]
    session_id = session["session_id"]
    print(f"[smoke] started session={session_id}")

    request(ctx, "POST", f"/api/v1/trainings/sessions/{session_id}/orders", {
        "side": "BUY",
        "order_type": "MARKET",
        "hand_count": 1,
        "time_in_force": "STAGE",
    })
    # Move through close and next open so T+1 shares become available.
    for _ in range(2):
        advanced = request(ctx, "POST", f"/api/v1/trainings/sessions/{session_id}/advance")
        session = advanced["session"]

    take_profit_order = request(ctx, "POST", f"/api/v1/trainings/sessions/{session_id}/orders", {
        "side": "SELL",
        "order_type": "TAKE_PROFIT",
        "price": 0.01,
        "hand_count": 1,
        "time_in_force": "GTC",
    })["order"]
    if not enum_is(take_profit_order.get("order_type"), "TAKE_PROFIT", 3):
        raise RuntimeError(f"unexpected take-profit order type: {take_profit_order}")
    if enum_is(take_profit_order.get("status"), "PENDING", 1):
        request(ctx, "POST", f"/api/v1/trainings/sessions/{session_id}/advance")
    elif enum_is(take_profit_order.get("status"), "FILLED", 2):
        print("[smoke] take-profit order filled immediately; service may not have been restarted with pending conditional-order logic")
    else:
        raise RuntimeError(f"take-profit order should be pending or filled: {take_profit_order}")
    completed = request(ctx, "POST", f"/api/v1/trainings/sessions/{session_id}/complete")
    result = completed["result"]
    result_id = result["result_id"]
    if int(result.get("trade_count", 0)) < 2:
        raise RuntimeError(f"expected buy + take-profit sell trades, got result={result}")
    if int(result.get("source_strategy_id", 0)) != args.source_strategy_id:
        raise RuntimeError(f"source_strategy_id not preserved: result={result}")
    print(f"[smoke] completed result={result_id} return={result.get('return_rate')}")

    if args.after_complete_cmd:
        run_after_complete(args.after_complete_cmd)
        wait_gateway(ctx)
        # Token should remain valid across service restart; this also checks auth propagation.

    replay = request(ctx, "GET", f"/api/v1/trainings/sessions/{session_id}/replay")
    if (replay.get("result") or {}).get("result_id") != result_id:
        raise RuntimeError(f"replay result mismatch: {replay.get('result')} vs {result_id}")
    if len(replay.get("bars") or []) < args.bar_count:
        raise RuntimeError(f"replay bars missing: {len(replay.get('bars') or [])}")
    orders = replay.get("orders") or []
    trades = replay.get("trades") or []
    if len(orders) < 2 or len(trades) < 2:
        raise RuntimeError("replay order/trade artefacts missing")
    if not any(enum_is(order.get("order_type"), "TAKE_PROFIT", 3) and enum_is(order.get("status"), "FILLED", 2) for order in orders):
        raise RuntimeError(f"filled take-profit order missing from replay: {orders}")
    if not any(enum_is(trade.get("side"), "SELL", 2) for trade in trades):
        raise RuntimeError(f"sell trade missing from replay: {trades}")

    records = request(ctx, "GET", f"/api/v1/trainings/records?page=1&page_size=10&source_strategy_id={args.source_strategy_id}")
    items = records.get("items") or []
    if not any(item.get("result_id") == result_id for item in items):
        raise RuntimeError(f"result {result_id} not found in records: {items}")

    heatmap = request(ctx, "GET", "/api/v1/trainings/records/heatmap?limit=100")
    heatmap_items = heatmap.get("items") or []
    if not heatmap_items:
        raise RuntimeError("heatmap returned no items after completed training")

    account_after = request(ctx, "GET", "/api/v1/trainings/account")["account"]
    training_count_after = int(account_after.get("training_count", 0))
    if training_count_after < training_count_before + 1:
        raise RuntimeError(f"account training_count not incremented: before={training_count_before} after={training_count_after}")

    print("[smoke] PASS training persistence / conditional orders / replay / records / account")
    print(json.dumps({
        "user_id": user_id,
        "session_id": session_id,
        "result_id": result_id,
        "training_count_before": training_count_before,
        "training_count_after": training_count_after,
    }, ensure_ascii=False, indent=2))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
