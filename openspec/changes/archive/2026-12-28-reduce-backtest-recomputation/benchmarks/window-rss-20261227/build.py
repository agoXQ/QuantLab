"""Build only via a temporary overlay on the reviewed v3 fixture and runner."""
from pathlib import Path
import hashlib,json,subprocess,os,sys
src=Path(os.environ['ROOT']).resolve()
here=Path(__file__).resolve().parent
observed=Path(os.environ["SOURCE"])/'candidate/observed'
app=src/'app/backtest/application/backtest'
repo=app/'runner.go'
assert subprocess.check_output(['git','rev-parse','HEAD'],cwd=src,text=True).strip()=='0fc5aa01d210d270466836cd9bd6fdb26d9ed660'
assert not subprocess.check_output(['git','status','--porcelain'],cwd=src)
def rewrite(s,b,a):
    assert s.count(b)==1,(b,s.count(b))
    return s.replace(b,a)
def mark(s):
    def before(key,cmd):
        nonlocal s
        s=rewrite(s,key,cmd+'\n'+key)
    before("var history map[string][]dommarket.Bar","probeStart();defer probeEnd()")
    before("windowEnd := minInt(windowStart+",'probeStage("beforeLoad")')
    before("fromBars := calendarFromBars(bars, job.Range)",'probeShape(bars);probeStage("loaded")')
    before("barIndex, anyBars := indexReplayWindow(",'probeStage("beforeMerge")')
    before("hasBars = hasBars || anyBars",'probeShape(bars);probeStage("indexed")')
    before("if preloadedBars == nil && windowEnd < len(calendar)",'probeStage("played")')
    before("if reuse != nil && preloadedBars == nil {",'probeShape(history);probeStage("afterTail")')
    before("windowStart = windowEnd",'probeStage("handoff")')
    before('s.phase(ctx, job, "PERSISTING")','probeStage("persist")')
    before('for code, current := range bars {','mergeN:=0')
    before('offset := 0\n\t\tif previous := history[code]', 'mergeN++;if mergeN==2501{probeStage("mergeHalf")}')
    before('for code, stockBars := range bars {','tailN:=0')
    before('if lookback > 0 && len(stockBars)', 'tailN++;if tailN==2501{probeStage("tailHalf")};if tailN==5000{probeStage("tailEnd")}')
    return s
def build(name):
    directory=Path(os.environ['TEMPROOT'])/name
    directory.mkdir(exist_ok=True)
    overlay=json.loads((observed/'trace.json').read_text())
    paths=overlay['Replace']
    s=Path(paths[str(repo)]).read_text()
    if name.startswith('meter'):
        s=mark(s)
        paths[str(app/'rss_probe.go')]=str(here/'meter.go.txt')
    if name not in ("meter","control"):
        from variants import change
        s=change(s,name,paths,src,directory)
    p=directory/'runner.go'
    p.write_text(s)
    subprocess.run(['gofmt','-w',str(p)],check=True)
    paths[str(repo)]=str(p)
    config=directory/'overlay.json'
    config.write_text(json.dumps(overlay))
    target=directory/'worker.test'
    subprocess.run(['go','test','-c','-tags=integration,replaybench','-overlay',str(config),'-o',str(target),'./app/backtest/tests'],cwd=src,check=True)
    print(name,hashlib.sha256(target.read_bytes()).hexdigest(),flush=True)
for name in sys.argv[1:]:build(name)
