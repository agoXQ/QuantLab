"""Check the PRD inventory against three fixtures and the current Go JSON log."""
import json
import re
import sys
from collections import defaultdict
from pathlib import Path

sources = Path(sys.argv[1]) / "app/backtest/testdata"
spec = Path(__file__).parent
passed = set()
output = defaultdict(list)
for line in Path(sys.argv[2]).open():
    event = json.loads(line)
    name = event.get("Test", "")
    if event["Action"] == "fail":
        raise ValueError(f"failed run {event['Package']} {name}")
    if event["Action"] == "pass":
        passed.add(name)
    if "Output" in event:
        output[name].append(event["Output"].strip())

records = [x.split("|") for x in (spec / "prd.md").read_text().splitlines()
           if re.match(r"^\|[0-9]+\|", x)]
assert len(records) == len({x[2] for x in records}) == 168
expressions = {}
for phase, group, size in [("one", "现有", 92), ("two", "打通", 41), ("three", "采集", 35)]:
    lines = (sources / f"phase_{phase}.txt").read_text().strip().splitlines()
    assert len(lines) == size
    assert {x.split()[0] for x in lines} == {r[2] for r in records if r[4] == group}
    for x in lines:
        name, expr = x.split(" ", 1)
        expressions[name] = expr if phase == "one" else expr.split(" ", 1)[1]

table = ["|序号|函数|阶段|回归表达式|本次证据|", "|---:|---|---|---|---|"]
detail = ["|函数|合成值|合成撮合|实采日期与标的|实采表达式|实采核对值|原决策时点|",
          "|---|---:|---|---|---|---:|---|"]
for r in records:
    i, n, g = r[1], r[2], r[4]
    label = {"现有": "一期", "打通": "二期", "采集": "三期"}[g]
    if g == "现有":
        assert {"TestPhaseOneReplay/" + n, "TestPhaseOneJobs/" + n} <= passed
        proof = "合成回放及撮合"
    elif g == "打通":
        assert "TestPhaseTwo/" + n in passed
        proof = "合成回放及撮合，实采见二期记录"
    else:
        case = "TestPhaseThree/" + n
        assert {case, "TestThirdEvidence/" + n} <= passed
        values = re.findall(r"value=(\S+)", "\n".join(output[case]))
        assert len(values) == 2 and values[0] == values[1]
        trade = "仅板块求值"
        if n not in ("ADVANCE", "DECLINE"):
            assert any("fill=49 date=2025-02-10" in x for x in output[case])
            trade = "次日 49"
        observed = "TestObservedThird/" + n
        if n in ("TOKENWORD", "ZDBLOCK", "ZDBLOCKNUM", "ZHBLOCK", "ZHBLOCKNUM"):
            proof = "隔离授权账户"
            day, code, formula, value = "—", "", expressions[n], "—"
        else:
            assert observed in passed
            m = re.search(r"direct=(\S+) day=(\S+) code=(\S+) expr=(.+?) value=(\S+)",
                          "\n".join(output[observed]))
            reason, day, code, formula, value = m.groups()
            proof = {"INDEX_MEMBERS_GAP": "指数权重迟到", "visible": "当日可见", "BLOCK_HISTORY_GAP": "板块或指数迟到",
                     "DIVIDEND_GAP": "除权数据迟到", "DISCLOSURE_GAP": "主营数据迟到"}[reason]
        detail.append(f"|{n}|{values[0]}|{trade}|{day} {code}|`{formula}`|{value}|{proof}|")
    table.append(f"|{i}|{n}|{label}|`{expressions[n]}`|{proof}|")

assert len(table) == 170 and len(detail) == 37
(spec / "reconciliation-168.md").write_text(
    "# 日线函数回归对账\n\n每个名称列一个回归表达式。条件支持受数据时点、标的、权限和参数约束。详见[三期验证](phase-three-verification.md)。\n\n" +
    "\n".join(table) + "\n")
print("\n".join(detail))
