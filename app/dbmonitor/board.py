"""Read-only projections for both monitoring entry points."""

import json
from datetime import datetime
from monitor import activity, capacity, slow, stamp

WINDOWS = {"15m": 15, "1h": 60, "24h": 1440}
SORTS = {
    "table": dict(
        bytes="bytes",
        rows="rows",
        growth="growth",
        scans="scansPerMin",
        writes="writesPerMin",
    ),
    "slow": dict(total="totalMs", max="maxMs"),
}
FIELDS = ("seqScan", "idxScan", "inserted", "updated", "deleted")
SIZE = ("dataBytes", "indexBytes", "bytes")
RATE = ("scansPerMin", "writesPerMin")
VALID = {
    "window",
    "database",
    "end",
    "tableId",
    "tablePage",
    "slowPage",
    "tableOrder",
    "slowOrder",
    "tableSort",
    "slowSort",
}


def require(ok):
    if not ok:
        raise ValueError("invalid filter")


def page(rows, kind, q):
    sorts = SORTS[kind]
    key = q.get(kind + "Sort", next(iter(sorts)))
    order = q.get(kind + "Order", "desc")
    n = q.get(kind + "Page", 1)
    require(
        key in sorts
        and order in ("asc", "desc")
        and type(n) == int
        and 1 <= n <= 100000
    )
    field = sorts[key]
    rows.sort(key=lambda r: r.get("tableId") or r.get("fingerprint"))
    rows.sort(
        key=lambda r: (
            r[field] is None,
            (r[field] or 0) * (-1 if order == "desc" else 1),
        )
    )
    return rows[50 * (n - 1) : 50 * n]


def status(at, start, end, gaps):
    state = "unavailable" if at is None else "partial" if gaps else "ok"
    return dict(
        state=state,
        reason={"ok": "", "partial": "GAP", "unavailable": "NO_SAMPLE"}[state],
        sampledAt=stamp(at) if at is not None else None,
        coveredFrom=stamp(start),
        coveredTo=stamp(end),
        gaps=[[stamp(a), stamp(b)] for a, b in gaps],
    )


def read(db, names, q, now):
    require(isinstance(q, dict) and not set(q) - VALID)
    name = q.get("database", names[0])
    window = q.get("window", "15m")
    require(name in names and window in WINDOWS)
    minutes = WINDOWS[window]
    end = now
    if "end" in q:
        dt = datetime.fromisoformat(q["end"].replace("Z", "+00:00"))
        require(dt.tzinfo and dt.utcoffset().total_seconds() == 0)
        end = dt.timestamp()
        require(now - 26 * 3600 + minutes * 60 <= end <= now + 0.01)
    start = end - minutes * 60
    slot = int(end) // 60 * 60
    # Use the last closed sampling slot. A job still running may lag one minute.
    last = db.execute(
        "SELECT max(slot) FROM samples WHERE db=? AND slot<=? AND at<=?",
        (name, slot, end),
    ).fetchone()[0]
    if last == slot - 60 and end - slot < 35:
        slot = last
    first = slot - minutes * 60
    samples = dict(
        db.execute(
            "SELECT slot,at FROM samples WHERE db=? AND slot BETWEEN ? AND ? AND at<=? ORDER BY slot",
            (name, first, slot, end),
        )
    )

    def fetch(t):
        if t not in samples:
            return {}
        return json.loads(
            db.execute(
                "SELECT payload FROM samples WHERE db=? AND slot=?", (name, t)
            ).fetchone()[0]
        )

    current = fetch(last)
    initial = fetch(first)
    sized = [
        t
        for (t,) in db.execute(
            "SELECT slot FROM sized WHERE db=? AND slot BETWEEN ? AND ? ORDER BY slot",
            (name, first, slot),
        )
        if t in samples and start <= samples[t] <= end
    ]
    sizes = {}
    for t in sorted(set(sized[:1] + sized[-1:])):
        for key, row in fetch(t).items():
            if row.get("unsupported"):
                continue
            sizes.setdefault(key, {})[samples[t]] = {k: row[k] for k in SIZE}
    if "tableId" in q:
        require(q["tableId"] in current or not current)
    gaps = []
    for t in range(first, slot + 1, 60):
        if t not in samples:
            if gaps and gaps[-1][1] == t:
                gaps[-1] = (gaps[-1][0], t + 60)
            else:
                gaps.append((t, t + 60))
    gaps = [(a, min(b, end)) for a, b in gaps]
    latest = max(samples.values(), default=None)
    duration = (samples.get(slot, 0) - samples.get(first, 0)) / 60
    incomplete = False
    trend = []
    for key, row in current.items():
        history = list(sizes.get(key, {}).items())
        row.update(history[-1][1] if history else dict.fromkeys(SIZE))
        row["growth"] = capacity([(t, s["bytes"]) for t, s in history])
        before = initial.get(key, {}).get("leaves", {})
        after = row.pop("leaves")
        since = row.pop("since")
        totals = None
        if not gaps and since <= first and duration > 0:
            totals, _ = activity([(0, before), (60, after)], 1)
        incomplete |= totals is None
        row.update(zip(FIELDS, totals or [None] * 5))
        row.update(
            scansPerMin=sum(totals[:2]) / duration if totals else None,
            writesPerMin=sum(totals[2:]) / duration if totals else None,
            sampledAt=stamp(history[-1][0]) if history else None,
            growthFrom=stamp(history[0][0]) if len(history) > 1 else None,
        )
        if key == q.get("tableId"):
            for t, x, y, b in db.execute(
                "SELECT slot,scans,writes,bytes FROM trend WHERE db=? AND id=? AND slot BETWEEN ? AND ? ORDER BY slot",
                (name, key, first, slot),
            ):
                if t > min(samples) and t in samples:
                    trend.append(dict(at=stamp(t), scansPerMin=x, writesPerMin=y))
                if b is not None and t in samples and samples[t] >= start:
                    trend.append(dict(at=stamp(samples[t]), bytes=str(b)))
    cap_at = max((t for h in sizes.values() for t in h), default=None)
    cap_gaps = (
        [] if cap_at is not None and end - cap_at <= 335 else [(cap_at or start, end)]
    )
    data = dict(
        databases=names,
        database=name,
        start=stamp(start),
        end=stamp(end),
        updatedAt=stamp(now),
        thresholdMs=1000,
        trend=trend,
        tableTotal=len(current),
        capacity=status(cap_at, start, end, cap_gaps),
        activity=status(latest, first, slot, gaps),
    )
    if any(r.get("unsupported") for r in current.values()):
        data["capacity"].update(state="partial", reason="UNSUPPORTED_CHUNKS")
    if samples:
        data["activity"].update(
            coveredFrom=stamp(min(samples.values())), coveredTo=stamp(latest)
        )
    if incomplete and not gaps:
        data["activity"].update(state="partial", reason="COUNTERS")
    ranked = list(current.values())
    if q.get("tableSort") in ("scans", "writes"):
        ranked = [r for r in ranked if r["scansPerMin"] is not None]
    data["tableTotal"] = len(ranked)
    data["tables"] = page(ranked, "table", q)
    for row in data["tables"]:
        for k in SIZE + FIELDS + ("growth", "rows"):
            if row[k] is not None:
                row[k] = str(row[k])
    a, b = round(start * 1e6), round(end * 1e6)
    water = db.execute("SELECT at FROM water WHERE db=?", (name,)).fetchone()
    until = max(a, min(b, water[0])) if water else a
    missing = [
        (max(a, l) / 1e6, min(r, b) / 1e6)
        for l, r in db.execute(
            "SELECT start,finish FROM gaps WHERE db=? AND finish>? AND start<?",
            (name, a, b),
        )
    ]
    interrupted = db.execute(
        "SELECT at FROM interrupted WHERE db=?", (name,)
    ).fetchone()
    if until < b - 15000000 or (interrupted and interrupted[0] < b):
        missing.append((max(a, until) / 1e6, end))
    rows = slow(
        db.execute(
            "SELECT at,fingerprint,us,template FROM events WHERE db=? AND at>=? AND at<?",
            (name, a, until),
        ),
        a,
        until,
    )
    data.update(
        slow=status(water[0] / 1e6 if water else None, start, until / 1e6, missing),
        slowTotal=len(rows),
        slowRows=page(rows, "slow", q),
    )
    return data


def metrics(data, field):
    if field == "catalog":
        return [
            (
                {
                    "table": r["schema"] + "." + r["name"],
                    "id": r["tableId"],
                    "state": "unsupported" if r.get("unsupported") else "ok",
                },
                1,
            )
            for r in data["tables"]
        ]
    if field in SIZE + RATE + FIELDS + ("growth", "rows"):
        return [
            (
                {"table": r["schema"] + "." + r["name"], "id": r["tableId"]},
                float(r[field]),
            )
            for r in data["tables"]
            if r.get(field) is not None
        ]
    if field in ("totalMs", "avgMs", "maxMs", "count", "lastAt"):
        return [
            (
                {"fingerprint": r["fingerprint"], "template": r["template"] or ""},
                (
                    datetime.fromisoformat(r[field].replace("Z", "+00:00")).timestamp()
                    * 1000
                    if field == "lastAt"
                    else r[field]
                ),
            )
            for r in data["slowRows"]
        ]
    if field == "state":
        return [
            (
                {
                    "section": k,
                    "state": data[k]["state"],
                    "sample": data[k]["sampledAt"] or "",
                },
                int(data[k]["state"] == "ok"),
            )
            for k in ("capacity", "activity", "slow")
        ]
    raise ValueError("unknown metric")
