"""Fail-closed production guards for the 2026-12 market move."""
import re
import os
import fcntl
from contextlib import contextmanager, ExitStack

UUID = "f7733b5a-2374-44ec-acc0-22eb0181085f"
# OID -> (relation, table OID, index definition)
OBJECTS = {
    17073: ('stock_daily_metric', 17073, ''),
    17064: ('daily_price', 17064, ''),
    17118: ('sector_member', 17118, ''),
    17078: ('stock_daily_metric_pkey', 17073, 'CREATE UNIQUE INDEX stock_daily_metric_pkey ON market_ingest.stock_daily_metric USING btree (source, trade_date, ts_code)'),
    17080: ('idx_stock_daily_metric_symbol_date', 17073, 'CREATE INDEX idx_stock_daily_metric_symbol_date ON market_ingest.stock_daily_metric USING btree (source, ts_code, trade_date DESC)'),
    17070: ('daily_price_pkey', 17064, 'CREATE UNIQUE INDEX daily_price_pkey ON market_ingest.daily_price USING btree (source, dataset, trade_date, ts_code)'),
    17072: ('idx_daily_price_symbol_date', 17064, 'CREATE INDEX idx_daily_price_symbol_date ON market_ingest.daily_price USING btree (source, dataset, ts_code, trade_date DESC)'),
    17123: ('sector_member_pkey', 17118, 'CREATE UNIQUE INDEX sector_member_pkey ON market_ingest.sector_member USING btree (source, trade_date, ts_code, con_code)'),
    18721: ('idx_sector_member_chart_day_cover', 17118, "CREATE INDEX idx_sector_member_chart_day_cover ON market_ingest.sector_member USING btree (con_code, trade_date, source, ts_code) WHERE (source = 'daoshare'::text)"),
}


STEPS = ((17073, 17078, 17080), (17064, 17070, 17072), (18721,), (17123,), (17118,))
GIB = 1 << 30
FLOOR = 10 * GIB
RESERVE = 512 << 20
TIMEOUT = 480
BUFFER = 180


def require(ok, reason):
    if not ok:
        raise ValueError(reason)


def catalog(db, uuid, rows):
    require(db == 16385 and uuid == UUID, "unexpected database/disk")
    require(len(rows) == len(OBJECTS) and {r[0] for r in rows} == set(OBJECTS), "object drift")
    for oid, name, owner, ddl, space, valid, size in rows:
        require((name, owner, ddl) == OBJECTS[oid], f"definition changed {oid}")
        require(space in (1663, 25822) and valid is True and size > 0, f"invalid {oid}")
    return {r[0]: r[4] for r in rows}


def authority(action, attempt, artifact, base, installed, observed):
    require(action in ("backup", "apply", "reverse", "verify", "preview", "cleanup"), "bad action")
    require(re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9_-]{0,47}", attempt), "bad attempt")
    for value in (artifact, base):
        require(re.fullmatch("[a-f0-9]{64}", value), "bad digest")
    require(artifact == installed and base == observed, "stale package or baseline")


def window(seconds, busy, load):
    require(seconds > TIMEOUT + BUFFER and not busy and load < 2.5, "maintenance conflict")


def watch(elapsed, system, data, falling_per_second):
    require(elapsed < TIMEOUT, "operation expired")
    require(min(system, data) > FLOOR + max(RESERVE, 3*falling_per_second), "disk pressure")


def volumes(sizes):
    return [sum(sizes[i] for i in group) for group in STEPS]


def budget(system, data, sizes, step, reverse):
    # A reverse operation must fit both the returning objects and new WAL.
    require(1 <= step <= 5, "invalid step")
    size = volumes(sizes)[step-1]
    watch(0, system - size*(2 if reverse else 1), data - (0 if reverse else size), 0)


def backup_cap(system, data, sizes):
    cap = 3 * GIB
    for size in volumes(sizes):
        cap = min(cap, system - size - FLOOR - RESERVE - 1)
        system += size
        data -= size
    require(cap > 0 and data > FLOOR + RESERVE, "insufficient round-trip budget")
    return cap


@contextmanager
def locked(paths):
    with ExitStack() as stack:
        for path in paths:
            fd = os.open(path, os.O_RDONLY | os.O_NOFOLLOW)
            stack.callback(os.close, fd)
            fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
            require(os.path.samestat(path.lstat(), os.fstat(fd)), "lock identity changed")
        yield
