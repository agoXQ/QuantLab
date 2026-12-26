"""Database collector and private read endpoints. Run as separate processes."""

import json
import threading
import os
import re
import sqlite3
import select
import atexit
import subprocess
import sys
import time
from datetime import datetime
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import urlsplit, parse_qs
import board
import monitor


# Owned by the single collector loop. Read-only HTTP workers never create clients.
PSQL = ["psql"]
_sessions = {}


def close_session(name):
    proc = _sessions.pop(name, None)
    if proc is None:
        return
    proc.stdin.close()
    try:
        proc.wait(timeout=0.25)
    except subprocess.TimeoutExpired:
        proc.kill()
        proc.wait()
    proc.stdout.close()


@atexit.register
def close_clients():
    for name in list(_sessions):
        close_session(name)


def psql(name, sql):
    """Only internal, fixed queries. Never accept SQL from an HTTP request."""
    if name in _sessions and _sessions[name].poll() is not None:
        close_session(name)
    if name not in _sessions:
        _sessions[name] = subprocess.Popen(
            PSQL + ["-XAtqw", "-v", "ON_ERROR_STOP=1", "-d", name],
            stdin=subprocess.PIPE,
            stdout=subprocess.PIPE,
            bufsize=0,
            stderr=subprocess.DEVNULL,
        )
    proc = _sessions[name]
    # Send the sentinel only after COMMIT, outside JSON rows. An interrupted
    # transaction never advances the cursor and is replayed on reconnect.
    request = (
        "BEGIN READ ONLY; SET LOCAL search_path=pg_catalog; SET LOCAL statement_timeout='3s'; SET LOCAL lock_timeout='200ms';\n"
        + sql.rstrip().rstrip(";")
        + ";\nCOMMIT;\n\\echo QL_DONE\n"
    ).encode()
    try:
        remaining = memoryview(request)
        while remaining:
            remaining = remaining[os.write(proc.stdin.fileno(), remaining) :]
        deadline = time.monotonic() + 4
        out = bytearray()
        while not out.endswith(b"QL_DONE\n"):
            wait = deadline - time.monotonic()
            if wait <= 0 or not select.select([proc.stdout], [], [], wait)[0]:
                raise TimeoutError()
            chunk = os.read(proc.stdout.fileno(), 65536)
            if not chunk or len(out) + len(chunk) > 32 * 1024 * 1024:
                raise OSError("database monitor stream interrupted")
            out.extend(chunk)
        return [json.loads(line) for line in out.splitlines()[:-1]]
    except (OSError, ValueError, subprocess.SubprocessError):
        close_session(name)
        raise


def collect(db, names, now, sample, pg=psql):
    slot = int(now) // 60 * 60
    for name in names:
        try:
            _, seq = monitor.cursor(db, name)
            batch = pg(name, f"SELECT * FROM public.ql_events({int(seq)})")
            monitor.ingest(db, name, batch, batch[-1][2])
        except (
            subprocess.SubprocessError,
            OSError,
            ValueError,
            IndexError,
            sqlite3.Error,
        ):
            # Do not claim an empty window after a known source failure. The next
            # successful poll can replay the ring and restore coverage.
            try:
                with db:
                    db.execute(
                        "INSERT OR IGNORE INTO interrupted VALUES(?,?)",
                        (name, int(now * 1e6)),
                    )
            except sqlite3.Error:
                # If the volume itself failed, readers use the last watermark.
                pass
        if not sample:
            continue
        try:
            latest = db.execute(
                "SELECT max(slot) FROM samples WHERE db=?", (name,)
            ).fetchone()[0]
            size = slot % 300 == 0 or latest is None or latest < slot - 60
            rows = pg(name, monitor.snapshot(size))
            monitor.sample(db, name, slot, time.time(), rows)
        except (subprocess.SubprocessError, OSError, ValueError, sqlite3.Error):
            continue
    if sample:
        with db:
            cutoff = slot - 26 * 3600
            db.execute("DELETE FROM trend WHERE slot<?", (cutoff,))
            db.execute("DELETE FROM sized WHERE slot<?", (cutoff,))
            for table, col, limit in [
                ("samples", "slot", cutoff),
                ("events", "at", cutoff * 1000000),
                ("gaps", "finish", cutoff * 1000000),
            ]:
                db.execute(
                    f"DELETE FROM {table} WHERE rowid IN (SELECT rowid FROM {table} WHERE {col}<? LIMIT 20000)",
                    (limit,),
                )


def run_collector(path, names):
    db = monitor.open_db(path)
    db.execute("PRAGMA max_page_count=491520")
    last = None
    while True:
        now = time.time()
        collect(db, names, now, last != int(now) // 60)
        last = int(now) // 60
        time.sleep(max(0.1, 5 - time.time() + now))


def query(path, names, q):
    db = sqlite3.connect("file:" + path + "?mode=ro", uri=True, timeout=1)
    try:
        db.execute("BEGIN")
        return board.read(db, names, q, time.time())
    finally:
        db.close()


# Grafana fans one panel out into many queries at the same end timestamp.
# Cache only immutable selections for the duration of a single refresh.
_cache = {}
_cache_lock = threading.Lock()


def projection(path, names, q):
    key = (path, tuple(names), tuple(sorted(q.items())))
    with _cache_lock:
        now = time.monotonic()
        if key in _cache and now - _cache[key][0] < 3:
            return _cache[key][1]
        data = query(path, names, q)
        if len(_cache) >= 16:
            _cache.pop(next(iter(_cache)))
        _cache[key] = (now, data)
        return data


def prom(path, names, expr, at):
    match = re.fullmatch(
        r'ql_([a-zA-Z]+)\{([a-zA-Z]+="[a-zA-Z0-9_]+"(?:,[a-zA-Z]+="[a-zA-Z0-9_]+")*)\}',
        expr,
    )
    board.require(match)
    field, labels = match.groups()
    board.require(
        field
        in board.SIZE
        + board.RATE
        + board.FIELDS
        + (
            "growth",
            "rows",
            "catalog",
            "totalMs",
            "avgMs",
            "maxMs",
            "count",
            "lastAt",
            "state",
            "trendbytes",
            "trendscansPerMin",
            "trendwritesPerMin",
        )
    )
    q = dict(re.findall(r'([a-zA-Z]+)="([a-zA-Z0-9_]+)"', labels))
    board.require(
        "db" in q
        and len(q) == labels.count("=")
        and "database" not in q
        and "end" not in q
    )
    q["database"] = q.pop("db")
    for k in ("tablePage", "slowPage"):
        if k in q:
            q[k] = int(q[k])
    if q.get("tableId") == "none":
        del q["tableId"]
    now = time.time()
    if at:
        try:
            now = float(at)
        except ValueError:
            now = datetime.fromisoformat(at.replace("Z", "+00:00")).timestamp()
        q["end"] = monitor.stamp(now)
    data = projection(path, names, q)
    if field.startswith("trend"):
        key = field[5:]
        board.require(key in ("bytes", "scansPerMin", "writesPerMin"))
        values = [
            [
                datetime.fromisoformat(p["at"].replace("Z", "+00:00")).timestamp(),
                str(p[key]),
            ]
            for p in data["trend"]
            if p.get(key) is not None
        ]
        return dict(
            resultType="matrix", result=[dict(metric={"field": key}, values=values)]
        )
    return dict(
        resultType="vector",
        result=[
            dict(metric=labels, value=[now, str(v)])
            for labels, v in board.metrics(data, field)
        ],
    )


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def send(self, data, status=200):
        body = json.dumps(data, allow_nan=False, separators=(",", ":")).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Cache-Control", "no-store")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_POST(self):
        self.handle_query()

    def do_GET(self):
        self.handle_query()

    def handle_query(self):
        path, names = self.server.config
        try:
            url = urlsplit(self.path)
            length = int(self.headers.get("Content-Length", 0))
            board.require(0 <= length <= 16384 and len(url.query) <= 4096)
            raw = self.rfile.read(length)
            if url.path == "/database" and self.command == "POST":
                return self.send(dict(code=0, data=query(path, names, json.loads(raw))))
            if url.path == "/api/v1/label/db/values":
                return self.send(dict(status="success", data=names))
            board.require(url.path in ("/api/v1/query", "/api/v1/query_range"))
            args = parse_qs(raw.decode() or url.query, max_num_fields=12)
            result = prom(
                path,
                names,
                args["query"][0],
                args.get("time", args.get("end", [None]))[0],
            )
            self.send(dict(status="success", data=result))
        except (ValueError, KeyError, TypeError, AttributeError, OverflowError):
            self.send(dict(status="error", error="invalid filter"), 400)
        except sqlite3.Error:
            self.send(dict(status="error", error="unavailable"), 503)


if __name__ == "__main__":
    path = "/data/db.sqlite"
    names = os.environ["QL_DATABASES"].split(",")
    if not all(re.fullmatch("[a-z][a-z0-9_]{0,62}", n) for n in names):
        sys.exit("Invalid database allowlist")
    if sys.argv[1:] == ["collect"]:
        run_collector(path, names)
    else:
        http = ThreadingHTTPServer(("0.0.0.0", 9109), Handler)
        http.config = path, names
        http.serve_forever()
