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
from fileinput import input
for line in input(files=sys.argv[2:]):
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

prior = {r[1]:r for r in (x.split("|") for x in (spec/"phase-two-verification.md").read_text().splitlines()) if len(r)==10 and r[1] in expressions}
assert len(prior)==41
assert {"TestDisclosureGuard","TestDisclosureReport","TestThirdRollback"} <= passed
table = ["|序号|函数|阶段|回归表达式|本次证据|", "|---:|---|---|---|---|"]
detail = ["|函数|合成值|合成撮合|实采日期与标的|实采表达式|实采核对值|原决策时点|",
          "|---|---:|---|---|---|---:|---|"]
for r in records:
    i, n, g = r[1], r[2], r[4]
    label = {"现有": "一期", "打通": "二期", "采集": "三期"}[g]
    if g == "现有":
        assert {"TestPhaseOneReplay/" + n, "TestPhaseOneJobs/" + n} <= passed
        real = "TestRealPhaseOne/" + n
        assert real in passed
        fills, expressions[n] = re.findall(r"real=(\S+) expr=(.+)", "\n".join(output[real]))[-1]
        proof = "合成撮合通过，真实日线双跑" + ("无成交" if fills=="none" else "成交 " + fills)
    elif g == "打通":
        assert "TestPhaseTwo/" + n in passed
        case = "TestPhaseTwo/" + n
        val = re.findall(r"value=(\S+)", "\n".join(output[case]))[-1]
        assert any("fill=49 date=2025-02-10" in x for x in output[case])
        proof = f"合成值 {val}，次日 49。二期样本值 {prior[n][6]}，成交 {prior[n][8]}"
    else:
        case = "TestPhaseThree/" + n
        assert {case, "TestThirdEvidence/" + n} <= passed
        values = re.findall(r"value=(\S+)", "\n".join(output[case]))
        assert len(values) >= 2 and len(set(values)) == 1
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
            if n in ("MAINBUSINESS","SPLIT","SPLITBARS"):
                assert any("research="+value in x for x in output[observed])
                proof += "，研究重建通过，撤回及旧版复查通过"
            elif reason!="visible":
                proof += "，研究模式拒绝"
        proof += f"。{trade}，合成值 {values[0]}"
        detail.append(f"|{n}|{values[0]}|{trade}|{day} {code}|`{formula}`|{value}|{proof}|")
    table.append(f"|{i}|{n}|{label}|`{expressions[n]}`|{proof}|")

assert len(table) == 170 and len(detail) == 37
(spec / "acceptance-168.md").write_text(
    """# 3.8 逐函数对账

2026-12-28，Coding 隔离验证。所有行使用 PRD v2 序号。一个表达式的结果不能代表全参数、全日期可用。

- 一期用 000002 在 2024 年的 242 根真实日线、10 万元初始资金、一个仓位回放两遍。成交列按日期、价格、股数列出，45 项有成交，47 项无成交。ACOS 和 ASIN 实测采用 C/H 约束定义域，合成测试保留 C/5。合成测试另验逐项次日成交。
- 二期本轮合成回归与撮合均重新执行。300750.SZ 的历史值和成交引用[二期独立复核](phase-two-verification.md)，未用新数据重跑原 2,075 根样本。
- 三期合成双跑。两项板块仅求值，33 项股票撮合。实采明细见表后，样本值为事后算术核对，只有明确标明可见或研究重建的项通过对应预检。账户测试仅用隔离授权数据。

""" + "\n".join(table) + "\n\n## 三期实采明细\n\n" + "\n".join(detail) + "\n")
