"""Export aggregate SQL and systemd health counters for Grafana."""

import csv
import json
from pathlib import Path
import subprocess
import time


DB = "quantlab-production-postgresql-1"
COVERAGE_SQL = Path("/opt/quantlab/deploy/production/market-coverage.sql")
OUT = Path("/var/lib/quantlab-observability/quantlab.prom")


def read(command, text=None):
    return subprocess.run(command, input=text, text=True, capture_output=True, check=True, timeout=12).stdout


def query(database, sql):
    return read([
        "/usr/bin/docker", "exec", "-i", DB, "psql", "-Xq", "--csv", "-U", "quantlab",
        "-d", database, "-v", "ON_ERROR_STOP=1", "-f", "-",
    ], sql)


def coverage():
    output = query("quantlab_market_data", COVERAGE_SQL.read_text())
    batches, separator, references = output.partition("dataset,reference_entries,last_refresh")
    if not separator:
        raise ValueError("market coverage output missing reference dataset header")
    lines = []
    quantities = {
        "expected": "expected_sessions", "complete": "complete",
        "pending": "attempted_pending", "unattempted": "unattempted",
    }
    for row in csv.DictReader(batches.splitlines()):
        dataset = json.dumps(row["dataset"])
        for label, column in quantities.items():
            lines.append(f'quantlab_market_sessions{{dataset={dataset},status="{label}"}} {int(row[column])}')
    for row in csv.DictReader(("dataset,reference_entries,last_refresh" + references).splitlines()):
        lines.append(f'quantlab_market_reference_entries{{dataset={json.dumps(row["dataset"])}}} {int(row["reference_entries"])}')
    return lines


def users():
    sql = """SELECT count(*) AS registered,
                    count(*) FILTER (WHERE last_login_at >= now()-interval '24h') AS login_24h,
                    count(*) FILTER (WHERE last_login_at >= now()-interval '7d') AS login_7d
             FROM app_user;"""
    row = next(csv.DictReader(query("quantlab_user", sql).splitlines()))
    return [f'quantlab_users{{period="{field}"}} {int(row[field])}' for field in ("registered", "login_24h", "login_7d")]


def services():
    output = read([
        "/usr/bin/systemctl", "list-units", "--type=service", "--all", "--plain",
        "--no-legend", "--no-pager", "quantlab@*.service",
    ])
    lines = []
    for line in output.splitlines():
        unit, load, active, *_ = line.split()
        if load == "loaded" and unit.startswith("quantlab@") and unit.endswith(".service"):
            lines.append(f'quantlab_service_active{{unit={json.dumps(unit)}}} {int(active == "active")}')
    return lines


if __name__ == "__main__":
    metrics = [f"quantlab_snapshot_timestamp_seconds {int(time.time())}"]
    for collector in (coverage, users, services):
        try:
            metrics.extend(collector())
        except (OSError, ValueError, KeyError, StopIteration, subprocess.SubprocessError) as error:
            print(f"{collector.__name__} snapshot failed ({type(error).__name__})")
            ok = 0
        else:
            ok = 1
        metrics.append(f'quantlab_snapshot_success{{collector="{collector.__name__}"}} {ok}')
    temp = OUT.with_suffix(".tmp")
    temp.write_text("\n".join(metrics) + "\n")
    temp.chmod(0o644)
    temp.replace(OUT)
