"""SQL for the approved PG16 objects. The caller owns sessions, budgets and receipts."""
from datetime import date
import re

TABLES = {17073: "stock_daily_metric", 17064: "daily_price", 17118: "sector_member"}
TOAST = {17073: 17076, 17064: 17068, 17118: 17121}
# Index OID -> parent, name, pg_get_indexdef suffix. Primary keys are unique.
INDEXES = {
    17078: (17073, "stock_daily_metric_pkey", "(source, trade_date, ts_code)"),
    17080: (17073, "idx_stock_daily_metric_symbol_date", "(source, ts_code, trade_date DESC)"),
    17070: (17064, "daily_price_pkey", "(source, dataset, trade_date, ts_code)"),
    17072: (17064, "idx_daily_price_symbol_date", "(source, dataset, ts_code, trade_date DESC)"),
    17123: (17118, "sector_member_pkey", "(source, trade_date, ts_code, con_code)"),
    18721: (17118, "idx_sector_member_chart_day_cover",
            "(con_code, trade_date, source, ts_code) WHERE (source = 'daoshare'::text)"),
}
STEPS = ((17078, 17080, 17073), (17070, 17072, 17064), (18721,), (17123,), (17118,))


def _layout(prefix):
    if type(prefix) is not int or not 0 <= prefix <= len(STEPS):
        raise ValueError("invalid prefix")
    return {oid: 25822 if n < prefix else 1663 for n, group in enumerate(STEPS) for oid in group}


def position(placed: dict[int, int]) -> int:
    """Recognize only exact committed prefixes, including the two split-index states."""
    for prefix in range(6):
        if placed == _layout(prefix):
            return prefix
    raise ValueError("unknown placement")


_SETTINGS = """
SET LOCAL search_path = pg_catalog;
SET LOCAL DateStyle = 'ISO, YMD';
SET LOCAL TIME ZONE 'UTC';
SET LOCAL lock_timeout = '2s';
SET LOCAL statement_timeout = '8min';
SET LOCAL max_parallel_workers_per_gather = 0;
"""
_TARGET = """
IF current_database() <> 'quantlab_market_data'
 OR NOT EXISTS (SELECT 1 FROM pg_database WHERE datname=current_database()
                  AND oid=16385 AND dattablespace=1663)
 OR current_setting('server_version_num')::int / 10000 <> 16
 OR current_setting('server_encoding') <> 'UTF8'
 OR pg_is_in_recovery()
 OR NOT EXISTS (SELECT 1 FROM pg_tablespace WHERE spcname='ql_market'
                 AND oid=25822 AND pg_tablespace_location(oid)='/ql-market/space')
THEN RAISE EXCEPTION 'target mismatch'; END IF;
"""


def _catalog(prefix):
    # TOAST and its single index must follow the heap at each intermediate step.
    layout = _layout(prefix)
    rows = []
    for oid, name in TABLES.items():
        rows.append(f"({oid}, '{name}', {layout[oid]}, {TOAST[oid]}, NULL::text)")
    for oid, (parent, idx, suffix) in INDEXES.items():
        unique = "UNIQUE " if idx.endswith("_pkey") else ""
        definition = (f"CREATE {unique}INDEX {idx} ON market_ingest.{TABLES[parent]} "
                      f"USING btree {suffix}").replace("'", "''")
        rows.append(f"({oid}, '{idx}', {layout[oid]}, {parent}, '{definition}')")
    return f"""
IF NOT (
 WITH expected(id,nm,space,related,definition) AS (VALUES {','.join(rows)}),
 actual AS (
    SELECT e.*, c.oid, c.reltoastrelid
    FROM expected e JOIN pg_class c ON c.oid=e.id
    LEFT JOIN pg_index i ON i.indexrelid=c.oid
    WHERE c.relnamespace='market_ingest'::regnamespace AND c.relname=e.nm
      AND c.relpersistence='p' AND NOT c.relispartition
      AND CASE WHEN e.definition IS NULL THEN
        c.relkind='r' AND c.reltoastrelid=e.related
        AND (SELECT count(*) FROM pg_index WHERE indrelid=c.oid)=2
      ELSE c.relkind='i' AND i.indrelid=e.related
        AND i.indisvalid AND i.indisready AND i.indislive
        AND i.indisprimary=(right(e.nm,5)='_pkey')
        AND pg_get_indexdef(c.oid)=e.definition
      END
 ),
 aux AS (
    SELECT t.oid AS toast_oid, j.oid AS idx_oid, a.space
    FROM actual a JOIN pg_class t ON t.oid=a.reltoastrelid
    JOIN pg_index i ON i.indrelid=t.oid JOIN pg_class j ON j.oid=i.indexrelid
    WHERE t.relkind='t' AND j.relkind='i' AND i.indisvalid AND i.indisready AND i.indislive
      AND (SELECT count(*) FROM pg_index WHERE indrelid=t.oid)=1
 ),
 required AS (
    SELECT oid,space FROM actual
    UNION ALL SELECT toast_oid,space FROM aux
    UNION ALL SELECT idx_oid,space FROM aux
 )
 SELECT count(*)=15 FROM required r JOIN pg_class c ON c.oid=r.oid
 WHERE coalesce(nullif(c.reltablespace,0),1663)=r.space
   AND pg_relation_filepath(c.oid) =
     (CASE WHEN r.space=1663 THEN 'base/' ELSE 'pg_tblspc/' || r.space ||
       '/PG_16_202307071/' END) || 16385 || '/' || pg_relation_filenode(c.oid)
) THEN RAISE EXCEPTION 'catalog mismatch at prefix {prefix}'; END IF;
"""


def _witness(name, where=""):
    return f"""SELECT count(*)::text||':'||coalesce(sum(hashtextextended(r::text,42)::numeric),0)::text AS digest,
       min(trade_date) AS first_day, max(trade_date) AS last_day
       FROM market_ingest.{name} r {where}"""


def sql(step: int, reverse: bool, expected: dict[str, str]) -> str:
    if type(step) is not int or not 1 <= step <= 5 or type(reverse) is not bool:
        raise ValueError("invalid step or direction")
    if (not isinstance(expected, dict) or set(expected) != set(TABLES.values()) or
            any(not isinstance(v, str) or not re.fullmatch(r"[1-9][0-9]*:-?[0-9]+", v)
                for v in expected.values())):
        raise ValueError("incomplete backup witness")
    start, end = (step, step - 1) if reverse else (step - 1, step)
    space = "pg_default" if reverse else "ql_market"
    group = STEPS[step - 1]
    parent = group[0] if group[0] in TABLES else INDEXES[group[0]][0]
    name = TABLES[parent]
    commands = []
    for oid in reversed(group) if reverse else group:
        if oid in TABLES:
            target = "TABLE ONLY market_ingest." + TABLES[oid]
        else:
            target = "INDEX market_ingest." + INDEXES[oid][1]
        commands.append(f"ALTER {target} SET TABLESPACE {space};")
    return f"""
BEGIN;
{_SETTINGS}
SET LOCAL synchronous_commit = on;
DO $move$
DECLARE started timestamptz; acquired timestamptz; original record; changed record;
BEGIN
{_TARGET}
started := clock_timestamp();
LOCK TABLE ONLY market_ingest.{name} IN ACCESS EXCLUSIVE MODE NOWAIT;
acquired := clock_timestamp();
{_catalog(start)}
SELECT * INTO STRICT original FROM ({_witness(name)}) w;
IF original.digest IS DISTINCT FROM '{expected[name]}' THEN
 RAISE EXCEPTION 'data mismatch before step {step}';
END IF;
{chr(10).join(commands)}
{_catalog(end)}
SELECT * INTO STRICT changed FROM ({_witness(name)}) w;
IF original IS DISTINCT FROM changed THEN
 RAISE EXCEPTION 'data mismatch after step {step}';
END IF;
PERFORM set_config('ql_core.receipt', concat_ws('|',{step},{reverse},'{name}',changed.digest,
  changed.first_day,changed.last_day,round(extract(epoch FROM acquired-started)*1000),
  round(extract(epoch FROM clock_timestamp()-acquired)*1000)), true);
END $move$;
SELECT current_setting('ql_core.receipt');
COMMIT;
"""


def _date(text):
    if not isinstance(text, str) or date.fromisoformat(text).isoformat() != text:
        raise ValueError("invalid date boundary")
    return text


def verify_sql(prefix: int, prior=None) -> str:
    """Run on a fresh connection. Return exactly three lines with optional history cutoffs."""
    if prior is not None and (not isinstance(prior, dict) or set(prior) != set(TABLES.values())):
        raise ValueError("missing prior boundaries")
    reads, probes = [], []
    for name in TABLES.values():
        where = "" if prior is None else f"WHERE trade_date <= DATE '{_date(prior[name])}'"
        reads.append(f"SELECT '{name}', digest, first_day, last_day FROM ({_witness(name, where)}) summary;")
        dataset = " AND dataset='daily'" if name == "daily_price" else ""
        key = "con_code" if name == "sector_member" else "ts_code"
        probes.append(f"""
SELECT {key}, trade_date INTO STRICT sample FROM market_ingest.{name}
 WHERE source='daoshare'{dataset} ORDER BY trade_date DESC LIMIT 1;
PERFORM 1 FROM market_ingest.{name}
 WHERE source='daoshare'{dataset} AND {key}=sample.{key} AND trade_date=sample.trade_date LIMIT 1;
IF NOT FOUND THEN RAISE EXCEPTION 'missing {name} sample'; END IF;
""")
    return f"""
BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
{_SETTINGS}
DO $inspect$
DECLARE sample record;
BEGIN
{_TARGET}
{_catalog(prefix)}
PERFORM 1 FROM breadth_feed.daily_price LIMIT 1;
IF NOT FOUND THEN RAISE EXCEPTION 'empty daily_price view'; END IF;
PERFORM 1 FROM breadth_feed.sector_member LIMIT 1;
IF NOT FOUND THEN RAISE EXCEPTION 'empty sector_member view'; END IF;
SET LOCAL enable_seqscan = off;
{''.join(probes)}
END $inspect$;
SET LOCAL enable_seqscan = on;
{chr(10).join(reads)}
COMMIT;
"""


def _stats(text):
    rows = {}
    for line in text.splitlines():
        name, digest, first, last = line.split("|")
        if name in rows or not re.fullmatch(r"[1-9][0-9]*:-?[0-9]+", digest):
            raise ValueError("invalid receipt")
        rows[name] = (int(digest.split(":")[0]), _date(first), _date(last))
        if first > last:
            raise ValueError("inverted dates")
    if set(rows) != set(TABLES.values()):
        raise ValueError("incomplete receipt")
    return rows


def increment(before: str, after: str) -> bool:
    """New trading days on every table. Recheck old hashes separately using prior."""
    old, new = _stats(before), _stats(after)
    return all(new[t][0] > old[t][0] and new[t][1] == old[t][1] and new[t][2] > old[t][2]
               for t in old)
