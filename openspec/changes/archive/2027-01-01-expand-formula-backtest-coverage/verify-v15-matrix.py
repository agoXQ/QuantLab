"""Join final Go subtest results. Run with evidence directory and admission.tsv.
Only write aggregate Markdown to stdout. Unfinished or skipped tests cannot pass.
"""
import collections
import re
import sys
from pathlib import Path

if not __debug__:
    raise RuntimeError("checks must be enabled")
root, catalogue = map(Path, sys.argv[1:])
rows = [line.split("\t") for line in catalogue.read_text().splitlines()]
base = Path(__file__).resolve().parent


def read(name):
    path = root / name
    return path.read_text() if path.is_file() else ""


def table(name):
    for line in (base / name).read_text().splitlines():
        if re.match(r"^\|\d+\|", line):
            yield line.strip("|").split("|")


deferred = {x[1]: x[2:] for x in table("availability-v25.md")}
original = {int(x[0]): x[1] for x in table("identity-168.md")}
static = dict(re.findall(r": matrix (\S+) (\S+)", read("matrixCurrent")))
assert len(set(static)) == len(rows) == len(original) == 168
assert "--- PASS: TestAdmissionMatrix " in read("matrixCurrent")
assert set(deferred) == {k for k,v in static.items() if v == "deferred"} and len(deferred) == 40
values = {}
for log in [*root.glob("daily-[A-Z]*"), root / "private"]:
    test = None
    pending = {}
    for line in read(log.name).splitlines():
        if line.startswith("=== RUN   ") and "/" not in line:
            test, pending = line.split()[-1], {}
        m = re.search(r"panel_replay_test.go:\d+: (.+) (156[35]) 5745 (\d+) inactive 0$", line)
        if m:
            expr, days, n = m.groups()
            assert (days,n) in [("1565","7663017"), ("1563","7645487")]
            pending[expr] = days + " 日"
        if test and line.startswith("--- PASS: " + test + " "):
            values.update(pending)
state = {}
if "--- PASS: TestStatePanel " in read("state"):
    state = dict(re.findall(r": state (\S+) 7663017 (\d+) 0\n", read("state")))
    assert len(state) == 28
orders, blocked, completed = {}, {}, {}
for log in [root / "orders", *root.glob("retry-orders*")]:
    text = read(log.name)
    interrupted = "panic: test timed out" in text
    if interrupted:
        text, trace = text.split("panic: test timed out", 1)
        unfinished = set(re.findall(r"TestOrderPanel/(.+) \([0-9ms.]+\)", trace.split("goroutine", 1)[0]))
        assert len(unfinished) == 3
        assert "negative=" not in text
        assert text.count("max absolute cash error 0 ") == text.count(" verified ") == 82
        assert text.count("negative cash days 0 ") == text.count("above target count days 0") == 82
    passed = set(re.findall(r"--- PASS: TestOrderPanel/(.+) \([\d.]+s\)", text))
    failed = set(re.findall(r"--- FAIL: TestOrderPanel/(.+) \([\d.]+s\)", text))
    for expr,n,m in re.findall(r": verified (.+) orders (\d+) trades (\d+) days 1565", text):
        if interrupted:
            assert expr not in unfinished
            completed[expr] = f"断言完成 {n}/{m}"
        if expr in passed:
            assert expr not in blocked
            orders[expr] = f"{n}/{m}"
    active = ""
    for line in text.splitlines():
        sub = re.match(r"=== (?:NAME|CONT) +TestOrderPanel/(.+)", line)
        if sub:
            active = sub[1]
        gap = re.search(r"missing opening evidence for (\d+) on (\S+)", line)
        if gap and (active in failed or interrupted):
            assert active not in orders
            blocked[active] = "阻断 " + " ".join(gap.groups())
assert not (set(completed) & set(blocked))
# Only completed subtests count for the PostgreSQL round-trip. Preserve the
# initial and supplemented halt panels separately. Legacy is a control only.
persisted, problems = {}, {}
by_expr = {expr: name for name, _, expr in rows}
for file in ["persist93", "rest35", "supplement"]:
    text = read(file)
    passed = set(re.findall(r"--- PASS: (Test\S+) \([\d.]+s\)", text))
    failed = set(re.findall(r"--- FAIL: (Test\S+) \([\d.]+s\)", text))
    if file == "persist93" and passed:
        assert len(passed) == 85 and len(failed - {"TestOrderPanel"}) == 8
        assert text.count("max absolute cash error 0 ") == 85
        assert text.count("negative cash days 0 ") == text.count("above target count days 0") == 85
    active = ""
    for line in text.splitlines():
        marker = re.match(r"=== (?:RUN|NAME|CONT) +(Test\S+)", line)
        if marker:
            active = marker[1]
        suite, _, case = active.partition("/")
        if not case or active not in passed | failed:
            continue
        if suite == "TestOrderPanel":
            name = by_expr[case]
        elif suite == "TestPanelParity" and case.endswith("/cash_v1"):
            name = by_expr[case.removesuffix("/cash_v1")]
        elif suite == "TestNewAccountReplay" and case.startswith("fixed-"):
            name = by_expr[case.removeprefix("fixed-")]
        elif suite == "TestStatePanel":
            name = case
        else:
            continue
        result = re.search(r" orders (\d+) trades (\d+)(?: (?:days|snapshots) 1565)?$", line)
        gap = re.search(r"missing opening evidence for (\d+) on (\S+)", line)
        if result and active in passed:
            a,b = result.groups()
            if suite == "TestOrderPanel":
                assert f"{a}/{b}" == orders.get(case,completed.get(case,"").removeprefix("断言完成 "))
            if file == "supplement":
                assert name in problems
                problems.pop(name)
            persisted[name] = f"{a}/{b}" + ("（补停后）" if file == "supplement" else "")
        if gap and active in failed:
            if suite == "TestOrderPanel":
                assert blocked[case] == "阻断 " + " ".join(gap.groups())
            problems[name] = "阻断 " + " ".join(gap.groups())
    if file == "persist93" and passed:
        assert (len(persisted), len(problems)) == (85, 8)
assert not set(persisted).intersection(problems)
print("# 168 项调用与独立复算 · v1.5\n")
print("详见[来源和样本](acceptance-v15.md)。各列单独判定。单日和三日窗口分别覆盖 7,663,017 和 7,645,487 个股票日。状态列为连续段内有效点数。委托/成交列以 PostgreSQL 落库回读并独立核账的完整子测试为准。分段项使用指标库逐日选出的目标接入撮合，未证明上市前缀或完整 DSL 读取。未测表示该专项没有本轮完整通过记录。受限项按表中实参拒绝，不能据此推断整项功能不可用。\n")
print("|序号|函数|调用|静态准入|独立数值或评分|目标委托/成交及账本|")
print("|---:|---|---|---|---|---|")
totals = collections.Counter()
for i,(name,flag,expr) in enumerate(rows, 1):
    assert original[i] == name
    status = static[name]
    assert (flag == "defer") == (status == "deferred")
    if flag == "defer":
        invocation, kind, reason = deferred[name]
        assert invocation.strip(chr(96)) == expr
        gate, result, trade = kind+"，拒绝", reason, "禁止提交"
    else:
        gate = {"STATE_HISTORY_REQUIRED":"需状态历史", "ready":"静态就绪", "DEPENDENCY_UNVERIFIED":"需快照"}[status]
        result = values.get(expr, "未测")
        if name in state:
            result = "分段 " + state[name]
        if name in ["REFDATE","TFILT"] and any(k.startswith(name+"(") and "@day" in k for k in values):
            result = "动态日期，固定参数另验"
        trade = persisted.get(name,problems.get(name,"未测"))
        totals["数值记录"] += result != "未测"
    totals[gate] += 1
    print(f"|{i}|{name}|`{expr}`|{gate}|{result}|{trade}|")
print(f"\n受限 {len(deferred)} 项。独立数值或评分有记录 {totals['数值记录']} 项。落库与账本专项通过 {len(persisted)} 项，开盘证据阻断 {len(problems)} 项，尚无落库结论 {128-len(persisted)-len(problems)} 项。")
