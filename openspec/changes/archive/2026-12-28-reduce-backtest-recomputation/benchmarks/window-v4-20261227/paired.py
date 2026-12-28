"""Independent synthetic comparison. Run only against an isolated seed.sh instance."""
import csv, hashlib, json, os, re, subprocess, sys, time, statistics
from pathlib import Path
from replay_profile import Monitor
from replay_window_bench import parse_gc
here=Path(__file__).parent.resolve()
tmp=Path(os.environ['TEMPROOT'])
v3=Path(os.environ['V3'])
pg=os.environ['READ_PG']
container=os.environ['READ_CONTAINER']
assert re.fullmatch('ql-window-v4-[0-9]+',container) and '@127.0.0.1:' in pg and pg==(tmp/'pg').read_text()
assert (here/'start.log').read_text().splitlines()[0]==subprocess.check_output(['docker','inspect','--format','{{.Id}}',container],text=True).strip()
base='0fc5aa01d210d270466836cd9bd6fdb26d9ed660'
def sha(p):return hashlib.sha256(Path(p).read_bytes()).hexdigest()
def js(p):return json.loads(Path(p).read_text())
def save(p,a):
    with p.open('x') as f:json.dump(a,f,indent=2)
p3=js(v3/'plan3.json')
assert sha(v3/'seed.sql')==p3['inputs']['seed.sql']
ref=next(x for x in map(json.loads,(v3/'groups1/pairs.jsonl').open()) if x['db_tag']=='rv3_groups1_39_2')
keys=('input_digest','ordered_signal_digest','ordered_trace_digest','resource_digest','output_digest')
def proc(name,kind):
    if name=='current' and kind=='plain':
        p=Path(os.environ['SOURCE'])/'candidate/worker.test'
        assert sha(p)==p3['files']['candidate']
        return p
    return tmp/name/('trace' if kind!='plain' else '')/'worker.test'
def source(name):return base if name=='current' else sha(tmp/name/'source.json')
def plan(mode,build,features,pairs):
    control=build if mode=='segments' else 'current'
    arms={'base':control,'candidate':build}
    return dict(profile='window-v4',mode=mode,comparison=mode if mode in ('final','segments') else 'diagnostic',pairs=pairs,
        base=source(control),candidate=source(build),builds=arms,
        segments=mode in ('segments','final') and 'segments' not in features.split(','),files={k:{v:sha(proc(b,k)) for v,b in arms.items()} for k in ('plain','trace')},
        disabled={'base':'segments' if mode=='segments' else '','candidate':features},
        **{key:ref[key if key!='input_digest' else 'actual_input_digest'] for key in keys})
def probe(d,row):
    events=list(csv.DictReader((d/'marks.csv').open()))
    marks=[x for x in events if x['event']=='mark']
    start=next(x for x in marks if x['phase']=='beforeLoad')
    end=next(x for x in marks if x['phase']=='persist')
    assert len([x for x in marks if x['phase']=='handoff'])==22 and int(end['window'])==22
    row.update(gc_start=int(start['cycles']),gc_end=int(end['cycles']),window_allocated_bytes=int(end['allocs'])-int(start['allocs']))
    if (d/'events.jsonl').exists():
        phases=list(map(json.loads,(d/'events.jsonl').open()))
        tails=[x['Stats'] for x in phases if x['Phase']=='afterTail']
        assert len(tails)==22
        row.update(history_retained_old=max(x['OldRefs'] for x in tails),last_window_copy_rows=tails[-1]['Copied'])
    if row['kind']=='trace':
        assert not int(events[-1]['forcedCycles'])
        row['gc_log']=(d/'gc.log').read_text()
        row['gc']=parse_gc(row['gc_log'],row['gc_start'],row['gc_end'])
    else:
        assert int(events[-1]['forcedCycles'])>0
def run(meter,folder,plan,pair,order,kind,variant):
    tag=folder.name+'_'+kind+str(pair)+variant[0]
    assert re.fullmatch('[a-z0-9_]{1,42}',tag)
    d=folder/tag
    d.mkdir()
    db='qwin_'+tag
    build=plan['builds'][variant]
    path=proc(build,kind)
    binary=plan['files']['plain' if kind=='plain' else 'trace'][variant]
    assert sha(path)==binary
    subprocess.run(['docker','exec',container,'createdb','-U','postgres',db],check=True)
    env=dict(os.environ,PRESS_SIZE='5000',PRESS_FROM='2021-01-01',PRESS_TO='2025-12-31',
        PRESS_SHA=sha(v3/'seed.sql'),GOMAXPROCS='6',GOMEMLIMIT='2600MiB',GOGC='100',
        REPLAY_STATE='cold',REPLAY_WORKLOAD='research',REPLAY_VERSION='candidate',
        PRESS_QUOTES=pg+'/v3day?sslmode=disable',MCP_TEST_DSN=pg+'/'+db+'?sslmode=disable',
        REPLAY_BENCH_WITHOUT=plan['disabled'][variant],READ_RAW='0',QL_RSS_OUT=str(d),
        QL_RSS_CHECK=str(int(kind=='forced')),GODEBUG='gctrace=1' if kind=='trace' else '')
    cmd=[str(path),'-test.v','-test.run=^TestReplayServiceBench$','-test.timeout=4m']
    print(time.strftime('%T'),'start',tag,build,env['REPLAY_BENCH_WITHOUT'],flush=True)
    events={}
    before=meter.dbio([db,'v3day'])
    with (d/'worker.log').open('x') as log,(d/'gc.log').open('x') as gc,subprocess.Popen(cmd,env=env,text=True,stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=gc,bufsize=1) as p:
        print(pair,order,file=p.stdin,flush=True)
        row=series=None
        for line in p.stdout:
            if line.startswith('PRESS '):events[line.split()[1]]=time.time_ns()
            if line.startswith('PRESS begin'):sampler=meter.start([p.pid])
            if line.startswith('PRESS submitted'):submitted=int(line.split()[3])
            if line.startswith('PRESS readable'):series=sampler.stop()
            print(line.replace(pg,'[DSN]').rstrip(),file=log,flush=True)
            if line.startswith('REPLAY_SAMPLE '):
                row=json.loads(line[14:])
                p.stdin.close()
        assert p.wait()==0 and row and series and row['ok'],tag
    row.update(meter.finish(series,before,row))
    assert row['binary_sha256']==binary and row['submitted']==row['reports']==1 and not row['duplicate_charges']
    for key in keys:assert row[key]==plan[key],key
    for key in ('windows','source_rows','index_rows','history_rows','blocks','compressions','raw_retained','cache_live_bytes','source_sql','source_completed'):
        assert row['counters'][key]==ref['counters'][key],key
    row.update(events=events,variant=variant,profile=plan['profile'],mode=plan['mode'],tag=tag,kind=kind,commit=plan[variant],
               coverage_ns=series[-1]['ns']-series[0]['ns'],max_gap_ns=max(b['ns']-a['ns'] for a,b in zip(series,series[1:])),
               after_submit_ns=row['elapsed_ns']-submitted,disabled=env['REPLAY_BENCH_WITHOUT'])
    save(d/'profile.json',row.pop('read_profile'))
    if kind!='plain':probe(d,row)
    save(d/'record.json',{k:v for k,v in row.items() if k!='gc_log'})
    print(time.strftime('%T'),'ok',tag,*(round(row[k]/scale,3) for k,scale in [('elapsed_ns',1e9),('rss_bytes',2**20),('allocated_bytes',2**20),('gc_cycles',1)]),
          row['counters'].get('decode_segment_windows',0),row['counters'].get('window_shares',0),row.get('gc',{}).get('peak_live','-'),row['sampling_complete'],flush=True)
    assert row['sampling_complete']
def collect(folder):
    rows=[]
    for d in sorted(folder.glob('*/record.json')):
        x=js(d)
        if x['kind']=='trace':x['gc_log']=(d.parent/'gc.log').read_text()
        rows.append(x)
    return sorted(rows,key=lambda r:r['events']['begin'])
def paired(meter,name,build,mode,disabled,kinds=('plain','trace'),count=5):
    folder=here/name
    folder.mkdir()
    q=plan(mode,build,disabled,count)
    save(folder/'plan.json',q)
    for k in kinds:
        for pair in range(1,count+1):
            arms=['base','candidate']
            if pair%2==0:arms.reverse()
            for order,v in enumerate(arms,1):run(meter,folder,q,pair,order,k,v)
    if mode in ('final','segments'):
        from replay_window_bench import report
        res=report(collect(folder),q)
        save(folder/'report.json',res)
        print(name,'verdict',str(res)[:370],flush=True)
if __name__=='__main__':
    name,build,mode,features=sys.argv[1:5]
    with Monitor(container) as meter:
        if mode=='calibrate':
            folder=here/name
            folder.mkdir()
            p=plan('calibrate',build,features,1)
            save(folder/'plan.json',p)
            run(meter,folder,p,1,1,'trace','candidate')
        else:
            paired(meter,name,build,mode,features,sys.argv[5].split(',') if len(sys.argv)>5 else ['plain','trace'],int(sys.argv[6]) if len(sys.argv)>6 else 5)
