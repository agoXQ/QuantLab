"""Fresh, bounded object backup on a separate filesystem from the destination."""
import datetime
import hashlib
import io
import json
import os
import re
import stat
import subprocess as sp
from contextlib import contextmanager
from pathlib import Path

TARGET = Path("/srv/quantlab-data/pg-market/space")
BACKUPS = Path("/opt/quantlab/backups")
TABLES = {
    "daily_price": "idx_daily_price_symbol_date",
    "sector_member": "idx_sector_member_chart_day_cover",
    "stock_daily_metric": "idx_stock_daily_metric_symbol_date",
}


CONTAINER = "quantlab-production-postgresql-1"
DB = ["-w", "-U", "quantlab", "-d", "quantlab_market_data"]
MAX_BYTES = 3 * 2**30
CHUNK = 1024 * 1024


def _require(ok, reason):
    if not ok:
        raise ValueError(reason)


def _command(*args):
    # Both COPY streams must visit heap blocks in the same order.
    settings = ("-c synchronize_seqscans=off -c max_parallel_workers_per_gather=0 "
                "-c TimeZone=UTC -c DateStyle=ISO,YMD -c extra_float_digits=3 "
                "-c default_transaction_read_only=on -c lock_timeout=2s")
    return ["docker", "exec", "-i", "-e", "PGOPTIONS=" + settings, CONTAINER, *args]


@contextmanager
def _stream(*cmd, stdin=sp.DEVNULL):
    with sp.Popen(_command(*cmd), stdin=stdin, stdout=sp.PIPE) as p:
        try:
            yield p.stdout
            if p.wait(timeout=30):
                raise ValueError("incomplete database stream: " + cmd[0])
        finally:
            if p.poll() is None:
                p.kill()


def _sync(path):
    fd = os.open(path, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
    try:
        os.fsync(fd)
    finally:
        os.close(fd)


def _location(path):
    _require(path.is_absolute() and path.resolve() == path and BACKUPS in path.parents,
             "invalid backup path")
    _require(path.parent.stat().st_dev == BACKUPS.stat().st_dev != TARGET.stat().st_dev,
             "backup device collides with target")


def _write(path, reader, cap):
    """Only remove a partial output if it is the inode just created here."""
    digest, size = hashlib.sha256(), 0
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600)
    opened = os.fstat(fd)
    try:
        with os.fdopen(fd, "wb") as f:
            for chunk in iter(lambda: reader.read(CHUNK), b""):
                size += len(chunk)
                _require(size <= cap, "backup size limit")
                digest.update(chunk)
                f.write(chunk)
            _require(size, "empty backup")
            f.flush()
            os.fsync(f.fileno())
        return {"bytes": size, "sha256": digest.hexdigest()}
    except BaseException:
        if os.path.samestat(opened, path.lstat()):
            path.unlink()
        raise


def _open(path):
    st = path.lstat()
    _require(stat.S_ISREG(st.st_mode) and stat.S_IMODE(st.st_mode) == 0o600
             and st.st_uid == os.geteuid() and st.st_nlink == 1
             and st.st_dev == path.parent.stat().st_dev, "unsafe file permissions")
    f = os.fdopen(os.open(path, os.O_RDONLY | os.O_NOFOLLOW), "rb")
    if not os.path.samestat(st, os.fstat(f.fileno())):
        f.close()
        raise ValueError("backup replaced")
    return f


def _readback(path):
    digest, size = hashlib.sha256(), 0
    with _open(path) as f:
        for chunk in iter(lambda: f.read(CHUNK), b""):
            digest.update(chunk)
            size += len(chunk)
    return {"bytes": size, "sha256": digest.hexdigest()}


def _check_toc(toc, schema):
    entries = [line.split()[3:] for line in toc.splitlines()
               if re.match(r"^\d+;\s+\d+\s+\d+\s", line)]

    def has(*parts):
        return sum(entry[:-1] == list(parts) for entry in entries) == 1

    for name, index in TABLES.items():
        _require(has("TABLE", "market_ingest", name), "missing table " + name)
        _require(has("CONSTRAINT", "market_ingest", name, name + "_pkey"),
                 "missing primary key " + name)
        _require(has("INDEX", "market_ingest", index), "missing index " + index)
        if not schema:
            _require(has("TABLE", "DATA", "market_ingest", name), "missing COPY " + name)
    if schema:
        _require(has("SCHEMA", "-", "market_ingest") and
                 all(has("VIEW", "breadth_feed", t) for t in ("daily_price", "sector_member")),
                 "missing dependent schema or view")


def _check_digest(snapshot, proof, digest, decoded):
    _require(snapshot == proof["snapshot"], "snapshot mismatch")
    _require(re.fullmatch(r"[1-9]\d*:-?\d+", digest)
             and proof["rows"] == int(digest.split(":")[0])
             and decoded == (proof["rows"], proof["hash"]), "COPY content mismatch")


def _check_archive(path, schema):
    with _open(path) as f:
        toc = sp.check_output(_command("pg_restore", "--list"), stdin=f, timeout=90)
        _check_toc(toc.decode("utf8"), schema)
    # Decode without a destination database. No SQL in the dump is executed.
    result = {}
    with _open(path) as f, _stream("pg_restore", "--file=-", stdin=f) as stream:
        for line in stream:
            if not line.startswith(b"COPY "):
                continue
            match = re.fullmatch(rb"COPY market_ingest\.(\w+) \(.*\) FROM stdin;\n", line)
            _require(match and not schema, "unexpected COPY")
            table = match.group(1).decode("ascii")
            _require(table in TABLES and table not in result, "wrong or repeated table")
            h, rows = hashlib.sha256(), 0
            for row in stream:
                if row == b"\\.\n":
                    break
                h.update(row)
                rows += 1
            else:
                raise ValueError("unterminated COPY")
            result[table] = rows, h.hexdigest()
    _require(set(result) == (set() if schema else set(TABLES)), "missing data segment")
    return result


@contextmanager
def _snapshot():
    # Hold the exporting transaction open until both pg_dumps and all COPYs finish.
    cmd = _command("psql", "-XqAt", "-v", "ON_ERROR_STOP=1", *DB)
    with sp.Popen(cmd, stdin=sp.PIPE, stdout=sp.PIPE, text=True) as p:
        try:
            p.stdin.write("BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;\n"
                          "SET LOCAL idle_in_transaction_session_timeout='15min';\n"
                          "SELECT pg_export_snapshot();\n")
            p.stdin.flush()
            snap = p.stdout.readline().strip()
            _require(re.fullmatch(r"[0-9A-Fa-f]+-[0-9A-Fa-f]+-\d+", snap), "snapshot export")
            yield snap
            p.stdin.write("ROLLBACK;\n\\q\n")
            p.stdin.close()
            _require(p.wait(timeout=15) == 0, "snapshot lost")
        finally:
            if p.poll() is None:
                p.kill()


def _at_snapshot(snap):
    return ("BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY; "
            f"SET TRANSACTION SNAPSHOT '{snap}'; ")


def _layout(snap):
    names = ",".join("'" + name + "'" for name in TABLES)
    query = f"""
        WITH targets AS (
            SELECT oid FROM pg_class
             WHERE relnamespace='market_ingest'::regnamespace AND relname IN ({names})
        )
        SELECT json_object_agg(c.relname, json_build_object(
          'oid', c.oid::int, 'owner', pg_get_userbyid(c.relowner),
          'tablespace', s.spcname, 'kind', c.relkind))
        FROM pg_class c
        JOIN pg_database d ON d.datname=current_database()
        JOIN pg_tablespace s ON s.oid=coalesce(nullif(c.reltablespace, 0), d.dattablespace)
        WHERE c.oid IN (SELECT oid FROM targets)
           OR c.oid IN (SELECT indexrelid FROM pg_index WHERE indrelid IN (SELECT oid FROM targets));
    """
    cmd = _command("psql", "-XqAt", "-v", "ON_ERROR_STOP=1", *DB, "-c",
                   _at_snapshot(snap) + query + "COMMIT;")
    layout = json.loads(sp.check_output(cmd, stdin=sp.DEVNULL, timeout=30))
    _check_layout(layout)
    return layout


def _check_layout(layout):
    expected = {name: "r" for name in TABLES}
    expected.update({idx: "i" for idx in TABLES.values()})
    expected.update({name + "_pkey": "i" for name in TABLES})
    _require(isinstance(layout, dict) and set(TABLES).issubset(layout), "missing table")
    _require(set(expected).issubset(layout), "missing index")
    _require(set(layout) == set(expected), "unexpected index")
    for name, entry in layout.items():
        _require(entry["kind"] == expected[name] and entry["tablespace"] in ("pg_default", "ql_market")
                 and entry["owner"] and entry["oid"] > 0, "role/tablespace drift")


def _reference(snap, name):
    sql = _at_snapshot(snap)
    psql = _command("psql", "-XqAt", "-v", "ON_ERROR_STOP=1", *DB, "-c")
    digest = sp.check_output([*psql, sql + "SELECT count(*)::text||':'||"
                              "coalesce(sum(hashtextextended(r::text,42)::numeric),0)::text "
                              f"FROM market_ingest.{name} r; COMMIT;"],
                             stdin=sp.DEVNULL, timeout=480, text=True).strip()
    h, rows = hashlib.sha256(), 0
    with _stream("psql", "-XqAt", "-v", "ON_ERROR_STOP=1", *DB, "-c",
                 sql + f"COPY market_ingest.{name} TO STDOUT; COMMIT;") as f:
        for chunk in iter(lambda: f.read(CHUNK), b""):
            h.update(chunk)
            rows += chunk.count(b"\n")
    return digest, {"snapshot": snap, "rows": rows, "hash": h.hexdigest()}


def verify(path: Path) -> dict:
    """Recheck immutable archive bytes. The caller pins manifest.json by SHA-256."""
    _location(path)
    st = path.lstat()
    _require(stat.S_ISDIR(st.st_mode) and stat.S_IMODE(st.st_mode) == 0o700
             and st.st_uid == os.geteuid() and st.st_dev == BACKUPS.stat().st_dev,
             "unsafe directory permissions")
    with _open(path / "manifest.json") as f:
        manifest = json.load(f)
    snap = manifest["snapshot"]
    _check_layout(manifest["layout"])
    _require(manifest["version"] == 1 and manifest["database"] == "quantlab_market_data"
             and set(manifest["digests"]) == set(TABLES)
             and re.fullmatch(r"[0-9A-Fa-f]+-[0-9A-Fa-f]+-\d+", snap), "invalid manifest")
    for filename in ("core.dump", "schema.dump"):
        _require(_readback(path / filename) == manifest["files"][filename],
                 "backup checksum mismatch")
    for t in TABLES:
        _check_digest(snap, manifest["reference"][t], manifest["digests"][t],
                      tuple(manifest["decoded"][t]))
    return manifest["digests"]


def create(path: Path, cap: int) -> dict:
    _location(path)
    _require(type(cap) is int and 0 < cap <= MAX_BYTES, "invalid backup limit")
    path.mkdir(mode=0o700)
    _sync(path.parent)
    _require(path.stat().st_dev == BACKUPS.stat().st_dev, "unexpected device")
    files, digests, reference = {}, {}, {}
    with _snapshot() as snapshot:
        layout = _layout(snapshot)
        when = datetime.datetime.now(datetime.timezone.utc).isoformat()
        selected = ["--table=market_ingest." + t for t in TABLES]
        for filename, flags in (("schema.dump", ["--schema-only"]), ("core.dump", selected)):
            with _stream("pg_dump", *DB, "-Fc", "-Z4", "--lock-wait-timeout=2s",
                         "--snapshot=" + snapshot, *flags) as src:
                result = _write(path / filename, src, cap)
                files[filename] = result
                cap -= result["bytes"]
        for name in TABLES:
            digests[name], reference[name] = _reference(snapshot, name)

    _check_archive(path / "schema.dump", True)
    decoded = _check_archive(path / "core.dump", False)
    for t in TABLES:
        _check_digest(snapshot, reference[t], digests[t], decoded[t])
    for filename, meta in files.items():
        _require(_readback(path / filename) == meta, "readback checksum mismatch")

    manifest = dict(version=1, database="quantlab_market_data", snapshot=snapshot,
                    captured_utc=when, digests=digests, reference=reference, decoded=decoded,
                    layout=layout, files=files)
    # Only a complete, independently decoded backup receives a manifest.
    raw = json.dumps(manifest, sort_keys=True).encode("ascii") + b"\n"
    _write(path / "manifest.json", io.BytesIO(raw), cap)
    _sync(path)
    return digests
