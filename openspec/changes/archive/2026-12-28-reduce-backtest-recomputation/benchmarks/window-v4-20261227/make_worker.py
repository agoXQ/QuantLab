"""Build an isolated application-only snapshot. Never modify previous probes or workers."""
from pathlib import Path
import hashlib,json,os,subprocess,sys,shutil,re
e=Path(__file__).resolve().parent
root=Path(os.environ['ROOT'])
tmp=Path(os.environ['TEMPROOT'])
v3=Path(os.environ['V3'])
prior=Path(os.environ['PREV'])
def sha(p):return hashlib.sha256(p.read_bytes()).hexdigest()
def once(src,a,b):
    assert src.count(a)==1,(a,src.count(a))
    return src.replace(a,b)
def snap(src,out):
    src.mkdir()
    out.mkdir()
    cmd=['git','ls-files','-co','--exclude-standard','-z','--','api','app','pkg','go.mod','go.sum','go.work','go.work.sum']
    paths=sorted(set(subprocess.check_output(cmd,cwd=root,text=True).strip('\x00').split('\x00')))
    source={}
    for rel in paths:
        p=root/rel
        if not p.is_file():continue
        assert p.resolve()==p and not rel.startswith('/')
        dst=src/rel
        dst.parent.mkdir(exist_ok=True,parents=True)
        shutil.copyfile(p,dst)
        source[rel]=sha(dst)
    assert all(sha(root/k)==v for k,v in source.items())
    manifest=out/'source.json'
    manifest.write_text(json.dumps(source,sort_keys=True)+'\n')
    (out/'source.sha').write_text(sha(manifest)+'\n')
    print('source',len(source),sha(manifest),flush=True)
    shutil.copyfile(manifest,e/(out.name+'-source.json'))
def trace(src,out,original):
    # Use the exact same runtime/metrics sampler at both ends. Only the original
    # requires inserting phase calls. In v4 the scoped sink supplies scalar shapes.
    overlay=json.loads((out/'observed/trace.json').read_text())
    repl=overlay['Replace']
    package=src/'app/backtest/application/backtest'
    file=str(package/'runner.go')
    s=Path(repl[file]).read_text()
    meter=(prior/'meter.go.txt').read_text()
    if original:
        # Independent phase annotations on the original runner. Same probes as
        # window-rss-20261227/build.py, no change to stock processing or GC.
        import ast
        tree=ast.parse((prior/'build.py').read_text())
        funcs=[n for n in tree.body if isinstance(n,ast.FunctionDef) and n.name in ('rewrite','mark')]
        assert len(funcs)==2
        ns={}
        exec(compile(ast.Module(body=funcs,type_ignores=[]),'historical markers','exec'),ns)
        s=ns['mark'](s)
    else:
        meter=once(meter,'import (','import (\n "encoding/json"\n "github.com/agoXQ/QuantLab/pkg/replaymetrics"')
        meter+=r'''
func installWindowObserver(ctx context.Context) (context.Context,func()){
    probeStart()
    dst,err:=os.Create(os.Getenv("QL_RSS_OUT")+"/events.jsonl")
    if err!=nil{panic(err)}
    enc:=json.NewEncoder(dst)
    return replaymetrics.WithWindowSink(ctx,func(phase string,s replaymetrics.WindowStats){
        if err:=enc.Encode(struct{Phase string; Stats replaymetrics.WindowStats}{phase,s});err!=nil{panic(err)}
        if phase=="decode" || phase=="decodeError" {return}
        p:=&rssProbe
        p.Lock()
        p.rows=int(s.Rows);p.stocks=int(s.Stocks);p.capRows=int(s.Capacity);p.shared=int(s.Shared)
        p.Unlock()
        probeStage(phase)
    }),func(){probeEnd();if err:=dst.Close();err!=nil{panic(err)}}
}
'''
        meter=once(meter,'import (\n','import (\n "context"\n')
        key='traceWindows := preloadedBars == nil'
        s=once(s,key,'ctx,closeMeter:=installWindowObserver(ctx);defer closeMeter()\n'+key)
    trace=out/'trace'
    trace.mkdir()
    (trace/'runner.go').write_text(s)
    (trace/'probe.go').write_text(meter)
    subprocess.run(['gofmt','-w',str(trace/'runner.go'),str(trace/'probe.go')],check=True)
    repl[file]=str(trace/'runner.go')
    repl[str(package/'window_meter.go')]=str(trace/'probe.go')
    config=trace/'trace.json'
    config.write_text(json.dumps(overlay))
    target=trace/'worker.test'
    subprocess.run(['go','test','-c','-tags=integration,replaybench','-overlay',str(config),'-o',str(target),'./app/backtest/tests'],cwd=src,check=True)
    print('trace',sha(target),flush=True)
if __name__=='__main__':
    name=sys.argv[1]
    assert re.fullmatch('[a-z0-9]+',name)
    src=tmp/('v3src' if name=='current' else name+'-src')
    out=tmp/name
    if name!='current':
        snap(src,out)
        subprocess.run([sys.executable,'-B',str(v3/'build.py'),str(src),str(out),'candidate'],check=True)
    trace(src,out,name=='current')
