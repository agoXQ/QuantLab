"""Read-only consistency checks for temporary public endpoint extracts.

Run with the disposable directory as cwd. Source files are JSON row arrays
named API-parameter(s). names.json is recover-szse-names.py output. This
script prints aggregates only and does not publish or certify any revision.
"""
import collections
import decimal
import glob
import hashlib
import json
from pathlib import Path

if not __debug__:
    raise RuntimeError("checks must be enabled")


def read(pattern):
    paths = sorted(glob.glob(pattern))
    assert paths, pattern
    return [row for path in paths
            for row in json.loads(Path(path).read_text(), parse_float=decimal.Decimal)]


days = {x["cal_date"] for x in read("trade_cal*") if str(x["is_open"]) == "1"}
assert (len(days), min(days), max(days)) == (1565, "20200102", "20260622")
for symbol in ["000001.SH", "000300.SH"]:
    rows = read("index_daily-" + symbol + "*")
    assert len(rows) == len(days) and {x["trade_date"] for x in rows} == days
    assert all(x["ts_code"] == symbol and x["close"] > 0 and x["amount"] is not None for x in rows)
    print(symbol, "observations", len(rows))

# Human-reviewed original listing and code-change notice. Confirm the exact
# documents before using their effective intervals. Never infer an announcement
# time from the end of the old interval or from today's security master.
for doc, digest in [
    ("listing300114.pdf", "b38208811871aa94759740400bdeff6be299b1677d4d513abac14d786326adee"),
    ("change300114.pdf", "dd68049c48df826848f361fd9e7b23dd20b6805144a2e5bc36e54db638611488"),
]:
    assert hashlib.sha256(Path(doc).read_bytes()).hexdigest() == digest
assert not read("namechange-300114.SZ")
changes = read("namechange-302132.SZ")
assert all(x["ts_code"] == "302132.SZ" for x in changes)
assert {(x["name"], x["start_date"], x["end_date"], x["ann_date"]) for x in changes} == {
    ("中航电测", "20100827", "20250216", None),
    ("中航成飞", "20250217", None, "20250107"),
    ("中航成飞", "20250217", None, "20250215"),
}
timeline = {}
for code in ["300750", "300114", "302132"]:
    expected = {d for d in days if code == "300750" or (code == "300114") == (d < "20250217")}
    names = collections.defaultdict(set)
    for x in read("bak_*-" + code + ".SZ-*"):
        assert x["ts_code"] == code + ".SZ" and x["name"]
        names[x["trade_date"]].add(x["name"])
    before = len(expected - names.keys())
    for page in read("names.json"):
        assert len(bytes.fromhex(page["digest"])) == 32
        for symbol, name in page["rows"]:
            if symbol == code:
                names[page["day"].replace("-", "")].add(name)
    assert all(len(v) == 1 for v in names.values())
    missing = sorted(expected - names.keys())
    print(code, len(expected), "before", before, "after", len(missing),
          "first", missing[:1], "outside", len(names.keys() - expected))
    if code == "300750":
        assert not missing
    else:
        label = "中航电测" if code == "300114" else "中航成飞"
        assert len(missing) == (11 if code == "300114" else 0)
        for d in expected:
            assert d not in timeline and (d not in names or names[d] == {label})
            timeline[d] = (code, label)
        print(code, "verified interval", len(expected), "added", len(missing))
assert timeline.keys() == days

listed = {x["ts_code"]: x["list_date"] for x in read("stock_basic*")
          if x["ts_code"].startswith("920") and x["list_date"] and x["list_date"] <= "20201231"}
expected = {(c, d) for c in listed for d in days if listed[c] <= d <= "20201231"}
assert (len(listed), len(expected)) == (38, 3294)
observed = {}
for api in ["daily_basic", "stk_factor_pro"]:
    batch = {}
    for x in read(api + "-*"):
        if not x["total_share"]:
            continue
        key = x["ts_code"], x["trade_date"]
        value = x["total_share"] * 10000
        assert key in expected and value > 0 and int(value) == value and key not in batch
        assert observed.get(key, value) == value
        batch[key] = value
    observed.update(batch)
    print(api, len(batch), "combined missing", len(expected - observed.keys()))
print("missing issuers", len({c for c, d in expected - observed.keys()}),
      "first day", min(d for c, d in expected - observed.keys()))

members = read("dc_member-20250627")
catalogue = read("dc_index-*")
assert all(x["trade_date"] == "20250627" for x in members + catalogue)
assert len({(x["ts_code"], x["con_code"]) for x in members}) == len(members)
actual = {x["ts_code"] for x in members}
labels = {x["ts_code"] for x in catalogue}
assert len(labels) == len(catalogue)
target = {x["con_code"] for x in members if x["ts_code"] == "BK0989.DC"}
assert target == {x["con_code"] for x in read("dc_member-BK0989.DC-20250627")}
print("boards", len(members), len(actual), len(labels), len(actual-labels), len(labels-actual), len(target))

segments = read("fina_mainbz-*")
periods = {(x["ts_code"], x["end_date"]) for x in segments}
dates = {(x["ts_code"], x["end_date"]) for x in read("disclosure*")
         if x["actual_date"] and x["actual_date"] <= "20260622"}
print("reports", len(segments), len(periods), len(periods & dates),
      collections.Counter(x["update_flag"] for x in segments))
print("distributions", len(read("dividend-*")), len(glob.glob("dividend-*")))

# Cross-check only the 21 known notices, without inferring versions, payee
# classes or a timestamp from a matching date. Keep unmatched rows in scope.
notices = Path(__file__).with_name("dividend-notices.md")
counts = collections.Counter()
for line in notices.read_text().splitlines():
    if not line.startswith("|20"):
        continue
    day, code, link, note, digest = line.strip("|").split("|")
    assert len(bytes.fromhex(digest.strip(chr(96)))) == 32
    published = link[1:11].replace("-", "")
    candidates = [r for r in read("dividend-" + day) if r["ts_code"].split(".")[0] == code]
    assert candidates and all(r["ex_date"] == day for r in candidates)
    counts["notices"] += 1
    counts["rows"] += len(candidates)
    counts["dated"] += sum(r["imp_ann_date"] == published for r in candidates)
    counts["absent"] += sum(not r["imp_ann_date"] for r in candidates)
    counts["same_date"] += all(r["imp_ann_date"] == published for r in candidates)
    counts["same_record"] += len({r["record_date"] for r in candidates}) == 1 and bool(candidates[0]["record_date"])
    counts["after"] += sum((r["end_date"] or "") > day for r in candidates)
    counts["consistent"] += len({(r["cash_div_tax"], r["stk_div"]) for r in candidates}) == 1
assert counts["notices"] == 21 and counts["rows"] == counts["absent"] + counts["dated"]
print("notice checks", dict(counts))
