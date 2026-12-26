"""Window calculations. Times in sample slots (seconds) or event timestamps (µs)."""

import sqlite3
import json
from datetime import datetime, timezone


def stamp(seconds):
    return (
        datetime.fromtimestamp(seconds, timezone.utc).isoformat().replace("+00:00", "Z")
    )


def snapshot(size):
    sizes = (
        """pg_table_size(c.oid) AS "dataBytes", pg_indexes_size(c.oid) AS "indexBytes","""
        if size
        else ""
    )
    # Keep the two physical size reads behind an optimization boundary.
    # Reusing them also prevents inconsistent totals during concurrent writes.
    total = ', "dataBytes" + "indexBytes" AS bytes' if size else ""
    boundary = "MATERIALIZED" if size else "NOT MATERIALIZED"
    return f"""
    WITH sampled AS {boundary} (
      SELECT root.oid::text AS "tableId", ns.nspname AS schema, root.relname AS name,
        c.oid::text || '/' || c.relfilenode::text AS leaf,
        EXISTS (SELECT 1 FROM pg_inherits i JOIN pg_class child ON child.oid=i.inhrelid
          JOIN pg_namespace cn ON cn.oid=child.relnamespace
          WHERE i.inhparent=root.oid AND cn.nspname='_timescaledb_internal') AS unsupported,
        {sizes}
        CASE WHEN s.last_analyze IS NOT NULL OR s.last_autoanalyze IS NOT NULL
          OR s.last_vacuum IS NOT NULL OR s.last_autovacuum IS NOT NULL
          OR s.n_live_tup>0 THEN s.n_live_tup END AS rows,
        concat_ws('/',pg_postmaster_start_time(),d.stats_reset,
          current_setting('ql_monitor.reset_epoch',true)) AS epoch,
        CASE WHEN current_setting('track_counts')='on' THEN
          ARRAY[s.seq_scan,coalesce(s.idx_scan,0),s.n_tup_ins,s.n_tup_upd,s.n_tup_del] END AS counters
      FROM pg_stat_user_tables s JOIN pg_class c ON c.oid=s.relid
      JOIN pg_class root ON root.oid=CASE WHEN c.relispartition
           THEN pg_partition_root(c.oid)::oid ELSE c.oid END
      JOIN pg_namespace ns ON ns.oid=root.relnamespace
      JOIN pg_stat_database d ON d.datname=current_database()
      WHERE c.relkind='r' AND left(ns.nspname,3)<>'pg_'
        AND ns.nspname NOT LIKE '_timescaledb%' AND ns.nspname!='information_schema'
      ORDER BY c.oid
    ) SELECT row_to_json(metric) FROM (SELECT sampled.* {total} FROM sampled) metric;
    """


def capacity(points):
    return points[-1][1] - points[0][1] if len(points) > 1 else None


def activity(points, minutes):
    totals = [0] * 5
    trend = []
    valid = len(points) == minutes + 1
    for (previous, a), (now, b) in zip(points, points[1:]):
        delta = [0] * 5
        if now - previous != 60 or not a or a.keys() != b.keys():
            delta = None
        else:
            for key, values in b.items():
                if (
                    not values
                    or not a[key]
                    or any(x < y for x, y in zip(values, a[key]))
                ):
                    delta = None
                    break
                delta = [v + x - y for v, x, y in zip(delta, values, a[key])]
        if delta is None:
            valid = False
        else:
            totals = [x + y for x, y in zip(totals, delta)]
        trend.append((now, delta))
    return totals if valid else None, trend


def slow(rows, start, end):
    groups = {}
    for at, key, us, template in rows:
        if not start <= at < end or us < 1000000:
            continue
        r = groups.setdefault(
            key,
            dict(
                fingerprint=key,
                template=template,
                count=0,
                totalMs=0,
                maxMs=0,
                lastAt=0,
            ),
        )
        r["count"] += 1
        r["totalMs"] += us
        r["maxMs"] = max(r["maxMs"], us)
        r["lastAt"] = max(r["lastAt"], at)
    for r in groups.values():
        r["lastAt"] = stamp(r["lastAt"] / 1e6)
        r["totalMs"] /= 1000
        r["avgMs"] = r["totalMs"] / r["count"]
        r["maxMs"] /= 1000
    return list(groups.values())


def open_db(path):
    db = sqlite3.connect(path, timeout=1)
    db.executescript(
        """
    PRAGMA journal_mode=WAL;
    PRAGMA synchronous=FULL;
    CREATE TABLE IF NOT EXISTS samples(db,slot INTEGER,at REAL,payload,PRIMARY KEY(db,slot));
    CREATE TABLE IF NOT EXISTS trend(db,id,slot INTEGER,scans,writes,bytes,PRIMARY KEY(db,id,slot)) WITHOUT ROWID;
    CREATE INDEX IF NOT EXISTS expire ON trend(slot);
    CREATE TABLE IF NOT EXISTS sized(db,slot INTEGER,PRIMARY KEY(db,slot));
    CREATE TABLE IF NOT EXISTS events(db,epoch,seq INTEGER,at INTEGER,fingerprint,us INTEGER,template,
       PRIMARY KEY(db,epoch,seq));
    CREATE INDEX IF NOT EXISTS times ON events(db,at);
    CREATE TABLE IF NOT EXISTS water(db PRIMARY KEY,epoch,seq INTEGER,at INTEGER,drops INTEGER);
    CREATE TABLE IF NOT EXISTS interrupted(db PRIMARY KEY,at INTEGER);
    CREATE TABLE IF NOT EXISTS gaps(db,start INTEGER,finish INTEGER);
    """
    )
    return db


def cursor(db, name):
    return db.execute("SELECT epoch,seq FROM water WHERE db=?", (name,)).fetchone() or (
        "",
        0,
    )


def ingest(db, name, batch, at):
    """Last record is an atomic high watermark (duration zero, final field = losses)."""
    if not batch:
        return
    epoch, seq, _, _, _, drops = batch[-1]
    if drops >= 2**63:
        drops = -1  # uint64 wrap sentinel from ring reader
    prior = db.execute(
        "SELECT epoch,seq,at,drops FROM water WHERE db=?", (name,)
    ).fetchone()
    with db:
        if prior and epoch == prior[0] and (seq < prior[1] or at <= prior[2]):
            return
        if (
            not prior
            or prior[0] != epoch
            or drops < 0
            or prior[3] != drops
            or at - prior[2] > 15000000
        ):
            db.execute(
                "INSERT INTO gaps VALUES(?,?,?)", (name, prior[2] if prior else 0, at)
            )
        for boot, n, t, key, us, kind in batch:
            if us < 1000000:
                continue
            template = {
                1: "SELECT …",
                2: "UPDATE …",
                3: "INSERT …",
                4: "DELETE …",
                5: "MERGE …",
            }.get(kind)
            db.execute(
                "INSERT OR IGNORE INTO events VALUES(?,?,?,?,?,?,?)",
                (name, boot, n, t, key, us, template),
            )
        db.execute("DELETE FROM interrupted WHERE db=?", (name,))
        db.execute(
            "INSERT OR REPLACE INTO water VALUES(?,?,?,?,?)",
            (name, epoch, seq, at, drops),
        )


def sample(db, name, slot, at, rows):
    """Mark continuity on write. A window needs only both endpoints and selected trend."""
    with db:
        prev = db.execute(
            "SELECT payload,at FROM samples WHERE db=? AND slot=?", (name, slot - 60)
        ).fetchone()
        before = json.loads(prev[0]) if prev and prev[1] < at else {}
        current = {}
        for leaf in rows:
            key = leaf["tableId"]
            row = current.setdefault(
                key,
                dict(
                    name=leaf["name"],
                    schema=leaf["schema"],
                    tableId=key,
                    leaves={},
                    rows=0,
                    since=slot,
                ),
            )
            if leaf.get("unsupported"):
                row["unsupported"] = True
                row["rows"] = None
                row["leaves"] = {}
                continue
            row["leaves"][leaf["epoch"] + "#" + leaf["leaf"]] = leaf["counters"]
            row["rows"] = (
                None
                if None in (row["rows"], leaf["rows"])
                else row["rows"] + leaf["rows"]
            )
            if "bytes" in leaf:
                for k in ("bytes", "dataBytes", "indexBytes"):
                    row[k] = row.get(k, 0) + leaf[k]
        trends = []
        for key, row in current.items():
            old = before.get(key, {})
            delta, _ = activity(
                [(slot - 60, old.get("leaves", {})), (slot, row["leaves"])], 1
            )
            if delta is not None:
                row["since"] = old["since"]
            span = (at - prev[1]) / 60 if prev else None
            trends.append(
                (
                    name,
                    key,
                    slot,
                    sum(delta[:2]) / span if delta else None,
                    sum(delta[2:]) / span if delta else None,
                    row.get("bytes"),
                )
            )
        inserted = db.execute(
            "INSERT OR IGNORE INTO samples VALUES(?,?,?,?)",
            (name, slot, at, json.dumps(current, separators=(",", ":"))),
        )
        if inserted.rowcount:
            db.executemany("INSERT INTO trend VALUES(?,?,?,?,?,?)", trends)
            if rows and "bytes" in rows[0]:
                db.execute("INSERT INTO sized VALUES(?,?)", (name, slot))
