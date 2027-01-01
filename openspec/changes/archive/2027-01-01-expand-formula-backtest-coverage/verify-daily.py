"""Build the dated matrix from the isolated runner and an independent daily oracle."""
import collections
import json
import re
import subprocess
import sys
from pathlib import Path

spec = Path(__file__).parent
repo, log = map(Path, sys.argv[1:])
raw = collections.defaultdict(dict)
prior = {}
accounts = {}
late = {}
observed = {}
proof = set()
for line in log.open():
    event = json.loads(line)
    name = event.get("Test", "")
    assert event["Action"] not in {"fail","skip"}, name
    if event["Action"] == "pass":
        proof.add(name)
    text = event.get("Output", "").strip()
    if name == "TestRawBoards" and " raw " in text:
        fn, day, val = text.split(" raw ")[1].split()
        assert day not in raw[fn]
        raw[fn][day] = val
    if name.startswith("TestNewAccountReplay/") and "date=" in text:
        accounts[name.split("/")[1]] = re.search(r"date=(\S+) value=(\S+)", text).groups()
    if name.startswith("TestObservedThird/"):
        fn = name.split("/")[1]
        if "LATE_PUBLICATION:" in text:
            late[fn] = text.split("LATE_PUBLICATION:")[1].split(":")[0]
        if "direct=" in text:
            observed[fn] = re.search(r"direct=(\S+) day=(\S+) code=(\S+) expr=(.+?) value=(\S+)",text).groups()
assert {"TestRawBoards","TestDailyAudit","TestObservedThird","TestWideContinuity","TestNewAccountReplay","TestHistoricalGaps"} <= proof
assert len(assigned := set(raw)&set(late)) == len(late) == 23
assert sum(len(raw[x]) for x in assigned)==149
assert len(accounts)==5 and len(observed)==30 and len(raw)==28
result = subprocess.check_output([sys.executable,repo/"app/backtest/testdata/audit_daily.py",log],text=True)
daily = {r.split("|")[1]:r for r in result.splitlines()}
records = [r.split("|") for r in (spec/"prd.md").read_text().splitlines() if re.match(r"^\|[0-9]+\|",r)]
assert len(records)==len({r[2] for r in records})==168
for phase in ("two","three"):
    for line in (repo/f"app/backtest/testdata/phase_{phase}.txt").read_text().splitlines():
        fn, _, expr = line.split(" ",2)
        prior[fn]=expr
out=["# 3.8 真实数据复算清单", "", "2026-12-28，隔离库。序号沿用 PRD v2。下表区分完整年度撮合、事后样本复算、新账户验证和未重跑。详见[本轮核验](3.8-followup.md)。", "",
     "年度列使用 688348 的 2024 年日线。正值日统计输出大于零，不代表买卖次数。成交按日期和开盘价记录。事后复算列最后一项为末个样本日期及输出值，不代表当日可用。迟到数据集列出本次预检在所查依赖中发现的迟到批次。", "",
     "|序号|函数|实际表达式|独立核对范围|正值日或证据|成交或样本结果|","|---:|---|---|---|---|---|"]
missing=[]
for r in records:
    i,n=r[1:3]
    if n in daily:
        out.append(f"|{i}"+daily[n].replace("242/242","年度 242/242"))
        continue
    expr=prior[n]
    if n in raw:
        d=max(raw[n])
        prooftext="迟到 "+late[n] if n in late else "事后取值"
        if n in observed:
            expr=observed[n][3]
        extra=f"事后 {len(raw[n])} 日|{prooftext}|{d} / {raw[n][d]}"
    elif n in accounts:
        d,v=accounts[n]
        extra=f"新账户 1 日|隔离写入，版本复放|{d} / {v}"
    elif n in observed:
        mode,d,c,expr,val=observed[n]
        note="当时可见" if mode=="visible" else "仅研究重建"
        extra=f"{c} 1 日|{note}|{d} / {val}"
    else:
        missing.append(n)
        extra="本轮未复算|仅二期旧样本|—"
    out.append(f"|" + i + "|" + n + "|`" + expr + "`|" + extra + "|")
assert len(missing)==7 and len(daily)==121
(spec/"daily-168.md").write_text("\n".join(out)+"\n")
print(missing)
