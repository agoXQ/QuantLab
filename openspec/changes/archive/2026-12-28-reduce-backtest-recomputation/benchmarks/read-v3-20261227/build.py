"""Compile service workers from isolated sources using the same synthetic fixture."""
import hashlib, json, os, pathlib, subprocess, sys
from pathlib import Path
home=Path(__file__).resolve().parent
src, out, version = Path(sys.argv[1]).resolve(),Path(sys.argv[2]).resolve(),sys.argv[3]
assert version in ('base','candidate')
out.mkdir(exist_ok=True,parents=True)
fixture=(home.parent/'window-v2-20261226/fixture.go.txt').read_text()
# Both providers must request the unadjusted series used for the comparison.
fixture=fixture.replace('"pre"', '"none"')
fixture=fixture.replace('row["elapsed_ns"] = time.Since(start).Nanoseconds()', '''row["elapsed_ns"] = time.Since(start).Nanoseconds()
 fmt.Println("PRESS readable")''')
fixture=fixture.replace('runtime.ReadMemStats(&endMem)','''runtime.ReadMemStats(&endMem)
 row["gc_cycles"] = endMem.NumGC-startMem.NumGC''')
fixture=fixture.replace('if strings.HasSuffix(k, "_peak_bytes")','if strings.HasSuffix(k, "_peak_bytes") || strings.HasSuffix(k, "_peak")')
if version=='candidate':
    fixture=fixture.replace('ctx, c := replaymetrics.Observe(ctx)', '''if os.Getenv("READ_RAW")=="1"{ctx=replaymetrics.WithTrial(ctx,"raw")}
 ctx, c := replaymetrics.Observe(ctx)''')
    fixture=fixture.replace('c := b.counters()', '''b.mu.Lock()
 var reads []replaymetrics.ReadEvidence
 for _, counter :=range b.observed {reads=append(reads,counter.Reads()...)}
 row["reads"]=reads
 b.mu.Unlock()
 c := b.counters()''')
target=out/'fixture.go'
target.write_text(fixture)
subprocess.run(['gofmt','-w',str(target)],check=True)
overlay=out/'overlay.json'
overlay.write_text(json.dumps(dict(Replace={str(src/'app/backtest/tests/replay_service_bench_test.go'):str(target)})))
probe=home.parent/'history-20261226/testdata/trace/prepare.py'
subprocess.run([sys.executable,'-B',str(probe),str(src),str(out/'observed'),str(overlay)],check=True)
overlay=out/'observed/trace.json'
# Keep original Go files except for the in-memory trace observer.
config=json.loads(overlay.read_text())
config['Replace'].pop(str(src/'app/backtest/infrastructure/frozen/decode.go'),None)
overlay.write_text(json.dumps(config))
subprocess.run(['go','test','-c','-tags=integration,replaybench','-overlay',str(overlay),'-o',str(out/'worker.test'),'./app/backtest/tests'],cwd=src,check=True)
for f in (target,out/'worker.test'):
    print(hashlib.sha256(f.read_bytes()).hexdigest(),version,f.name)

