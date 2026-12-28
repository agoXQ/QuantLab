"""Single synthetic research worker. No mutation of the v3 evidence or application checkout."""
from pathlib import Path
import ctypes,struct,sys,subprocess,threading,os,json,time,hashlib,re
here=Path(__file__).resolve().parent
v3=here.parent/'read-v3-20261227'
temp=Path(os.environ["TEMPROOT"])
server=os.environ["READ_PG"]
container=os.environ["READ_CONTAINER"]
assert re.fullmatch(r'ql-window-rss-[0-9]+',container) and '@127.0.0.1:' in server
def sha(p):return hashlib.sha256(p.read_bytes()).hexdigest()
plan=json.loads((v3/'plan3.json').read_text())
assert sha(v3/'seed.sql')==plan["inputs"]["seed.sql"]
ref=next(r for r in map(json.loads,open(v3/'groups1/pairs.jsonl')) if r['db_tag']=='rv3_groups1_39_2')
lib=ctypes.CDLL("/usr/lib/libproc.dylib",use_errno=True)
def monitor(pid,done,folder):
    buf=ctypes.create_string_buffer(256)
    with (folder/'rss.csv').open('x') as f:
        print('ns,rss',file=f)
        while not done.is_set():
            t=time.time_ns()
            if lib.proc_pidinfo(pid,4,0,buf,len(buf))>=16:
                print(t,struct.unpack_from('=Q',buf,8)[0],sep=',',file=f)
            if done.wait(.004): break
def one(case):
    mode,tag=case.split(':')
    assert re.fullmatch('[a-z0-9_]+',tag)
    folder=here/tag
    folder.mkdir()
    if mode in ('base','candidate'):
        source=Path(os.environ["SOURCE"])/mode/'worker.test'
        assert sha(source)==plan["files"][mode]
    else: source=temp/mode/'worker.test'
    db='qlrss_'+tag
    subprocess.run(['docker','exec',container,'createdb','-U','postgres',db],check=True)
    env=dict(os.environ,PRESS_SIZE='5000',PRESS_FROM='2021-01-01',PRESS_TO='2025-12-31',
        PRESS_SHA=sha(v3/'seed.sql'),GOMAXPROCS='6',GOMEMLIMIT='2600MiB',GOGC='100',
        REPLAY_STATE='cold',REPLAY_WORKLOAD='research',REPLAY_VERSION='candidate',
        PRESS_QUOTES=server+'/v3day?sslmode=disable',MCP_TEST_DSN=server+'/'+db+'?sslmode=disable',
        REPLAY_BENCH_WITHOUT='',READ_RAW='0',QL_RSS_OUT=str(folder),
        QL_RSS_CHECK='1' if tag.startswith("live") else '0')
    if tag.startswith("trace"):env['GODEBUG']='gctrace=1'
    cmd=[str(source),'-test.v','-test.run=^TestReplayServiceBench$','-test.timeout=4m']
    events={}
    print(time.strftime('%T'),'start',case,flush=True)
    with (folder/'gc.log').open('x') as gc, (folder/'worker.log').open('x') as log, subprocess.Popen(cmd,env=env,stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=gc,text=True,bufsize=1) as p:
        done=threading.Event()
        thread=threading.Thread(target=monitor,args=(p.pid,done,folder))
        thread.start()
        try:
            print(1,1 if mode=='base' else 2,file=p.stdin,flush=True)
            row=None
            for line in p.stdout:
                if line.startswith("PRESS "):
                    events[line.split()[1]]=time.time_ns()
                if line.startswith('PRESS readable'):done.set()
                print(line.replace(server,'[DSN]').rstrip(),file=log,flush=True)
                if line.startswith("REPLAY_SAMPLE "):
                    row=json.loads(line[14:])
                    p.stdin.close()
            assert p.wait()==0 and row and row['ok']
        finally:
            done.set()
            thread.join()
    assert row['binary_sha256']==sha(source)
    assert row['reports']==row['submitted']==1 and not row['duplicate_charges']
    assert row['input_digest']==ref['actual_input_digest']
    for k in ('ordered_signal_digest','ordered_trace_digest','output_digest','resource_digest'):
        assert row[k]==ref[k],k
    for k in ('windows','source_rows','index_rows','history_rows','blocks','compressions','raw_retained','cache_live_bytes'):
        assert row['counters'][k]==ref['counters'][k],k
    row.update(events=events,mode=mode,tag=tag)
    (folder/'record.json').write_text(json.dumps(row,indent=2))
    print(time.strftime('%T'),'ok',case,*(round(row[k]/d,3) for k,d in [('elapsed_ns',1e9),('rss_bytes',2**20),('allocated_bytes',2**20),('gc_cycles',1)]),flush=True)
for case in sys.argv[1:]:one(case)
