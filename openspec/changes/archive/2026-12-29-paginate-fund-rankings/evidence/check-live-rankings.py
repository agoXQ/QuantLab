"""Read-only smoke check for d7f5592. Output contains counts, never market rows."""

import datetime
import http.client
import json
import math
import sys
import time
from urllib.parse import urlencode


GROUPS = {
    "industry": ("moneyflow_ind_dc", "行业"),
    "concept": ("moneyflow_ind_dc", "概念"),
    "region": ("moneyflow_ind_dc", "地域"),
    "stock": ("moneyflow_dc", ""),
}
DIRECTIONS = ("inflow", "outflow")
PATH = "/api/v1/markets/funds"
calls = 0
step = "summary"


def require(ok, check):
    if not ok:
        raise SystemExit(f"FAIL {step} check={check} requests={calls}")


def get(path, invalid=False, **params):
    global calls
    require(calls < 48, "request-budget")
    calls += 1
    # No proxy, credentials, redirects, retries or server-provided destinations.
    conn = http.client.HTTPConnection("127.0.0.1", 8000, timeout=5)
    try:
        conn.request("GET", path + ("?" + urlencode(params) if params else ""))
        res = conn.getresponse()
        require(res.status == (400 if invalid else 200), f"http-{res.status}")
        body = res.read(1024 * 1024 + 1)
        require(len(body) <= 1024 * 1024, "response-size")
        obj = json.loads(body)
        require(obj["code"] == (10001 if invalid else 0), "envelope")
        if invalid:
            require(obj.get("data") is None, "invalid-page-data")
            return
        return obj["data"]
    finally:
        conn.close()


def day(value):
    require(datetime.date.fromisoformat(value).isoformat() == value, "trade-date")
    return value


def groups(summary):
    require(summary["source"] == "daoshare", "source")
    indexed = {(g["scope"], g["category"]): g for g in summary["groups"]}
    require(len(summary["groups"]) == 4 and set(indexed) == set(GROUPS.values()), "groups")
    return {key: indexed[value] for key, value in GROUPS.items()}


def verify(day_value, category, direction, group):
    query = dict(date=day_value, category=category, direction=direction)
    old = group[direction]
    rows = []
    total = None

    def fetch(page):
        global step
        nonlocal total
        step = f"{day_value}/{category}/{direction}/page-{page}"
        data = get(PATH + "/rankings", page=page, **query)
        require(all(data[k] == v for k, v in query.items()), "echo")
        require(data["page"] == page and data["page_size"] == 10, "page")
        require(data["status"] == group["status"], "status")
        require(data["updated_at"] == group["updated_at"], "batch")
        if total is None:
            total = data["total"]
            require(type(total) is int and total >= 0, "total")
        require(data["total"] == total, "stable-total")
        items = data["items"]
        expected = min(10, max(0, total - 10 * (page - 1)))
        require(isinstance(items, list) and len(items) == expected, "page-length")
        rows.extend(items)

    fetch(1)
    last = max(1, (total + 9) // 10)
    if total:
        for page in sorted({2, last, last + 1} - {1}):
            fetch(page)
    require(len(old) == min(12, total) and rows[:12] == old, "legacy-prefix")
    require(len({r["code"] for r in rows}) == len(rows), "unique-codes")
    for row in rows:
        value = row["net_amount"]
        require(type(value) in (int, float) and math.isfinite(value), "amount")
        require(value > 0 if direction == "inflow" else value < 0, "direction")
        require(isinstance(row["code"], str) and row["code"] and row["name"], "identifier")
    require(rows == sorted(rows, key=lambda r: (-abs(r["net_amount"]), r["code"])), "order")
    if total >= 13:
        require(len(rows) >= 13 and rows[12]["code"] not in {r["code"] for r in old}, "rank-13")
    print(f"{day_value} {category} {direction} total={total} last={last} "
          f"legacy={len(old)} rank13={total >= 13} "
          f"empty={'beyond-last' if total else 'first'}", flush=True)
    return total


def main():
    global step
    started = time.monotonic()
    summary = get(PATH)
    latest = day(summary["date"])
    previous = sorted({day(t["trade_date"]) for t in summary["trend"]
                       if t["net_amount"] is not None and t["trade_date"] < latest}, reverse=True)
    pending = {(c, d) for c in GROUPS for d in DIRECTIONS}
    checked_13 = empty = 0
    for current in [latest] + previous[:6]:
        step = "summary/" + current
        if current != latest:
            summary = get(PATH, date=current)
        require(summary["date"] == current, "selected-date")
        by_category = groups(summary)
        if summary["status"] != "complete":
            print(f"{current} market-incomplete", flush=True)
            continue
        for category, direction in sorted(pending):
            group = by_category[category]
            if group["status"] != "complete":
                print(f"{current} {category} {direction} batch-incomplete", flush=True)
                continue
            if current != latest and not group[direction]:
                continue
            total = verify(current, category, direction, group)
            if total == 0:
                empty += 1
                continue  # A genuine empty direction still needs a populated sample.
            checked_13 += int(total >= 13)
            pending.remove((category, direction))
        if not pending:
            break
    require(not pending, "populated-eight-directions")
    require(checked_13 > 0, "no-rank-13-sample")
    step = "invalid-page"
    get(PATH + "/rankings", invalid=True, date=latest, category="concept", direction="inflow", page=0)
    print(f"PASS latest={latest} populated=8 rank13={checked_13} natural_empty={empty} "
          f"invalid=400/10001 requests={calls} seconds={time.monotonic()-started:.2f}")


if __name__ == "__main__":
    try:
        main()
    except Exception as exc:
        sys.exit(f"FAIL {step} error={type(exc).__name__} requests={calls}")
