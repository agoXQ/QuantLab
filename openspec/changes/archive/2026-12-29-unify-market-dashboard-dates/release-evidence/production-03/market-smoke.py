"""Read-only smoke check for eight dashboards and ranked funds. Output contains counts, never market rows."""

import datetime
import http.client
import json
import math
import re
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
    require(calls < 64, "request-budget")
    calls += 1
    # No proxy, credentials, redirects, retries or server-provided destinations.
    conn = http.client.HTTPConnection("127.0.0.1", 80, timeout=6)
    try:
        conn.request("GET", path + ("?" + urlencode(params) if params else ""))
        res = conn.getresponse()
        require(res.status == (400 if invalid else 200), f"http-{res.status}")
        body = res.read(4 * 1024 * 1024 + 1)
        require(len(body) <= 4 * 1024 * 1024, "response-size")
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
    print(f"rank {day_value} {category}/{direction} total={total} last={last}", flush=True)
    return total


def board(path, selected=None, **params):
    global step
    step = path + "/" + (selected or "default")
    if selected:
        params["to" if path.endswith("/history") else "date"] = day(selected)
    data = get("/api/v1/markets/" + path, **params)
    require(data["source"] == "daoshare", "source")
    if path.endswith("/history"):
        rows = data["items"]
        require(rows and all(r["code"] == path.split("/")[1] for r in rows), "bars")
        dates = [day(r["trade_date"]) for r in rows]
        require(dates == sorted(set(dates)) and rows[-1]["close"] is not None, "last-bar")
        actual = dates[-1]
    else:
        actual = day(data["date"])
    require(not selected or selected == actual, "selected-date")
    return data


def sample(rows):
    for row in rows:
        if re.fullmatch(r"[A-Z0-9]{1,15}(?:[.][A-Z0-9]{1,8})?", row.get("code") or "") and row.get("close") is not None:
            return row["code"]
    require(False, "no-usable-row")


def boards():
    overview = board("overview")
    prev = day(overview["previous_date"])
    old = board("overview", prev)
    require(prev < overview["date"] and all(o["breadth"]["stock_count"] > 0 for o in (overview, old)), "overview")
    sample(overview["active"])
    sample(old["active"])
    print(f"overview {overview['date']} selected={prev}")

    top = board("turnover")
    older = board("turnover", prev)
    require(top["total"] > 0 and older["total"] > 0 and top["date"] == overview["date"], "turnover")
    print(f"turnover {top['date']} selected={prev}")
    for data, when in ((top, None), (older, prev)):
        code = sample(data["items"])
        quotes = board("quotes", when, codes=code)
        require(quotes["date"] == data["date"] and sample(quotes["items"]) == code, "quote")
    print(f"quotes {top['date']} selected={prev}")

    sectors = board("sectors")
    code = sample(sectors["items"])
    path = "sectors/" + code
    detail = board(path)
    history = detail["history"]
    require(sample([detail["sector"]]) == code and len(history) > 1 and
            day(history[-1]["trade_date"]) == detail["date"] == sectors["date"], "sector")
    prev = day(history[-2]["trade_date"])
    require(prev < detail["date"], "earlier-sector")
    listed = board("sectors", prev)
    require(any(r["code"] == code for r in listed["items"]), "selected-sector-list")
    other = board(path, prev)
    require(sample([other["sector"]]) == code and other["history"][-1]["trade_date"] == prev, "selected-sector")
    print(f"sectors+detail {detail['date']} selected={prev}")

    etfs = board("etfs")
    code = sample(etfs["items"])
    path = "etfs/" + code + "/history"
    bars = board(path, limit=10)["items"]
    require(len(bars) > 1 and bars[-1]["trade_date"] == etfs["date"], "etf-last")
    prev = day(bars[-2]["trade_date"])
    previous = board("etfs", prev)
    require(any(r["code"] == code for r in previous["items"]), "selected-etf-list")
    require(board(path, prev, limit=10)["items"][-1] == bars[-2], "selected-etf-bar")
    print(f"etfs+history {etfs['date']} selected={prev}")

    funds = board("funds")
    require(funds["market"]["net_amount"] is not None and
            any(t["trade_date"] == funds["date"] and t["net_amount"] == funds["market"]["net_amount"]
                for t in funds["trend"]), "funds")
    return funds


def main():
    global step
    started = time.monotonic()
    summary = boards()
    latest = day(summary["date"])
    previous = sorted({day(t["trade_date"]) for t in summary["trend"]
                       if t["net_amount"] is not None and t["trade_date"] < latest}, reverse=True)
    require(previous, "historical-funds-day")
    past = board("funds", previous[0])
    require(past["market"]["net_amount"] is not None, "historical-flow")
    print(f"funds {latest} selected={previous[0]}")
    pending = {(c, d) for c in GROUPS for d in DIRECTIONS}
    checked_13 = empty = 0
    for current in [latest] + previous[:6]:
        step = "summary/" + current
        if current != latest:
            summary = past if current == previous[0] else board("funds", current)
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
    print(f"PASS boards=8 funds-date={latest} populated=8 rank13={checked_13} natural_empty={empty} "
          f"invalid=400/10001 requests={calls} seconds={time.monotonic()-started:.2f}")


if __name__ == "__main__":
    try:
        main()
    except Exception as exc:
        sys.exit(f"FAIL {step} error={type(exc).__name__} requests={calls}")
