"""Generate identical V2 measurement overlays. No changes to exported roots."""
import hashlib,json,os,shutil,subprocess,sys
from pathlib import Path
d=Path(__file__).resolve().parent
base,candidate=map(lambda a:Path(a).resolve(),sys.argv[1:3])
prior=Path(sys.argv[3]).resolve()
bench='app/backtest/tests/'
tmp=Path(os.environ["TMP_BASE"]).resolve()
assert tmp.name=="ql-g2-acceptance-v2-20261228" and tmp.parent==Path('/private/tmp')
exports={k:json.loads((d.parent/("export%d.json"%n)).read_text()) for k,n in (("test",11),("build",12))}
assert exports["test"]["path"]==str(candidate)
assert exports["test"]["run"]==11 and exports["build"]["run"]==12
assert exports["test"]["generation"]==2 and exports["test"]["tree"]=="5e6371d5db59f02cae34f79979c788f7430be7bc"
assert os.environ["V2CAND"]=="3172430f9b3f262324af8fe918dd8daffcce5bc0"
assert exports["test"]["commit"]==os.environ["V2CAND"]
assert all(exports["test"][k]==exports["build"][k] for k in ("digest","tree","commit","generation"))
target=tmp/'overlay'
target.mkdir(exist_ok=True)
def writemod(name,text):
    path=target/name
    path.parent.mkdir(exist_ok=True,parents=True)
    path.write_text(text)
    return path
def dig(p):return hashlib.sha256(p.read_bytes()).hexdigest()
def sha(s):return hashlib.sha256(s.encode()).hexdigest()
def replace(s,needle,rep):
    assert s.count(needle)==1,needle
    return s.replace(needle,rep)
def save(name,val):
    x=d/name
    assert not x.exists(),x
    x.write_text(json.dumps(val,sort_keys=True,indent=2)+'\n')
    return dig(x)
oldfiles=['app/backtest/infrastructure/strategy/formula_executor.go','app/formula/infrastructure/evaluator/function.go']
for name in oldfiles:
    writemod(name,(base/name).read_text())
assert dig(prior/'native-metrics.diff')=="82fba0041cca26331917134be80c0782eece51134d9d3be113015831d8a1ff20"
assert dig(tmp/'metrics.go')=="721b84b861e61bbb55f80d6bfeeed0fd08a1cd308eccc90998ca698e62e47183"
stat=(prior/'native-metrics.diff').read_text()
(d/'native-metrics.diff').write_text(stat)
subprocess.run(['patch','-p1','-i',str(d/'native-metrics.diff')],check=True,cwd=target)
common=['service_test.go','daily_close_replay_test.go','recomputation_test.go','replay_ma_worker_test.go']
for name in common:
    src=(candidate/bench/name).read_text()
    if name=='recomputation_test.go':
        src=replace(src,'replaymetrics.Add(ctx, "evaluate_ns", time.Since(start).Nanoseconds())','observeStart:=time.Now()\n replaymetrics.Add(ctx, "evaluate_ns", observeStart.Sub(start).Nanoseconds())')
        src=replace(src,'return r, err','replaymetrics.Add(ctx, "observer_ns", time.Since(observeStart).Nanoseconds())\n return r, err')
    if name=='replay_ma_worker_test.go':
        src=replace(src,'"syscall"','"syscall"\n "time"')
        src=replace(src,'var r syscall.Rusage','''digestStart:=time.Now()
            fullDigest:=replayOutputDigest(t,trace)
            sh:=sha256.New()
            se:=json.NewEncoder(sh)
            signalCount:=0
            for _,row:=range trace.Rows {
                if err:=se.Encode(row);err!=nil{t.Fatal(err)}
                signalCount+=len(row.Signals)
            }
            if len(trace.Rows)==0 || signalCount==0 {t.Fatal("signals not observed")}
            th:=sha256.New()
            te:=json.NewEncoder(th)
            job:=trace.Job
            for _,v:=range []any{trace.Orders,trace.Trades,trace.Snapshots,trace.Logs,trace.Report,
               job.Config.CoverageDigest,job.Config.ComparisonProof,job.DataVersion,
               job.DailySnapshotID,job.AccountSnapshotID,job.IndicatorRevision} {
                if err:=te.Encode(v);err!=nil{t.Fatal(err)}
            }
            digestNs:=time.Since(digestStart).Nanoseconds()
            var r syscall.Rusage''')
        src=replace(src,'"output_digest": replayOutputDigest(t, trace),','''"output_digest": fullDigest,
                "ordered_signal_digest":fmt.Sprintf("%x",sh.Sum(nil)),
                "ordered_trace_digest":fmt.Sprintf("%x",th.Sum(nil)),
                "observer_ns":c["observer_ns"],"post_run_digest_ns":digestNs,
                "signal_count": signalCount,"evaluations":len(trace.Rows),
                "portfolios":len(trace.Snapshots),"explanations":len(trace.Logs),
                "orders":len(trace.Orders), "peak_by_service":map[string]int64{"engine":rss},''')
    writemod(bench+name,src)
writemod('pkg/replaymetrics/metrics.go',(tmp/'metrics.go').read_text())
subprocess.run(['gofmt','-w',str(target/bench/'replay_ma_worker_test.go'),str(target/bench/'recomputation_test.go')],check=True)
obs={str(p.relative_to(target)):dig(p) for p in sorted(target.rglob('*.go'))}
version=dict(base=os.environ["V2BASE"],candidate=os.environ["V2CAND"])
e=dict(os.environ,GOGC="100",GOMEMLIMIT="2600MiB",GOMAXPROCS="6",GOTOOLCHAIN="go1.25.0")
e['GOTMPDIR']=str(tmp/'gotmp')
(tmp/'gotmp').mkdir(exist_ok=True)
binaries={}
for ver,root in [('base',base),('candidate',candidate)]:
    files=sorted(obs) if ver=='base' else [bench+'replay_ma_worker_test.go',bench+'recomputation_test.go']
    paths={str(root/f):str(target/f) for f in files}
    overlay=ver+'-overlay.json'
    save(overlay,{'Replace':paths})
    locks={name:dig(root/name) for name in ('go.mod','go.sum','go.work','go.work.sum')}
    exe=tmp/(ver+'.test')
    cmd=['go','test','-c','-vet=off','-tags=replaybench','-overlay',str(d/overlay),'-o',str(exe),'./app/backtest/tests']
    print(ver,cmd,flush=True)
    subprocess.run(cmd,cwd=root,env=e,check=True)
    assert all(locks[name]==dig(root/name) for name in locks)
    binary=dig(exe)
    m=save(ver+'-artifact.json',dict(commit=version[ver],cmd=cmd,root=str(root),binary_sha256=binary,locks=locks,overlay={f:obs[f] for f in files},go=subprocess.check_output(['go','version'],text=True,env=e).strip()))
    binaries[ver]=dict(binary_sha256=binary,artifact_manifest_digest=m)
res='darwin arm64 go1.25.0 10 6 100 2600MiB'
save('resources.json',dict(resources=res,mode='native',backend='single in-process engine',memory='RUSAGE_SELF Maxrss in bytes. Sampled after each trace digest, before stdout. Cumulative across warm process.',database=None,env={k:e[k] for k in ('GOMAXPROCS','GOGC','GOMEMLIMIT','GOTOOLCHAIN')}))
observer=save('observer.json',dict(source=obs,controller=dig(d/'run.py'),builder=dig(d/'build.py'),in_run='Capture ordered signal copies and evaluator duration. Sampled observer_ns is the timed signal collector, including the lock and result copy. Runtime metric-update overhead is included in elapsed, not separately estimated.',after_run='Original unrounded output digest plus signal and business digests calculated separately after Run and counted in post_run_digest_ns. All RSS observations include digest computation.'))
ref=json.loads((prior/'plan.json').read_text())['workloads']['v2']
assert ref['input_digest']=='c2a85e36fc9ba2f2370d9a818df2fba63c115412fae99d64c5458ba248223379'
assert obs==json.loads((prior/'observer.json').read_text())['source']
initial={state:save(state+'-state.json',dict(request='new in-memory repositories and application job reset per request',state=state,mode='native',executor='fresh process per sample' if state=='cold' else 'one fresh process per version and one complete charged preheat first, then executor retained',days=120,stock_count=3000,input_digest=ref['input_digest'])) for state in ('warm','cold')}
plan={'profile':'acceptance','protocol':'read-history-v4','exports':exports,**version,'workloads':{'v2':dict(**binaries,input_kind='v2_fixture',input_digest=ref['input_digest'],resource_digest=sha(res),observer_digest=observer,initial_state_digest=initial,pairs={'cold':5,'warm':5})}}
print("V2 plan sha256",save('plan.json',plan))

