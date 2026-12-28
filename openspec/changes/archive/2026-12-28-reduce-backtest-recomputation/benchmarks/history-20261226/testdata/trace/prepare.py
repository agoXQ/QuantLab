#!/usr/bin/env python3
"""Merge a read-only worker overlay with paired history probes."""
from pathlib import Path
import sys, json, hashlib

if len(sys.argv) not in (3,4):
    raise SystemExit("prepare.py TREE OUT [overlay.json]")
root=Path(sys.argv[1]).resolve()
out=Path(sys.argv[2]).resolve()
here=Path(__file__).resolve().parent
if out == root or root in out.parents:
    raise ValueError("probe products must stay outside the source export")
out.mkdir(parents=True,exist_ok=True)
base=json.loads(Path(sys.argv[3]).read_text())["Replace"] if len(sys.argv)==4 else {}
repl={str((root / k).resolve()): str((root / v).resolve()) if v else '' for k,v in base.items()}
notes={}
def src(name):
    file=str(root / name)
    return Path(repl.get(file,file)).read_text()
def save(name,data):
    dest=out/Path(name).name
    if dest.exists():
        raise ValueError(f"use a fresh output directory: {dest}")
    dest.write_text(data)
    repl[str(root / name)]=str(dest)
def once(data,anchor,replacement):
    if data.count(anchor)!=1: raise ValueError(f"{data.count(anchor)} matches for {anchor!r}")
    return data.replace(anchor,replacement,1)
runner='app/backtest/application/backtest/runner.go'
r=src(runner)
s='func (s *service) runJob(ctx context.Context, job *backtestjob.BacktestJob) (*RunResult, error) {'
r=once(r,s,s+'\n\thistoryProbe := beginHistory(job)\n\tdefer drainHistory(job.ID)')
s=') ([]domexec.Signal, error) {\n\tif s.deps.Executor == nil {'
r=once(r,s,''') (probeSignals []domexec.Signal, probeError error) {
    defer func(){
       if probeError == nil {observedHistorySignals(job.ID,day,formula,probeSignals)}
    }()
    if s.deps.Executor == nil {''')
s='if len(explainLogs) == cap(explainLogs) {'
r=once(r,s,'historyProbe.day(explainLogs[len(explainLogs)-1], snapshot, buySignals, sellSignals, rankingSignals)\n\t\t\t\t'+s)
s='if err := s.deps.Reports.Save(ctx, rep); err != nil {'
r=once(r,s,'historyProbe.finish(job.ID, allOrders, allTrades, len(snapshots), rep)\n\t'+s)
save(runner,r)
save('app/backtest/application/backtest/trace_observer.go',(here/'trace_observer.go').read_text())

# Omit per-stock and zlib clocks, retaining structural counters during the
# acceptance runs. The baseline has no corresponding diagnostic timers.
decoder='app/backtest/infrastructure/frozen/decode.go'
if (root / decoder).exists():
    d=src(decoder)
    start=d.index('\tvar meter *inflateMeter')
    stop=d.index('\tvar decoded, used int64',start)
    d=d[:start]+'\tdec := gob.NewDecoder(z)\n'+d[stop:]
    start=d.index('\t\tif meter != nil {')
    stop=d.index('\t\tif e == io.EOF',start)
    d=d[:start]+'\t\te = dec.Decode(&bars)\n'+d[stop:]
    start=d.index('\tif meter != nil {')
    stop=d.index('\treturn nil',start)
    d=d[:start]+'''    if replaymetrics.Enabled(ctx){
      replaymetrics.Add(ctx,"decodes",1)
      replaymetrics.Add(ctx,"decoded",decoded)
      replaymetrics.Add(ctx,"used",used)
    }
'''+d[stop:]
    d=once(d,'\n\t"time"','')
    save(decoder,d)
    notes['removed_clocks']=['inflateMeter.Read','per-stock gob.Decode']
worker='app/backtest/tests/replay_service_bench_test.go'
w=src(worker)
if 'traceHistoryResults(t, ids, row)' in w:
    w=once(w,'traceHistoryResults(t, ids, row)','traceHistoryResults(t, ids, row, b.client)')
elif 'traceHistoryResults(t, ids, row, b.client)' not in w:
    s='serviceDigests(t, ctx, b.db, ids, row)'
    w=once(w,s,s+'\n\ttraceHistoryResults(t, ids, row, b.client)')
save(worker,w)
save('app/backtest/tests/trace_fixture_test.go',(here/'trace_fixture_test.go').read_text())
if (out/'trace.json').exists():
    raise ValueError("use a fresh output directory")
(out/'trace.json').write_text(json.dumps({'Replace':repl},indent=2,sort_keys=True)+'\n')
notes['sha256']={str(Path(k).relative_to(root) if Path(k).is_relative_to(root) else k): hashlib.sha256(Path(v).read_bytes()).hexdigest() if v else None for k,v in repl.items()}
(out/'trace.sources.json').write_text(json.dumps(notes,indent=2,sort_keys=True)+'\n')
print(out/'trace.json')

