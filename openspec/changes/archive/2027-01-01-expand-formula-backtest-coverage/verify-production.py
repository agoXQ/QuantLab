"""Generate aggregate evidence only. Never copy prices, names of users or account data."""
import json
import re
import sys
from collections import Counter
from pathlib import Path

base = Path(__file__).parent
events, oracle = map(Path, sys.argv[1:])
passed, late, accounts, observed = set(), {}, set(), set()
raw = Counter()
for line in events.open():
    item = json.loads(line)
    name = item.get("Test", "")
    assert item["Action"] not in {"fail", "skip"}, name
    if item["Action"] == "pass":
        passed.add(name)
    text = item.get("Output", "")
    if name == "TestRawBoards" and " raw " in text:
        raw[text.split(" raw ")[1].split()[0]] += 1
    if name.startswith("TestObservedThird/"):
        key = name.split("/")[1]
        if "LATE_PUBLICATION:" in text:
            late[key] = text.split("LATE_PUBLICATION:")[1].split(":")[0]
        if "direct=" in text:
            observed.add(key)
    if name.startswith("TestNewAccountReplay/") and "date=" in text:
        accounts.add(name.split("/")[1])
assert set("TestProductionSeries TestProductionFields TestDailyAudit TestObservedThird TestRawBoards TestNewAccountReplay TestIndexEvidenceBoundary TestPairedMarketQuotes TestDisclosureReport".split()) <= passed
assert len(late) == 23 and len(accounts) == 5 and len(observed) == 30
assert sum(raw[k] for k in late) == 149
annual = {r.split("|")[1]: r.split("|") for r in oracle.read_text().splitlines()}
assert len(annual) == 121
series = {"INDEX_CLOSE": (1770,1773), "MAINZSHQ": (367,370), "INDEXA": (141,370)}
rows = sorted((r.split("|") for r in (base/"daily-168.md").read_text().splitlines()
               if re.match(r"^\|[0-9]+\|",r)), key=lambda r:int(r[1]))
assert [int(r[1]) for r in rows] == list(range(1,169))
assert len(set(r[2] for r in rows)) == 168
result = ["# 3.8 逐函数核验 · 2026-12-28", "",
          "口径、样本日期及未覆盖范围见[第三轮核验](3.8-production-audit.md)。年度使用单股，五日使用单股池，全市场总额另核对全部样本。有成交表示已核对首笔成交日与开盘价。研究区间遇缺口重新建仓。", "",
          "|序号|函数|表达式|核对范围|结果或限制|","|---:|---|---|---|---|"]
totals = Counter()
for _, idx, key, expr, *_ in rows:
    if key in annual:
        a = annual[key]
        assert a[3] == "242/242" and "TestDailyAudit/"+key in passed
        expr = a[2]
        scope = "年度 242/242"
        note = "无成交" if a[5]=="无成交" else "有成交"
    elif key in series:
        assert "TestProductionSeries/"+expr.strip(chr(96)) in passed
        scope = "双源研究"
        n,total = series[key]
        note = f"{n}/{total} 日，缺口拒绝"
    elif key in late:
        assert raw[key] and "TestObservedThird/"+key in passed
        scope = "事后核算"
        note = f"{raw[key]} 日，缺当时可见的 {late[key]}"
    elif key in accounts:
        assert "TestNewAccountReplay/"+key in passed
        scope, note = "测试账户", "创建日复放，缺历史快照"
    elif key in observed:
        scope = "公司资料"
        note = "仅披露研究 1 日" if key in {"SPLIT","SPLITBARS","MAINBUSINESS"} else "直接 1 日"
    else:
        scope = "连续 5 日"
        note = "单股池" if key != "TOTALHQINFO" else "逐日核对全市场证券集合"
        if key=="LIMIT_UP_COUNT":
            note += "，仅零值"
    if key in series or scope=="连续 5 日":
        assert "TestProductionFields/"+expr.strip(chr(96)) in passed, key
    totals[scope] += 1
    result.append(f"|{idx}|{key}|{expr}|{scope}|{note}|")
assert sorted(totals.values()) == [3,5,7,11,21,121]
print(totals)
(base/"production-168.md").write_text("\n".join(result)+"\n")

