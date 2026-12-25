"""Reproducible local window read budget on synthetic data only."""

import sys, time, tempfile, statistics
import board, monitor
from pathlib import Path


def measure(n, minutes, repeats):
    with tempfile.TemporaryDirectory() as tmp:
        db = monitor.open_db(tmp + "/bench.db")
        now = minutes * 60
        for i in range(minutes + 1):
            rows = [
                dict(
                    tableId=str(k),
                    name="trades" + str(k),
                    schema="public",
                    epoch="boot",
                    leaf=str(k),
                    rows=k,
                    counters=[i, 2 * i, 3 * i, 0, 0],
                )
                for k in range(n)
            ]
            if i % 5 == 0:
                for row in rows:
                    row.update(bytes=i + 200, indexBytes=10, dataBytes=i + 190)
            monitor.sample(db, "db", i * 60, i * 60, rows)
        db.executemany(
            "insert into events values(?,?,?,?,?,?,?)",
            (
                (
                    "db",
                    "e",
                    k,
                    now * 1000000 - 1 - k,
                    str(k % 1000),
                    1000000,
                    "SELECT …",
                )
                for k in range(100000)
            ),
        )
        db.execute("insert into water values('db','e',100000,?,0)", (now * 1000000,))
        db.commit()
        results = []
        for i in range(repeats):
            before = time.perf_counter()
            data = board.read(
                db,
                ["db"],
                dict(window={15: "15m", 60: "1h", 1440: "24h"}[minutes], tableId="1"),
                now,
            )
            results.append(time.perf_counter() - before)
            assert data["tableTotal"] == n and data["slowTotal"] == 1000
            assert data["tables"][0]["scansPerMin"] == 3
            assert len(data["trend"]) >= minutes
        p95 = statistics.quantiles(results, n=100, method="inclusive")[94]
        print(
            "tables",
            n,
            "minutes",
            minutes,
            "p95",
            p95,
            "bytes",
            sum(p.stat().st_size for p in Path(tmp).iterdir()),
        )
        assert p95 < 2


if __name__ == "__main__":
    measure(*map(int, sys.argv[1:]))
