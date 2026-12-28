# v4 窗口判定器的开发证据

2026-12-27，QuantLab generation 1。起点 `0fc5aa0`，范围为 `scripts/replay_window_bench.py` 和 `scripts/test_replay_window_bench.py`。以下命令均在绑定树 `scripts/` 目录运行，使用 Python 3.9 标准库。这里记录判定器的行为测试，完整压力对照及其是否过线由独立实测记录。

## 17.2 · AC-3.1 配对压测

**失败。** [旧口径隔离对照](gc17-red.log)把原开发诊断的正则表达式与整进程取最大值的逻辑接到新用例，2 项测试共 9 处断言失败。执行区间的 120 MiB 被启动期 400 MiB 覆盖，缺峰值、重复、乱序、强制 GC 和损坏日志仍被接受。

```sh
python3 -B - <<'PY'
import ast, re, sys, types, unittest
from pathlib import Path
src = Path('/Users/agoxq/Documents/Project/QuantLab/openspec/changes/reduce-backtest-recomputation/benchmarks/window-rss-20261227/summary.py').read_text()
rx = next(x.args[0].value for x in ast.walk(ast.parse(src))
          if isinstance(x, ast.Call) and getattr(x.func, "attr", None) == "findall")
def parse_gc(log,start,end):
    matches = re.findall(rx,log)
    if len(matches)<end-start:
        raise ValueError('missing cycles')
    return dict(peak_live=max(int(m[4]) for m in matches),
                peak_goal=max(int(m[5]) for m in matches),
                peak_heap_end=max(int(m[3]) for m in matches),
                max_pause_ms=max(float(m[0])+float(m[1]) for m in matches))
sys.modules['replay_window_bench'] = types.SimpleNamespace(parse_gc=parse_gc)
unittest.main(module=None, argv=['red','test_replay_window_bench.NaturalCycles.test_cycle_boundaries_and_units',
                                'test_replay_window_bench.NaturalCycles.test_reject_incomplete_or_forced'])
PY
```

**实现与通过。** 通过 `parse_gc` 校验完整六个 P 的 Go 1.25 日志和连续周期，分开计算执行期 (start, end] 与整个进程的堆和暂停统计。单段首尾分别排序，P99 用最近秩，另列周期两段和、CPU、空闲与辅助标记。运行 `python3 -B -m unittest -v test_replay_window_bench.NaturalCycles`，[5 项通过](gc17-green.log)。包含空片段、同进程重叠区间、错序和缺端点。

**归因资料复核。** [12 个旧日志 4,161 个周期](gc17-fit.log)仅按整个进程复算以核对格式和单位。旧记录缺执行区间的，不推定其专项结果。

```sh
python3 -B - <<'PY'
from pathlib import Path
from replay_window_bench import parse_gc
from statistics import median
total=0
for path in sorted(Path('/Users/agoxq/Documents/Project/QuantLab/openspec/changes/reduce-backtest-recomputation/benchmarks/window-rss-20261227').glob('trace*/gc.log')):
    logs=path.read_text()
    row=parse_gc(logs,0,len(logs.splitlines()))["process"]
    print(path.parent.name,*(row[k] for k in ['cycles','peak_live','peak_goal','peak_heap_end','max_pause_ms','max_cycle_pause_ms']))
    total+=row["cycles"]
print("cycles",total)
assert total==4161
PY
```

## 20.3 · AC-3.1 配对压测

**失败。** 用只看累计分配的隔离变体，输入少分配而峰值更高、残留旧引用、无分段命中、解码和查询次数增长等反例，[11 项子断言失败](gc20-red.log)。

```sh
python3 -B - <<'PY'
import replay_window_bench as bench
import statistics, unittest
def allocation_only(rows, plan):
    def median(variant):
        return statistics.median(r["window_allocated_bytes"] for r in rows if r["kind"]=="trace" and r["variant"]==variant)
    return dict(within_limits=median("candidate")<median("base"))
bench.report=allocation_only
unittest.main(module=None,argv=['red','test_replay_window_bench.SegmentSelection.test_reject_false_savings'])
PY
```

**实现与通过。** 分项校验固定计划和程序、AB/BA 顺序、时间覆盖、独立进程、工作量、P0/P1 计数、触发窗口、复制量、额外读取、写出、分配字节及 105% 限制。`python3 -B -m unittest -v test_replay_window_bench` [7 项通过](gc20-green.log)。

## 21.1 · AC-3.1 配对压测

**失败。** 对仅识别 `segments` 的前一步运行 `python3 -B -m unittest -v test_replay_window_bench.FinalTrial`，专项边界与超线本应分别识别，实际均被判为无效计划，[10 处失败](gc21-red.log)。

**实现与通过。** 为 `final` 单独绑定当前版与新候选，分别在低扰动测量及自然 GC 日志中计算 95%、90%、105%、110% 边界，记录每对及最大单段暂停所在的周期。需要至少另测 5 对时返回 `needs_followup`，保留独立首轮。`python3 -B -m unittest -v test_replay_window_bench` [12 项通过](gc21-green.log)。

**额外反例与回归。** 进一步注入少采样完整性标记、低扰动组夹带探针、低扰动组复制未降低和运行 P 数变化。运行 `python3 -B -m unittest -v test_replay_window_bench.FinalTrial.test_strict_tail_threshold_and_majority test_replay_window_bench.FinalTrial.test_member_integrity` [5 处失败](gc21-hardening-red.log)。补齐后同文件[14 项通过](gc21-hardening-green.log)，覆盖恰好上限与越线、单段及严格多数变慢。执行 `python3 -B -m unittest discover -p 'test_replay*.py'`，[53 项通过](gcregression.log)。用 Python 3.9 AST 和内存编译核对脚本，再对本次一个校准样本单独校验，把 `current` 标作基线以核对格式，[执行期 96 个与全程 360 个周期相符](gcstatic.log)。未把校准样本加入正式配对。

```sh
python3 -B - <<'PY'
from pathlib import Path
import ast,hashlib,json
from replay_window_bench import parse_gc, _check_sample
for p in map(Path,("replay_window_bench.py","test_replay_window_bench.py")):
    src=p.read_text()
    ast.parse(src,filename=p.name,feature_version=9)
    compile(src,p.name,'exec')
    assert all(x.rstrip()==x for x in src.splitlines())
    print('OK', p.name,len(src.splitlines()),hashlib.sha256(p.read_bytes()).hexdigest())
p=next(Path('/Users/agoxq/Documents/Project/QuantLab/openspec/changes/reduce-backtest-recomputation/benchmarks/window-v4-20261227/tdd/../currentcheck').glob('*/record.json'))
r=json.loads(p.read_text())
r.update(variant='base',gc_log=(p.parent/'gc.log').read_text())
plan=json.loads((p.parent.parent/'plan.json').read_text())
# Parse only this one real current-worker sample as the baseline. No pair or verdict.
x=_check_sample(r,plan)
print('Current calibration, captured worker consistency only',x['cycles'],x['process']['cycles'],x['peak_live'],x['peak_heap_end'],x['peak_goal'])
assert x==r['gc']
PY
```
