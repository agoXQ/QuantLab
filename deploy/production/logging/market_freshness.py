"""Check both published daily-price datasets against the actual trading calendar."""

import argparse
from datetime import date, datetime, time, timedelta
import json
import os
from pathlib import Path
import subprocess
from urllib.request import Request, urlopen
from zoneinfo import ZoneInfo


CHINA = ZoneInfo("Asia/Shanghai")
DEADLINE = time(22)
STATE = Path("/var/lib/quantlab-alerts/calendar.json")
DB = "quantlab-production-postgresql-1"
SQL = """
SELECT json_build_object(
  'dashboard', (SELECT max(trade_date) FROM market_ingest.market_overview
                WHERE source='daoshare' AND trade_date <= :'day'::date),
  'canonical', (SELECT max(trade_date) FROM market_sync_day
                WHERE dataset='tushare-daily-raw-v1' AND trade_date <= :'day'::date
                AND bar_count > 0),
  'calendar', (SELECT json_object_agg(trade_date, is_open) FROM (
    SELECT DISTINCT ON (trade_date) trade_date, is_open FROM (
      SELECT trade_date, is_open, 1 AS priority FROM market_ingest.session WHERE source='daoshare'
      UNION ALL
      SELECT trade_date, is_open, 2 FROM trading_calendar
    ) calendars WHERE trade_date BETWEEN :'day'::date-14 AND :'day'::date
    ORDER BY trade_date, priority
  ) confirmed)
);
"""


def local_data(cutoff):
    command = [
        "/usr/bin/docker", "exec", "-i", DB, "psql", "-XqAt",
        "-U", "quantlab", "-d", "quantlab_market_data",
        "-v", "ON_ERROR_STOP=1", "-v", f"day={cutoff}",
    ]
    check = subprocess.run(command, input=SQL, text=True, capture_output=True, timeout=12, check=True)
    return json.loads(check.stdout)


def fetch_calendar(cutoff):
    token = os.environ["DAOSHARE_API_KEY"]
    body = {
        "api_name": "trade_cal", "token": token, "fields": "cal_date,is_open",
        "params": {"exchange": "SSE", "start_date": (cutoff - timedelta(days=14)).strftime("%Y%m%d"),
                   "end_date": cutoff.strftime("%Y%m%d")},
    }
    request = Request(
        "https://teajoin.com", data=json.dumps(body).encode(),
        headers={"Content-Type": "application/json"}, method="POST",
    )
    with urlopen(request, timeout=10) as response:
        result = json.loads(response.read(262144))
    if result["code"] != 0:
        raise ValueError("calendar rejected")
    data = result["data"]
    index_date, index_open = (data["fields"].index(name) for name in ("cal_date", "is_open"))
    calendar = {}
    for row in data["items"]:
        day = datetime.strptime(str(row[index_date]), "%Y%m%d").date()
        value = str(row[index_open])
        if not cutoff - timedelta(days=14) <= day <= cutoff or value not in ("0", "1"):
            raise ValueError("invalid calendar row")
        calendar[day.isoformat()] = value == "1"
    if len(calendar) != 15:
        raise ValueError("incomplete calendar")
    return calendar


def expected_day(cutoff, local_calendar):
    try:
        cache = json.loads(STATE.read_text())
    except (OSError, ValueError):
        cache = {}
    calendar = {**cache, **(local_calendar or {})}
    for offset in range(15):
        day = (cutoff - timedelta(days=offset)).isoformat()
        if day not in calendar:
            upstream = fetch_calendar(cutoff)
            temporary = STATE.with_suffix(".tmp")
            temporary.write_text(json.dumps(upstream))
            temporary.replace(STATE)
            calendar = {**upstream, **calendar}
        if calendar[day]:
            return date.fromisoformat(day)
    raise ValueError("no trading day in calendar window")


def check(now):
    cutoff = now.date() - timedelta(days=now.time() < DEADLINE)
    data = local_data(cutoff)
    day = expected_day(cutoff, data.get("calendar")).isoformat()
    dashboard = data.get("dashboard") or "missing"
    canonical = data.get("canonical") or "missing"
    value = int(dashboard < day or canonical < day or "missing" in (dashboard, canonical))
    print(f"quantlab_freshness=1 value={value} expected={day} dashboard={dashboard} canonical={canonical}", flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--at", help="override Beijing time for an isolated dry run")
    args = parser.parse_args()
    now = datetime.fromisoformat(args.at).replace(tzinfo=CHINA) if args.at else datetime.now(CHINA)
    try:
        check(now)
    except (KeyError, OSError, IndexError, TypeError, ValueError, subprocess.SubprocessError) as error:
        print(f"quantlab_freshness=1 value=2 reason={type(error).__name__}", flush=True)
